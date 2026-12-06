package openai

import (
	"errors"
	"unicode/utf16"
	"unicode/utf8"
)

// The firmware reads a few strings from the responses instead of decoding
// them with encoding/json, which would add its reflection code to the ROM.

var (
	// ErrNoText means that the response has no text where it should be.
	ErrNoText = errors.New("openai: the response has no text")
	// ErrBadJSON means that a JSON string in the response is malformed.
	ErrBadJSON = errors.New("openai: malformed JSON string")
)

// TranscriptText returns the "text" field of a transcription response
// ({"text": "...", "usage": {...}}).
func TranscriptText(body []byte) (string, error) {
	return findString(body, "", "text")
}

// ReplyText returns the text of the first output_text part of a Responses
// API response: output[].content[] {"type": "output_text", "text": "..."}.
// The keys of a part may come in any order. The response also has a "text"
// key that holds the format settings as an object; it is not a part.
func ReplyText(body []byte) (string, error) {
	text, _, err := findPartText(body, "output_text")
	return text, err
}

// ReplyTypes returns the "type" strings of the objects in a response, in
// the order their objects end, for logging when ReplyText finds no text.
// They hold no words of the exchange.
func ReplyTypes(body []byte) []string {
	_, types, _ := findPartText(body, "")
	return types
}

// ReplyStatus returns the status of a Responses API response and, when it
// is incomplete, the reason ("max_output_tokens" or "content_filter"). It
// holds no words of the exchange, so it can be logged.
func ReplyStatus(body []byte) (status, reason string) {
	status, err := findString(body, "", "status")
	if err != nil {
		status = "unknown"
	}
	reason, _ = findString(body, "incomplete_details", "reason")
	return status, reason
}

// ErrorCode returns the code of an error response, or its type when the
// code is null. It does not return the message, which can quote part of
// the API key.
func ErrorCode(body []byte) string {
	if code, err := findString(body, "error", "code"); err == nil {
		return code
	}
	if typ, err := findString(body, "error", "type"); err == nil {
		return typ
	}
	return "unknown"
}

// findString returns the string value of the first key named key that
// comes after a string equal to after. An empty after matches from the
// start.
func findString(body []byte, after, key string) (string, error) {
	seen := after == ""
	for i := 0; i < len(body); i++ {
		if body[i] != '"' {
			continue
		}
		s, end, err := readString(body, i)
		if err != nil {
			return "", err
		}
		i = end - 1
		if seen && s == key {
			if j := skipSpace(body, end); j < len(body) && body[j] == ':' {
				if v := skipSpace(body, j+1); v < len(body) && body[v] == '"' {
					value, _, err := readString(body, v)
					return value, err
				}
			}
		}
		// after may be a key ("error") or a value ("output_text").
		if s == after {
			seen = true
		}
	}
	return "", ErrNoText
}

// jsonFrame is an object or array that the scanner is inside. For an
// object it keeps the last key and the "type" and "text" strings seen.
type jsonFrame struct {
	isObject bool
	key      string
	typ      string
	text     string
	hasText  bool
}

// findPartText returns the "text" string of the first object whose "type"
// string is typ, and the types of the objects that ended before it.
func findPartText(body []byte, typ string) (string, []string, error) {
	var stack []jsonFrame
	var types []string
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '{', '[':
			stack = append(stack, jsonFrame{isObject: body[i] == '{'})
		case '}', ']':
			if len(stack) == 0 {
				return "", types, ErrBadJSON
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if top.typ != "" {
				types = append(types, top.typ)
			}
			if top.isObject && typ != "" && top.typ == typ && top.hasText {
				return top.text, types, nil
			}
		case '"':
			s, end, err := readString(body, i)
			if err != nil {
				return "", types, err
			}
			i = end - 1
			if len(stack) == 0 || !stack[len(stack)-1].isObject {
				continue
			}
			top := &stack[len(stack)-1]
			if j := skipSpace(body, end); j < len(body) && body[j] == ':' {
				top.key = s
				continue
			}
			switch top.key {
			case "type":
				top.typ = s
			case "text":
				top.text, top.hasText = s, true
			}
			top.key = ""
		case ',':
			if len(stack) > 0 {
				stack[len(stack)-1].key = ""
			}
		}
	}
	return "", types, ErrNoText
}

func skipSpace(b []byte, i int) int {
	for i < len(b) && (b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r') {
		i++
	}
	return i
}

// readString decodes the JSON string that starts with the quote at b[start]
// and returns it with the index just past its closing quote.
func readString(b []byte, start int) (string, int, error) {
	var out []byte
	for i := start + 1; i < len(b); {
		c := b[i]
		switch {
		case c == '"':
			return string(out), i + 1, nil
		case c < ' ':
			return "", 0, ErrBadJSON
		case c != '\\':
			out = append(out, c)
			i++
			continue
		}
		if i+1 >= len(b) {
			return "", 0, ErrBadJSON
		}
		esc := b[i+1]
		i += 2
		switch esc {
		case '"', '\\', '/':
			out = append(out, esc)
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			r, n, ok := readEscapedRune(b[i:])
			if !ok {
				return "", 0, ErrBadJSON
			}
			out = utf8.AppendRune(out, r)
			i += n
		default:
			return "", 0, ErrBadJSON
		}
	}
	return "", 0, ErrBadJSON
}

// readEscapedRune reads the hex digits after "\u", and a second "\uXXXX"
// when the first is the high half of a surrogate pair. A lone surrogate
// becomes U+FFFD. It returns the rune and the bytes read.
func readEscapedRune(b []byte) (rune, int, bool) {
	r, ok := hex4(b)
	if !ok {
		return 0, 0, false
	}
	if !utf16.IsSurrogate(r) {
		return r, 4, true
	}
	if len(b) >= 10 && b[4] == '\\' && b[5] == 'u' {
		if low, ok := hex4(b[6:]); ok {
			if pair := utf16.DecodeRune(r, low); pair != utf8.RuneError {
				return pair, 10, true
			}
		}
	}
	return utf8.RuneError, 4, true
}

func hex4(b []byte) (rune, bool) {
	if len(b) < 4 {
		return 0, false
	}
	var r rune
	for _, c := range b[:4] {
		var d byte
		switch {
		case '0' <= c && c <= '9':
			d = c - '0'
		case 'a' <= c && c <= 'f':
			d = c - 'a' + 10
		case 'A' <= c && c <= 'F':
			d = c - 'A' + 10
		default:
			return 0, false
		}
		r = r<<4 | rune(d)
	}
	return r, true
}

// AppendJSONString appends s to dst as a JSON string. Invalid UTF-8 becomes
// U+FFFD, because JSON text must be valid UTF-8 (RFC 8259 section 8.1).
func AppendJSONString(dst []byte, s string) []byte {
	const hexDigits = "0123456789abcdef"
	dst = append(dst, '"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			dst = append(dst, '\\', byte(r))
		case r == '\n':
			dst = append(dst, `\n`...)
		case r == '\r':
			dst = append(dst, `\r`...)
		case r == '\t':
			dst = append(dst, `\t`...)
		case r < ' ':
			dst = append(dst, '\\', 'u', '0', '0', hexDigits[r>>4], hexDigits[r&0xf])
		default:
			dst = utf8.AppendRune(dst, r)
		}
	}
	return append(dst, '"')
}
