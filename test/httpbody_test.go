package test

import (
	"errors"
	"testing"

	"github.com/mi-bear/m5stack-monchi/internal/httpbody"
)

func TestCheckComplete(t *testing.T) {
	tests := []struct {
		name      string
		resp      string
		code      int
		framing   httpbody.Framing
		bodyBytes int
	}{
		{
			name:      "content length",
			resp:      "HTTP/1.1 401 Unauthorized\r\nContent-Type: application/json\r\nContent-Length: 5\r\n\r\nhello",
			code:      401,
			framing:   httpbody.FramingContentLength,
			bodyBytes: 5,
		},
		{
			name:      "header names are case-insensitive",
			resp:      "HTTP/1.1 200 OK\r\ncontent-length: 2\r\n\r\nok",
			code:      200,
			framing:   httpbody.FramingContentLength,
			bodyBytes: 2,
		},
		{
			name:      "zero content length",
			resp:      "HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n",
			code:      200,
			framing:   httpbody.FramingContentLength,
			bodyBytes: 0,
		},
		{
			name:      "chunked in several chunks",
			resp:      "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\nA\r\n0123456789\r\n0\r\n\r\n",
			code:      200,
			framing:   httpbody.FramingChunked,
			bodyBytes: 15,
		},
		{
			name:      "chunked with extension and trailer",
			resp:      "HTTP/1.1 200 OK\r\nTransfer-Encoding: Chunked\r\n\r\n3;x=1\r\nabc\r\n0\r\nX-Trailer: 1\r\n\r\n",
			code:      200,
			framing:   httpbody.FramingChunked,
			bodyBytes: 3,
		},
		{
			name:      "chunked wins over content length",
			resp:      "HTTP/1.1 200 OK\r\nContent-Length: 99\r\nTransfer-Encoding: chunked\r\n\r\n2\r\nok\r\n0\r\n\r\n",
			code:      200,
			framing:   httpbody.FramingChunked,
			bodyBytes: 2,
		},
		{
			name:      "chunk data that contains CRLF",
			resp:      "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n4\r\na\r\nb\r\n0\r\n\r\n",
			code:      200,
			framing:   httpbody.FramingChunked,
			bodyBytes: 4,
		},
		{
			name:      "no header fields",
			resp:      "HTTP/1.0 200 OK\r\n\r\nbody",
			code:      200,
			framing:   httpbody.FramingClose,
			bodyBytes: 4,
		},
		{
			name:      "body ends at connection close",
			resp:      "HTTP/1.0 200 OK\r\nServer: x\r\n\r\nanything",
			code:      200,
			framing:   httpbody.FramingClose,
			bodyBytes: 8,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := httpbody.Check([]byte(tt.resp))
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			if got.StatusCode != tt.code || got.Framing != tt.framing || got.BodyBytes != tt.bodyBytes {
				t.Errorf("got code %d, framing %s, %d body bytes; want %d, %s, %d",
					got.StatusCode, got.Framing, got.BodyBytes, tt.code, tt.framing, tt.bodyBytes)
			}
		})
	}
}

func TestCheckStatusLine(t *testing.T) {
	got, err := httpbody.Check([]byte("HTTP/1.1 401 Unauthorized\r\nContent-Length: 0\r\n\r\n"))
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if want := "HTTP/1.1 401 Unauthorized"; got.StatusLine != want {
		t.Errorf("StatusLine = %q, want %q", got.StatusLine, want)
	}
}

func TestCheckErrors(t *testing.T) {
	tests := []struct {
		name string
		resp string
		want error
	}{
		{"empty", "", httpbody.ErrTruncated},
		{"headers cut off", "HTTP/1.1 200 OK\r\nContent-Len", httpbody.ErrTruncated},
		{"content length body cut off", "HTTP/1.1 200 OK\r\nContent-Length: 10\r\n\r\nshort", httpbody.ErrTruncated},
		{"content length body too long", "HTTP/1.1 200 OK\r\nContent-Length: 1\r\n\r\nlong", httpbody.ErrMalformed},
		{"chunk cut off", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\nA\r\n01234", httpbody.ErrTruncated},
		{"chunk size line cut off", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n", httpbody.ErrTruncated},
		{"last chunk without empty line", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n", httpbody.ErrTruncated},
		{"trailer cut off", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n0\r\nX-T: 1\r\n", httpbody.ErrTruncated},
		{"data after last chunk", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\nextra", httpbody.ErrMalformed},
		{"chunk without CRLF after data", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\nokXX0\r\n\r\n", httpbody.ErrMalformed},
		{"bad chunk size", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\nzz\r\n", httpbody.ErrMalformed},
		{"bad content length", "HTTP/1.1 200 OK\r\nContent-Length: -1\r\n\r\n", httpbody.ErrMalformed},
		{"not HTTP", "SSH-2.0-OpenSSH\r\n\r\n", httpbody.ErrMalformed},
		{"status code missing", "HTTP/1.1\r\n\r\n", httpbody.ErrMalformed},
		{"header without colon", "HTTP/1.1 200 OK\r\nBroken\r\n\r\n", httpbody.ErrMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := httpbody.Check([]byte(tt.resp))
			if !errors.Is(err, tt.want) {
				t.Errorf("Check error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestBodyDecodesChunks(t *testing.T) {
	tests := []struct {
		name, resp, body string
	}{
		{"content length", "HTTP/1.1 200 OK\r\nContent-Length: 5\r\n\r\nhello", "hello"},
		{"chunked", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n3\r\n{\"a\r\n4;ext=1\r\n\":1}\r\n0\r\n\r\n", `{"a":1}`},
		{"chunked with trailer", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\nok\r\n0\r\nX-T: 1\r\n\r\n", "ok"},
		{"empty chunked", "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\n", ""},
	}
	for _, tt := range tests {
		_, body, err := httpbody.Body([]byte(tt.resp))
		if err != nil || string(body) != tt.body {
			t.Errorf("%s: got %q, %v; want %q", tt.name, body, err, tt.body)
		}
	}
}

func TestBodyRejectsTruncated(t *testing.T) {
	resp := "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nab"
	if _, _, err := httpbody.Body([]byte(resp)); !errors.Is(err, httpbody.ErrTruncated) {
		t.Errorf("got %v, want ErrTruncated", err)
	}
}
