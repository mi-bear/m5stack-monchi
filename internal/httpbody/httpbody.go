// Package httpbody checks that a raw HTTP/1.1 response was received in full.
//
// The check runs on the bytes read from a connection that the server closed
// ("Connection: close"). It follows the body framing of RFC 9112 section 6:
// Transfer-Encoding: chunked, then Content-Length, then the end of the
// connection.
package httpbody

import (
	"bytes"
	"errors"
	"strconv"
)

// Framing says how the end of the body was found.
type Framing string

const (
	FramingChunked       Framing = "chunked"
	FramingContentLength Framing = "content-length"
	// FramingClose means that the body ends when the connection closes.
	// The caller must only pass bytes that were read up to the end of the
	// connection.
	FramingClose Framing = "close"
)

// Result describes a response that was received in full.
type Result struct {
	StatusLine string
	StatusCode int
	Framing    Framing
	// BodyBytes is the length of the body after chunked decoding.
	BodyBytes int
}

var (
	// ErrTruncated means that the response ended before its framing says
	// it should.
	ErrTruncated = errors.New("httpbody: response is truncated")
	// ErrMalformed means that the response does not follow HTTP/1.1.
	ErrMalformed = errors.New("httpbody: response is malformed")
)

var (
	crlf         = []byte("\r\n")
	headerEnd    = []byte("\r\n\r\n")
	statusPrefix = []byte("HTTP/1.")
	chunkedToken = []byte("chunked")
	headerTE     = []byte("Transfer-Encoding")
	headerCL     = []byte("Content-Length")
)

const statusCodeLen = 3 // RFC 9110 section 15: status codes have three digits

// Check parses resp and reports whether its body is complete.
func Check(resp []byte) (Result, error) {
	head, body, found := bytes.Cut(resp, headerEnd)
	if !found {
		return Result{}, ErrTruncated
	}
	statusLine, fields, _ := bytes.Cut(head, crlf)
	code, err := parseStatusCode(statusLine)
	if err != nil {
		return Result{}, err
	}
	result := Result{StatusLine: string(statusLine), StatusCode: code}

	chunked, contentLength, err := parseFraming(fields)
	if err != nil {
		return Result{}, err
	}
	switch {
	case chunked:
		result.Framing = FramingChunked
		result.BodyBytes, err = chunkedBodyBytes(body)
	case contentLength >= 0:
		result.Framing = FramingContentLength
		result.BodyBytes, err = contentLengthBodyBytes(body, contentLength)
	default:
		result.Framing = FramingClose
		result.BodyBytes = len(body)
	}
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

// Body checks resp like Check and returns its body. A chunked body is
// decoded in place, so resp is changed.
func Body(resp []byte) (Result, []byte, error) {
	result, err := Check(resp)
	if err != nil {
		return Result{}, nil, err
	}
	_, body, _ := bytes.Cut(resp, headerEnd)
	if result.Framing == FramingChunked {
		body = dechunk(body)
	}
	return result, body, nil
}

// dechunk moves the data of each chunk to the start of body and returns
// it. body must have passed chunkedBodyBytes. Data only moves toward the
// start, over bytes that were already read, so copy is safe.
func dechunk(body []byte) []byte {
	n := 0
	rest := body
	for {
		sizeLine, after, _ := bytes.Cut(rest, crlf)
		sizeHex, _, _ := bytes.Cut(sizeLine, []byte(";"))
		size, _ := strconv.ParseUint(string(bytes.TrimSpace(sizeHex)), 16, 31)
		if size == 0 {
			return body[:n]
		}
		n += copy(body[n:], after[:size])
		rest = after[int(size)+len(crlf):]
	}
}

// parseStatusCode reads the code from a line like "HTTP/1.1 200 OK".
func parseStatusCode(line []byte) (int, error) {
	if !bytes.HasPrefix(line, statusPrefix) {
		return 0, ErrMalformed
	}
	_, rest, found := bytes.Cut(line, []byte(" "))
	if !found || len(rest) < statusCodeLen {
		return 0, ErrMalformed
	}
	code, err := strconv.Atoi(string(rest[:statusCodeLen]))
	if err != nil {
		return 0, ErrMalformed
	}
	return code, nil
}

// parseFraming returns whether the body is chunked and its Content-Length,
// which is -1 when the header is absent.
func parseFraming(fields []byte) (chunked bool, contentLength int, err error) {
	contentLength = -1
	for line := range bytes.SplitSeq(fields, crlf) {
		if len(line) == 0 { // a response with no header fields
			continue
		}
		name, value, found := bytes.Cut(line, []byte(":"))
		if !found {
			return false, 0, ErrMalformed
		}
		value = bytes.TrimSpace(value)
		switch {
		case bytes.EqualFold(name, headerTE):
			chunked = bytes.Contains(bytes.ToLower(value), chunkedToken)
		case bytes.EqualFold(name, headerCL):
			n, err := strconv.Atoi(string(value))
			if err != nil || n < 0 {
				return false, 0, ErrMalformed
			}
			contentLength = n
		}
	}
	return chunked, contentLength, nil
}

func contentLengthBodyBytes(body []byte, contentLength int) (int, error) {
	switch {
	case len(body) < contentLength:
		return 0, ErrTruncated
	case len(body) > contentLength:
		return 0, ErrMalformed
	}
	return contentLength, nil
}

// chunkedBodyBytes decodes the chunk sizes and returns the total data length.
// The body must end with the last chunk ("0"), optional trailer fields and an
// empty line.
func chunkedBodyBytes(body []byte) (int, error) {
	total := 0
	for {
		sizeLine, rest, found := bytes.Cut(body, crlf)
		if !found {
			return 0, ErrTruncated
		}
		sizeHex, _, _ := bytes.Cut(sizeLine, []byte(";")) // drop chunk extensions
		size, err := strconv.ParseUint(string(bytes.TrimSpace(sizeHex)), 16, 31)
		if err != nil {
			return 0, ErrMalformed
		}
		if size == 0 {
			return total, checkTrailer(rest)
		}
		chunkEnd := int(size) + len(crlf)
		if len(rest) < chunkEnd {
			return 0, ErrTruncated
		}
		if !bytes.Equal(rest[size:chunkEnd], crlf) {
			return 0, ErrMalformed
		}
		total += int(size)
		body = rest[chunkEnd:]
	}
}

// checkTrailer checks the part after the last chunk: trailer fields, if
// any, and the empty line that ends the message.
func checkTrailer(rest []byte) error {
	if after, noTrailer := bytes.CutPrefix(rest, crlf); noTrailer {
		if len(after) > 0 {
			return ErrMalformed
		}
		return nil
	}
	_, after, found := bytes.Cut(rest, headerEnd)
	switch {
	case !found:
		return ErrTruncated
	case len(after) > 0:
		return ErrMalformed
	}
	return nil
}
