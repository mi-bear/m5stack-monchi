//go:build tinygo

// Package connect joins WiFi with espradio, sets the clock with NTP and
// sets up TLS for api.openai.com, so that crypto/tls.Dial works.
package connect

import (
	"crypto/rand"
	_ "embed"
	"errors"
	"hash"
	"runtime"
	"time"

	"github.com/soypat/lcrypto"
	"github.com/soypat/lcrypto/aesgcm"
	"github.com/soypat/lcrypto/sha256"
	"github.com/soypat/lcrypto/x25519"
	"github.com/soypat/lcrypto/x509"
	"github.com/soypat/lneto/crypto/tlsauto"
	"tinygo.org/x/drivers/netdev"
	nl "tinygo.org/x/drivers/netlink"
	"tinygo.org/x/espradio/netlink"
)

const (
	// A receive buffer that holds a whole TLS record (16 KiB plus overhead,
	// RFC 8446 section 5.1) lets tlsauto decrypt records in place.
	tcpRxBufBytes    = 18 << 10
	handshakeTimeout = 30 * time.Second
	ntpServer        = "pool.ntp.org"
	ntpTimeout       = 5 * time.Second
	ntpRetries       = 3
	tlsSuiteAES128   = 0x1301 // TLS_AES_128_GCM_SHA256, RFC 8446 appendix B.4
	aes128KeyBytes   = 16
)

// GTS Root R4 from https://pki.goog/repository/, copied from the https-get
// example of tinygo-org/espradio#119. api.openai.com chains to it through
// the WE1 intermediate.
//
//go:embed gts-root-r4.der
var gtsRootR4 []byte

// earliestValidTime is the start of the month this code was written in.
// The clock can never be correct before it.
var earliestValidTime = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)

var (
	verifier x509.Verifier
	p256     x509.P256Verifier
	p384     x509.P384Verifier
	schemes  [8]uint16
)

// Start sets up TLS, joins the WiFi network and sets the clock. It must be
// called once, before crypto/tls.Dial.
func Start(ssid, password string) error {
	link, err := setUpLink()
	if err != nil {
		return err
	}
	if err := link.NetConnect(&nl.ConnectParams{Ssid: ssid, Passphrase: password}); err != nil {
		return errors.New("connect to WiFi: " + err.Error())
	}
	// The verifier checks certificate dates, so the clock must be right.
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
		TCP:                 netlink.TCPConfig{PoolSize: 1, RxBufSize: tcpRxBufBytes},
		TLSHandshakeTimeout: handshakeTimeout,
	}
	netlink.UseTLS(link, &tlsauto.Config{
		Rand:     rand.Reader,
		Verifier: peerVerifier{&verifier},
		Schemes:  verifier.Schemes(schemes[:0]),
		Suites: []tlsauto.Suite{{
			ID:      tlsSuiteAES128,
			KeyLen:  aes128KeyBytes,
			NewAEAD: func() tlsauto.AEADCipher { return new(aesgcm.Cipher) },
			NewHash: func() hash.Hash { return sha256.New() },
		}},
		KeyExchanges: []tlsauto.KeyExchange{{
			ID:             x25519.GroupID,
			ClientShareLen: x25519.ShareSize,
			ServerShareLen: x25519.ShareSize,
			SharedLen:      x25519.SharedSize,
			NewExchanger:   func() tlsauto.Exchanger { return new(x25519.Exchanger) },
		}},
	})
	netdev.UseNetdev(link)
	return link, nil
}

// peerVerifier passes the tlsauto chain to the lcrypto verifier, which takes
// its own CertChain type.
type peerVerifier struct{ *x509.Verifier }

func (v peerVerifier) VerifyPeer(c tlsauto.CertChain, scheme uint16, peerIsServer bool, name, msg, sig []byte) error {
	return v.Verifier.VerifyPeer(lcrypto.CertChain(c), scheme, peerIsServer, name, msg, sig)
}
