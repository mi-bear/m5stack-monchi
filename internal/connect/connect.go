//go:build tinygo

// Package connect joins WiFi with espradio, sets the clock with NTP and
// sets up TLS for api.openai.com, so that crypto/tls.Dial works. It also
// tells when the link went down.
package connect

import (
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"hash"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/soypat/lcrypto"
	"github.com/soypat/lcrypto/aesgcm"
	"github.com/soypat/lcrypto/sha256"
	"github.com/soypat/lcrypto/x25519"
	"github.com/soypat/lcrypto/x509"
	"github.com/soypat/lneto/crypto/tlsauto"
	"tinygo.org/x/drivers/netdev"
	nl "tinygo.org/x/drivers/netlink"
	"tinygo.org/x/espradio"
	"tinygo.org/x/espradio/netlink"
)

const (
	// handshakeBufBytes holds the ClientHello and ServerHello, then the
	// certificate chain of the server. The size is from the https-get
	// example of tinygo-org/espradio#139.
	handshakeBufBytes = 8 << 10
	// handshakeTimeout bounds the TLS handshake. Dialing and the handshake
	// take about 1 s together on the device. espradio applies this value
	// only to the handshake (Esplink.TLSHandshakeTimeout). The TCP dial has
	// its own bound in lneto: one try of 2 s (x/xnet/stack-go.go,
	// defaultTCPDialTimeout), because espradio sets no dial timeout.
	// TinyGo's net.Dialer ignores deadlines, so these are the only bounds
	// before the connection exists.
	handshakeTimeout = 10 * time.Second
	ntpServer        = "pool.ntp.org"
	ntpTimeout       = 5 * time.Second
	ntpRetries       = 3
	// disconnectSettle is how long the disconnect event is given to arrive
	// (see leaveAfterFailure).
	disconnectSettle = time.Second
	tlsSuiteAES128   = 0x1301 // TLS_AES_128_GCM_SHA256, RFC 8446 appendix B.4
	aes128KeyBytes   = 16
)

// GTS Root R4 from https://pki.goog/repository/, copied from the https-get
// example of tinygo-org/espradio#139. api.openai.com chains to it through
// the WE1 intermediate.
//
//go:embed gts-root-r4.der
var gtsRootR4 []byte

// earliestValidTime is the start of the month this code was written in.
// The clock can never be correct before it.
var earliestValidTime = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)

// broadcastHardwareAddr is the gateway hardware address that lneto starts
// with (x/xnet/stack-async.go, Reset).
var broadcastHardwareAddr = [6]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}

var (
	// link is set up on the first call to Start and reused when joining
	// WiFi is tried again.
	link     *netlink.Esplink
	verifier x509.Verifier
	p256     x509.P256Verifier
	p384     x509.P384Verifier
	schemes  [8]uint16

	handshakeBuf [handshakeBufBytes]byte
)

// Network is a WiFi network to join.
type Network struct {
	SSID     string
	Password string
}

// linkUp follows the link events of espradio (EventNetUp after DHCP,
// EventNetDown when the link is lost), which may come on another goroutine.
// ready is set when Join finished, clock included. Keeping them apart lets
// a link loss during Join stay recorded.
var linkUp, ready atomic.Bool

// Up reports whether a network was joined and its link has not gone down
// since.
func Up() bool { return ready.Load() && linkUp.Load() }

// Join sets up TLS once, joins n and sets the clock. It can be called
// again after it failed or after the link went down; espradio then keeps
// its network stack and only renews the address.
func Join(n Network) error {
	if link == nil {
		l, err := setUpLink()
		if err != nil {
			return err
		}
		link = l
		link.NetNotify(func(e nl.Event) {
			switch e {
			case nl.EventNetUp:
				linkUp.Store(true)
			case nl.EventNetDown:
				linkUp.Store(false)
			}
		})
	}
	ready.Store(false)
	if err := join(n); err != nil {
		leaveAfterFailure(err)
		return err
	}
	ready.Store(true)
	return nil
}

// leaveAfterFailure leaves the network when joining failed after the radio
// had associated, for example when DHCP timed out. The radio then stays
// with that access point and the next NetConnect times out (seen on the
// device). A failure of the radio itself (an espradio.Error such as "AP not
// found") needs no disconnect: espradio already gave up the attempt.
//
// NetDisconnect reports the disconnect as an event. When the next
// NetConnect starts before the event arrives, it takes the event as its
// own result and fails at once, so the event is given time to arrive. The
// wait is a workaround until espradio drops events of an earlier attempt.
func leaveAfterFailure(err error) {
	if _, ok := errors.AsType[espradio.Error](err); ok {
		return
	}
	link.NetDisconnect()
	time.Sleep(disconnectSettle)
}

// forgetLease puts back the state that lneto has before its first lease.
// After a lease lneto keeps the address and sends every frame to the
// router's hardware address (x/xnet/netstack.go, EnableDHCP). Joining
// another network with that state fails in DHCP: the DHCPDISCOVER goes to
// the old router instead of the broadcast address, and the DHCPOFFER to
// the new address is dropped (internet/stack-ip4.go, demux4). Both were
// seen when switching from the home network to an iPhone hotspot.
func forgetLease() {
	stack := link.StackAsync()
	// Before the first lease there is nothing to forget, and the stack may
	// not be set up yet (SetAddr4 then fails).
	if stack.Addr4() == ([4]byte{}) {
		return
	}
	if err := stack.SetAddr4([4]byte{}); err != nil {
		println("connect: clear the old address:", err.Error())
	}
	stack.SetGatewayHardwareAddr(broadcastHardwareAddr)
}

func join(n Network) error {
	forgetLease()
	if err := link.NetConnect(&nl.ConnectParams{Ssid: n.SSID, Passphrase: n.Password}); err != nil {
		return fmt.Errorf("connect to WiFi: %w", err)
	}
	// The verifier checks certificate dates, so the clock must be right.
	// After a reconnect NTP gives the drift since the last time.
	offset, err := link.NTP(ntpServer, ntpTimeout, ntpRetries)
	if err != nil {
		return errors.New("set the clock with NTP: " + err.Error())
	}
	runtime.AdjustTimeOffset(int64(offset))
	// NTP is not authenticated. Refuse a clock set into the past, which
	// would make expired certificates look valid.
	if time.Now().Before(earliestValidTime) {
		return errors.New("the NTP time is earlier than " + earliestValidTime.String())
	}
	return nil
}

func setUpLink() (*netlink.Esplink, error) {
	err := verifier.Configure(x509.VerifierConfig{
		Roots:    x509.Chain{gtsRootR4},
		Nanotime: func() int64 { return time.Now().UnixNano() },
		// The leaf and WE1 use P-256 keys; GTS Root R4 signs WE1 with P-384.
		Algorithms: []x509.SignatureVerifier{&p256, &p384},
	})
	if err != nil {
		return nil, errors.New("configure the certificate verifier: " + err.Error())
	}

	link := &netlink.Esplink{
		TCP:                 netlink.TCPConfig{PoolSize: 1},
		TLSHandshakeTimeout: handshakeTimeout,
	}
	netlink.UseTLS(link, &tlsauto.Config{
		Entropy:  rand.Read,
		Verifier: peerVerifier{&verifier},
		Schemes:  verifier.Schemes(schemes[:0]),
	}, tlsauto.ConnResources{
		Suites: []tlsauto.Suite{{
			ID:     tlsSuiteAES128,
			KeyLen: aes128KeyBytes,
			AEAD:   [2]tlsauto.AEADCipher{new(aesgcm.Cipher), new(aesgcm.Cipher)},
			Hash:   [2]hash.Hash{sha256.New(), sha256.New()},
		}},
		// The default also offers X25519MLKEM768, which costs more RAM.
		KeyExchanges: []tlsauto.KeyExchange{{
			ID:             x25519.GroupID,
			ClientShareLen: x25519.ShareSize,
			ServerShareLen: x25519.ShareSize,
			SharedLen:      x25519.SharedSize,
			Exchanger:      new(x25519.Exchanger),
		}},
		HandshakeBuf: handshakeBuf[:],
	})
	netdev.UseNetdev(link)
	return link, nil
}

// peerVerifier passes the tlsauto chain to the lcrypto verifier, which takes
// its own CertChain type.
type peerVerifier struct{ *x509.Verifier }

func (v peerVerifier) VerifyPeer(c tlsauto.CertChain, scheme uint16, peerIsServer bool, name string, msg, sig []byte) error {
	return v.Verifier.VerifyPeer(lcrypto.CertChain(c), scheme, peerIsServer, name, msg, sig)
}
