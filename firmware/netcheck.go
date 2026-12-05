//go:build tinygo && monchi_netcheck

// The monchi_netcheck build tag adds stage 1b of plans/0010-chatgpt.md:
// at boot, after the app has allocated its buffers, it joins WiFi, sends
// GET /v1/models to api.openai.com once without a key and prints the
// status line, the time taken and the heap use. Monchi then runs as usual,
// with WiFi still up.
//
//	tinygo flash -tags monchi_netcheck \
//	  -ldflags="-X 'main.ssid=SSID' -X 'main.password=PASSWORD'" ./firmware

package main

import (
	"crypto/tls"
	"errors"
	"io"
	"runtime"
	"time"

	"github.com/mi-bear/m5stack-monchi/internal/connect"
	"github.com/mi-bear/m5stack-monchi/internal/httpbody"
)

// Set with -ldflags "-X main.name=value".
var (
	ssid     string
	password string
)

const (
	netcheckHost    = "api.openai.com"
	netcheckTimeout = 30 * time.Second
	http401         = 401
	// The USB serial port drops output that is printed before the host
	// opens it after a reset.
	netcheckBootDelay = 2 * time.Second
)

// netcheckBuf holds the whole response, which is about 1.3 KB.
var netcheckBuf [4096]byte

func init() { startupCheck = netcheck }

func netcheck() {
	time.Sleep(netcheckBootDelay)
	printHeap("netcheck before WiFi")
	start := time.Now()
	if err := connect.Start(ssid, password); err != nil {
		println("netcheck FAIL:", err.Error())
		return
	}
	println("netcheck WiFi and NTP took", time.Since(start).String())
	printHeap("netcheck after WiFi")

	start = time.Now()
	result, n, err := netcheckGet()
	println("netcheck request took", time.Since(start).String(), "received", n, "bytes")
	printHeap("netcheck after request")
	if err != nil {
		println("netcheck FAIL:", err.Error())
		return
	}
	println("netcheck", result.StatusLine, "body", result.BodyBytes, "bytes, framing", string(result.Framing))
	// Without a key the server answers 401, which still proves that TLS and
	// the HTTP exchange worked.
	if result.StatusCode == http401 {
		println("netcheck PASS")
	} else {
		println("netcheck FAIL: want 401")
	}
}

// netcheckGet sends GET /v1/models, reads until the server closes the
// connection and checks that the whole response arrived. It returns the
// response and the number of bytes read.
func netcheckGet() (result httpbody.Result, n int, err error) {
	conn, err := tls.Dial("tcp", netcheckHost+":443", nil)
	if err != nil {
		return httpbody.Result{}, 0, errors.New("dial: " + err.Error())
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(netcheckTimeout)); err != nil {
		return httpbody.Result{}, 0, err
	}
	request := "GET /v1/models HTTP/1.1\r\nHost: " + netcheckHost + "\r\nUser-Agent: monchi-netcheck\r\nConnection: close\r\n\r\n"
	if _, err := io.WriteString(conn, request); err != nil {
		return httpbody.Result{}, 0, errors.New("send: " + err.Error())
	}

	closedCleanly := false
	for {
		if n == len(netcheckBuf) {
			return httpbody.Result{}, n, errors.New("the response is larger than the buffer")
		}
		m, err := conn.Read(netcheckBuf[n:])
		n += m
		if err == nil {
			continue
		}
		if errors.Is(err, io.EOF) {
			closedCleanly = true
			break
		}
		// Some servers close without a TLS close_notify. The response is
		// accepted below only when its framing shows the body length.
		if errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		return httpbody.Result{}, n, errors.New("read: " + err.Error())
	}

	result, err = httpbody.Check(netcheckBuf[:n])
	if err != nil {
		return httpbody.Result{}, n, errors.New("body: " + err.Error())
	}
	if !closedCleanly && result.Framing == httpbody.FramingClose {
		return httpbody.Result{}, n, errors.New("body: cannot tell whether the body is complete")
	}
	return result, n, nil
}

func printHeap(label string) {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	println("heap", label+": in use", stats.HeapInuse, "free", stats.HeapIdle, "of", stats.HeapSys)
}
