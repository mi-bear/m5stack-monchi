//go:build tinygo

// Command httpscheck checks that the CoreS3 can reach the OpenAI API over
// WiFi and TLS with espradio (stage 1a of plans/0010-chatgpt.md).
//
// It sends GET /v1/models to api.openai.com requestCount times and prints
// the status line, whether the whole body arrived, the time taken and the
// heap use. Without an API key the server answers 401, which still proves
// that the TLS handshake and the HTTP exchange worked.
//
//	tinygo flash -target esp32s3-generic \
//	  -ldflags="-X main.ssid=SSID -X main.password=PASSWORD [-X main.apiKey=KEY]" .
package main

import (
	"crypto/rand"
	"crypto/tls"
	_ "embed"
	"errors"
	"hash"
	"io"
	"runtime"
	"strconv"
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

	"github.com/mi-bear/m5stack-monchi/experiments/httpscheck/httpbody"
)

// Set with -ldflags "-X main.name=value". apiKey is optional.
var (
	ssid     string
	password string
	apiKey   string
)

const (
	host = "api.openai.com"
	path = "/v1/models"

	requestCount    = 10
	requestInterval = 5 * time.Second
	// maxResponseBytes caps what one response may use. The size of the
	// model list is not known yet; a response over the cap fails the check
	// and shows that the cap must be revisited for stage 2.
	maxResponseBytes = 64 << 10
	// A receive buffer that holds a whole TLS record (16 KiB plus overhead,
	// RFC 8446 section 5.1) lets tlsauto decrypt records in place.
	tcpRxBufBytes    = 18 << 10
	handshakeTimeout = 30 * time.Second
	// exchangeTimeout bounds sending the request and reading the whole
	// response, so a server that stops answering fails the check.
	exchangeTimeout = 30 * time.Second
	ntpTimeout      = 5 * time.Second
	ntpRetries      = 3
	tlsSuiteAES128  = 0x1301 // TLS_AES_128_GCM_SHA256, RFC 8446 appendix B.4
	aes128KeyBytes  = 16
	// The USB serial port drops output that is printed before the host
	// opens it after a reset.
	bootDelay = 2 * time.Second
)

// GTS Root R4 from https://pki.goog/repository/, copied from the https-get
// example of tinygo-org/espradio#119. api.openai.com chains to it through
// the WE1 intermediate. Its public key matches the cross-signed GTS Root R4
// that the server sends.
//
//go:embed gts-root-r4.der
var gtsRootR4 []byte

// earliestValidTime is the start of the month this program was written in.
// The clock can never be correct before it.
var earliestValidTime = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)

var (
	verifier x509.Verifier
	p256     x509.P256Verifier
	p384     x509.P384Verifier
	schemes  [8]uint16
	// response is static so that the heap numbers show only what WiFi and
	// TLS allocate.
	response [maxResponseBytes]byte
)

func main() {
	time.Sleep(bootDelay)
	link := setUpLink()
	connect(link)

	passed := 0
	for i := range requestCount {
		println("-------- request", i+1, "of", requestCount, "--------")
		if checkOnce() {
			passed++
		}
		time.Sleep(requestInterval)
	}
	for {
		println("httpscheck done:", passed, "of", requestCount, "passed; key set:", apiKey != "")
		time.Sleep(10 * time.Second)
	}
}

func setUpLink() *netlink.Esplink {
	err := verifier.Configure(x509.VerifierConfig{
		Roots:    x509.Chain{gtsRootR4},
		Nanotime: func() int64 { return time.Now().UnixNano() },
		// The leaf and WE1 use P-256 keys; GTS Root R4 signs WE1 with P-384.
		Algorithms: []x509.SignatureVerifier{&p256, &p384},
	})
	if err != nil {
		halt("configure the certificate verifier: " + err.Error())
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
	return link
}

func connect(link *netlink.Esplink) {
	println("connecting to WiFi", ssid)
	err := link.NetConnect(&nl.ConnectParams{Ssid: ssid, Passphrase: password})
	if err != nil {
		halt("connect to WiFi: " + err.Error())
	}
	// The verifier checks certificate dates, so the clock must be right.
	offset, err := link.NTP("pool.ntp.org", ntpTimeout, ntpRetries)
	if err != nil {
		halt("set the clock with NTP: " + err.Error())
	}
	runtime.AdjustTimeOffset(int64(offset))
	println("time is", time.Now().String())
	// NTP is not authenticated. Refuse a clock set into the past, which
	// would make expired certificates look valid.
	if time.Now().Before(earliestValidTime) {
		halt("the NTP time is earlier than " + earliestValidTime.String())
	}
}

// checkOnce sends one request and reports whether it passed.
func checkOnce() bool {
	printHeap("before")
	start := time.Now()
	conn, err := tls.Dial("tcp", host+":443", nil)
	if err != nil {
		println("FAIL dial:", err.Error())
		return false
	}
	dialTime := time.Since(start)

	var n int
	var closedCleanly bool
	readErr := conn.SetDeadline(time.Now().Add(exchangeTimeout))
	if readErr == nil {
		n, closedCleanly, readErr = sendAndRead(conn)
	}
	conn.Close()
	total := time.Since(start)
	println("dial+handshake", dialTime.String(), "total", total.String(), "received", n, "bytes")
	printHeap("after")
	if readErr != nil {
		println("FAIL read:", readErr.Error())
		return false
	}

	result, err := httpbody.Check(response[:n])
	if err != nil {
		println("FAIL body:", err.Error())
		return false
	}
	println(result.StatusLine)
	println("body", result.BodyBytes, "bytes, framing", string(result.Framing))
	if !closedCleanly && result.Framing == httpbody.FramingClose {
		// Without close_notify, a body that ends at the connection close
		// may have been cut off, and nothing else shows its length.
		println("FAIL body: cannot tell whether the body is complete")
		return false
	}
	if result.StatusCode != expectedStatus() {
		println("FAIL status: want", expectedStatus())
		return false
	}
	println("PASS")
	return true
}

// sendAndRead sends the request and reads until the server closes the
// connection. It returns the number of bytes in response and whether the
// server ended TLS with close_notify.
func sendAndRead(conn io.ReadWriter) (n int, closedCleanly bool, err error) {
	request := "GET " + path + " HTTP/1.1\r\n" +
		"Host: " + host + "\r\n" +
		"User-Agent: monchi-httpscheck\r\n" +
		"Connection: close\r\n"
	if apiKey != "" {
		request += "Authorization: Bearer " + apiKey + "\r\n"
	}
	request += "\r\n"
	if _, err := io.WriteString(conn, request); err != nil {
		return 0, false, errors.New("send the request: " + err.Error())
	}

	for n < len(response) {
		m, err := conn.Read(response[n:])
		n += m
		switch {
		case err == nil:
			continue
		case errors.Is(err, io.EOF):
			return n, true, nil
		case errors.Is(err, io.ErrUnexpectedEOF):
			// Some servers close without a TLS close_notify. The caller
			// accepts this only when the HTTP framing shows the body length.
			println("note: the server closed without TLS close_notify")
			return n, false, nil
		default:
			return n, false, errors.New("read the response: " + err.Error())
		}
	}
	return n, false, errors.New("the response is larger than " + strconv.Itoa(maxResponseBytes) + " bytes")
}

func expectedStatus() int {
	if apiKey == "" {
		return 401
	}
	return 200
}

func printHeap(label string) {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	println("heap", label+": in use", stats.HeapInuse, "free", stats.HeapIdle, "of", stats.HeapSys)
}

func halt(msg string) {
	for {
		println("stopped:", msg)
		time.Sleep(time.Second)
	}
}

// peerVerifier passes the tlsauto chain to the lcrypto verifier, which takes
// its own CertChain type.
type peerVerifier struct{ *x509.Verifier }

func (v peerVerifier) VerifyPeer(c tlsauto.CertChain, scheme uint16, peerIsServer bool, name, msg, sig []byte) error {
	return v.Verifier.VerifyPeer(lcrypto.CertChain(c), scheme, peerIsServer, name, msg, sig)
}
