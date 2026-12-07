//go:build tinygo

package main

import (
	"crypto/tls"
	"errors"
	"io"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/mi-bear/m5stack-monchi/internal/connect"
	"github.com/mi-bear/m5stack-monchi/internal/dialogue"
	"github.com/mi-bear/m5stack-monchi/internal/httpbody"
	"github.com/mi-bear/m5stack-monchi/internal/openai"
	"github.com/mi-bear/m5stack-monchi/internal/screentext"
	"github.com/mi-bear/m5stack-monchi/internal/voice"
)

// Set with -ldflags "-X 'main.name=value'". ssid and password name the
// default network; ssid2 and ssid3 are tried after it, for use away from
// home. Without an API key or a network, Monchi stays offline and answers
// with fillers.
var (
	ssid      string
	password  string
	ssid2     string
	password2 string
	ssid3     string
	password3 string
	apiKey    string
)

const (
	// requestTimeout bounds one request from the end of the TLS handshake to
	// the last byte. Dialing and the handshake are bounded separately
	// (lneto's dial timeout and connect.handshakeTimeout), because TinyGo's
	// net.Dialer ignores deadlines; DNS has no bound of its own.
	requestTimeout = 20 * time.Second
	// bootConnectRounds is how often the networks are tried at boot; a
	// join sometimes fails once and works on the next try.
	bootConnectRounds = 3
	// reconnectInterval keeps Monchi from trying to join WiFi on every
	// tap when there is none, because each try delays the filler.
	reconnectInterval = time.Minute
	// maxReplyTokens leaves room for 3 lines of 14 kana (the API's
	// minimum is 16).
	maxReplyTokens = 120
	httpOK         = 200
	// requestAttempts is how often a request that got no response at all
	// is sent.
	requestAttempts = 2
)

// networks returns the networks given at build time, the default first.
func networks() []connect.Network {
	var list []connect.Network
	for _, n := range []connect.Network{{ssid, password}, {ssid2, password2}, {ssid3, password3}} {
		if n.SSID != "" {
			list = append(list, n)
		}
	}
	return list
}

// configured reports whether a network and the API key were given at
// build time.
func configured() bool { return apiKey != "" && len(networks()) > 0 }

// connectAtBoot tries the networks a few times, so that the first tap gets
// a real answer.
func (a *app) connectAtBoot() {
	for range bootConnectRounds {
		if a.tryConnect() {
			return
		}
	}
}

// goOnline makes sure that WiFi is up. When the link is down, it tries
// the networks again, but at most once per reconnectInterval.
func (a *app) goOnline() bool {
	if connect.Up() {
		return true
	}
	if !configured() || time.Since(a.lastConnectTry) < reconnectInterval {
		return false
	}
	return a.tryConnect()
}

// tryConnect tries each network once, in order. The log names a network
// by its number, not its SSID.
func (a *app) tryConnect() bool {
	a.lastConnectTry = time.Now()
	for i, n := range networks() {
		start := time.Now()
		err := connect.Join(n)
		took := time.Since(start).Milliseconds()
		if err == nil {
			println("chat: joined network", i+1, "after", took, "ms")
			return true
		}
		println("chat: network", i+1, "failed after", took, "ms:", err.Error())
	}
	return false
}

// answer returns Monchi's reply to speech, or a filler when there was no
// speech or a step failed.
func (a *app) answer(speech []int16) dialogue.Reply {
	if speech == nil || !a.goOnline() {
		return a.conversation.Filler()
	}
	heard, err := a.transcribe(speech)
	if err != nil {
		println("chat: transcribe failed:", err.Error())
		return a.conversation.Filler()
	}
	println("chat: heard", utf8.RuneCountInString(heard), "chars")
	logContent("heard", heard)
	if heard == "" {
		return a.conversation.Filler()
	}
	text, err := a.generateReply(heard)
	if err != nil {
		println("chat: reply failed:", err.Error())
		return a.conversation.Filler()
	}
	shown := screentext.Fit(text, dialogue.CanShow)
	println("chat: reply", utf8.RuneCountInString(text), "chars, shown", utf8.RuneCountInString(shown))
	logContent("reply", text)
	if shown == "" {
		return a.conversation.Filler()
	}
	return dialogue.ReplyFor(shown)
}

// transcribe sends speech as a WAV file and returns the text. The samples
// are written straight from the recording buffer; the CPU is little-endian
// like WAV.
func (a *app) transcribe(speech []int16) (string, error) {
	audio := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(speech))), len(speech)*2)
	wav := openai.WAVHeader(len(audio), voice.SampleRateHz)
	formHead, formTail := openai.TranscriptionForm()
	length := len(formHead) + len(wav) + len(audio) + len(formTail)
	head, err := openai.RequestHead(openai.TranscriptionPath, apiKey, openai.MultipartContentType, length)
	if err != nil {
		return "", err
	}
	body, err := a.post("transcribe", func(w io.Writer) error {
		for _, s := range []string{head, formHead} {
			if _, err := io.WriteString(w, s); err != nil {
				return err
			}
		}
		for _, b := range [][]byte{wav[:], audio} {
			if _, err := w.Write(b); err != nil {
				return err
			}
		}
		_, err := io.WriteString(w, formTail)
		return err
	})
	if err != nil {
		return "", err
	}
	return openai.TranscriptText(body)
}

// generateReply asks the model for Monchi's answer to heard.
func (a *app) generateReply(heard string) (string, error) {
	request := openai.ReplyRequest(dialogue.ReplyInstructions, heard, maxReplyTokens)
	head, err := openai.RequestHead(openai.ResponsesPath, apiKey, openai.JSONContentType, len(request))
	if err != nil {
		return "", err
	}
	body, err := a.post("reply", func(w io.Writer) error {
		if _, err := io.WriteString(w, head); err != nil {
			return err
		}
		_, err := w.Write(request)
		return err
	})
	if err != nil {
		return "", err
	}
	text, err := openai.ReplyText(body)
	if err != nil {
		status, reason := openai.ReplyStatus(body)
		types := strings.Join(openai.ReplyTypes(body), ",")
		return "", errors.New(err.Error() + " (status " + status + ", reason " + reason + ", types " + types + ")")
	}
	return text, nil
}

// post sends a request with write and returns the body of a 200 response,
// which is kept in a.buf.response. It logs the stage, the status, the time
// and the free heap.
func (a *app) post(stage string, write func(io.Writer) error) ([]byte, error) {
	start := time.Now()
	// The heap is measured after the connection is closed, so that the
	// collection does not delay the TLS traffic.
	defer printFreeHeap(stage)
	var n int
	var closedCleanly bool
	var err error
	for attempt := range requestAttempts {
		n, closedCleanly, err = a.exchange(write)
		if err == nil && n > 0 {
			break
		}
		// A connection opened right after the previous one closed
		// sometimes fails before any byte arrives (seen on the device;
		// the cause is not known yet). The server may still have got the
		// request, but sending it again costs at most one more request.
		if n > 0 {
			break
		}
		println("chat:", stage, "attempt", attempt+1, "got no response")
	}
	if err != nil {
		return nil, errors.New(err.Error() + " (received " + strconv.Itoa(n) + " bytes)")
	}
	result, body, err := httpbody.Body(a.buf.response[:n])
	if err != nil {
		return nil, errors.New("body: " + err.Error() + " (received " + strconv.Itoa(n) + " bytes)")
	}
	// Some servers close without a TLS close_notify. Then only a body whose
	// framing shows its length is known to be complete.
	if !closedCleanly && result.Framing == httpbody.FramingClose {
		return nil, errors.New("body: cannot tell whether the body is complete")
	}
	println("chat:", stage, "status", result.StatusCode, "took", time.Since(start).Milliseconds(), "ms, received", n, "bytes, clean close", closedCleanly)
	if result.StatusCode != httpOK {
		return nil, errors.New("status " + strconv.Itoa(result.StatusCode) + ": " + openai.ErrorCode(body))
	}
	return body, nil
}

// exchange opens a TLS connection, lets write send the request and reads
// the response into a.buf.response until the server closes the connection.
func (a *app) exchange(write func(io.Writer) error) (n int, closedCleanly bool, err error) {
	conn, err := tls.Dial("tcp", openai.Host+":443", nil)
	if err != nil {
		return 0, false, errors.New("dial: " + err.Error())
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(requestTimeout)); err != nil {
		return 0, false, err
	}
	if err := write(conn); err != nil {
		return 0, false, errors.New("send: " + err.Error())
	}
	return readAll(conn, a.buf.response[:])
}

// readAll reads until the server closes the connection. It reports whether
// the close was clean (a TLS close_notify).
func readAll(conn io.Reader, buf []byte) (n int, closedCleanly bool, err error) {
	for {
		if n == len(buf) {
			return n, false, errors.New("read: the response is larger than the buffer")
		}
		m, err := conn.Read(buf[n:])
		n += m
		switch {
		case err == nil:
		case errors.Is(err, io.EOF):
			return n, true, nil
		case errors.Is(err, io.ErrUnexpectedEOF):
			return n, false, nil
		default:
			return n, false, errors.New("read: " + err.Error())
		}
	}
}

// printFreeHeap reports the free heap after a collection, for checking how
// much room WiFi and TLS leave.
func printFreeHeap(stage string) {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	println("chat:", stage, "heap free", stats.HeapIdle, "of", stats.HeapSys)
}
