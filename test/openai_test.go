package test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"strings"
	"testing"

	"github.com/mi-bear/m5stack-monchi/internal/openai"
)

func TestWAVHeader(t *testing.T) {
	const dataBytes, rate = 81280, 16000
	h := openai.WAVHeader(dataBytes, rate)
	le := binary.LittleEndian
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"RIFF", string(h[0:4]), "RIFF"},
		{"RIFF size", le.Uint32(h[4:]), uint32(36 + dataBytes)},
		{"WAVE fmt", string(h[8:16]), "WAVEfmt "},
		{"fmt size", le.Uint32(h[16:]), uint32(16)},
		{"PCM", le.Uint16(h[20:]), uint16(1)},
		{"channels", le.Uint16(h[22:]), uint16(1)},
		{"rate", le.Uint32(h[24:]), uint32(rate)},
		{"byte rate", le.Uint32(h[28:]), uint32(rate * 2)},
		{"block align", le.Uint16(h[32:]), uint16(2)},
		{"bits", le.Uint16(h[34:]), uint16(16)},
		{"data", string(h[36:40]), "data"},
		{"data size", le.Uint32(h[40:]), uint32(dataBytes)},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestTranscriptionFormParses(t *testing.T) {
	audio := []byte{1, 2, 3, 4}
	wav := openai.WAVHeader(len(audio), 16000)
	head, tail := openai.TranscriptionForm()
	body := head + string(wav[:]) + string(audio) + tail

	_, params, err := mime.ParseMediaType(openai.MultipartContentType)
	if err != nil {
		t.Fatal(err)
	}
	r := multipart.NewReader(strings.NewReader(body), params["boundary"])
	fields := map[string]string{}
	var file []byte
	for {
		part, err := r.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(part)
		if err != nil {
			t.Fatal(err)
		}
		if part.FormName() == "file" {
			if part.FileName() != "speech.wav" {
				t.Errorf("file name %q", part.FileName())
			}
			file = data
			continue
		}
		fields[part.FormName()] = string(data)
	}
	want := map[string]string{"model": openai.TranscriptionModel, "languages[]": "ja", "response_format": "json"}
	for k, v := range want {
		if fields[k] != v {
			t.Errorf("field %s: got %q, want %q", k, fields[k], v)
		}
	}
	if !bytes.Equal(file, append(wav[:], audio...)) {
		t.Errorf("file part is %d bytes, want the WAV header and the audio", len(file))
	}
}

func TestRequestHead(t *testing.T) {
	head, err := openai.RequestHead(openai.ResponsesPath, "sk-test", openai.JSONContentType, 42)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"POST /v1/responses HTTP/1.1\r\n",
		"Host: api.openai.com\r\n",
		"Authorization: Bearer sk-test\r\n",
		"Content-Type: application/json\r\n",
		"Content-Length: 42\r\n",
		"Connection: close\r\n",
	} {
		if !strings.Contains(head, want) {
			t.Errorf("head is missing %q", want)
		}
	}
	if !strings.HasSuffix(head, "\r\n\r\n") {
		t.Error("head does not end with an empty line")
	}
}

func TestRequestHeadRejectsControlCharacters(t *testing.T) {
	for _, key := range []string{"sk-a\r\nX-Evil: 1", "sk-a\n", "sk-\x00"} {
		if _, err := openai.RequestHead(openai.ResponsesPath, key, openai.JSONContentType, 1); !errors.Is(err, openai.ErrHeaderValue) {
			t.Errorf("key %q: got %v, want ErrHeaderValue", key, err)
		}
	}
}

func TestReplyRequestIsValidJSON(t *testing.T) {
	heard := "かんぱい \"です\"\n\\ \x01 \xff"
	b := openai.ReplyRequest("せつめい\n- いち", heard, 120)
	var req struct {
		Model           string `json:"model"`
		Instructions    string `json:"instructions"`
		Input           string `json:"input"`
		MaxOutputTokens int    `json:"max_output_tokens"`
		Reasoning       struct {
			Effort string `json:"effort"`
		} `json:"reasoning"`
		Store *bool `json:"store"`
	}
	if err := json.Unmarshal(b, &req); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	if req.Model != openai.ReplyModel || req.Instructions != "せつめい\n- いち" || req.MaxOutputTokens != 120 ||
		req.Reasoning.Effort != "none" || req.Store == nil || *req.Store {
		t.Errorf("unexpected request %+v", req)
	}
	// Invalid UTF-8 becomes U+FFFD.
	if want := "かんぱい \"です\"\n\\ \x01 �"; req.Input != want {
		t.Errorf("input: got %q, want %q", req.Input, want)
	}
}

func TestTranscriptText(t *testing.T) {
	tests := []struct {
		name, body, want string
		err              error
	}{
		{"plain", `{"text":"かんぱい","usage":{"type":"duration","seconds":2}}`, "かんぱい", nil},
		{"spaces and escapes", "{\n  \"text\" : \"\\u304b\\u3093 \\\"x\\\" \\ud83c\\udf7a\\n\"\n}", "かん \"x\" 🍺\n", nil},
		{"lone surrogate", `{"text":"\ud83c!"}`, "�!", nil},
		{"empty text", `{"text":""}`, "", nil},
		{"no text", `{"usage":{}}`, "", openai.ErrNoText},
		{"empty body", ``, "", openai.ErrNoText},
		{"unterminated", `{"text":"abc`, "", openai.ErrBadJSON},
		{"bad escape", `{"text":"\q"}`, "", openai.ErrBadJSON},
		{"short unicode escape", `{"text":"\u30"}`, "", openai.ErrBadJSON},
		{"raw newline", "{\"text\":\"a\nb\"}", "", openai.ErrBadJSON},
	}
	for _, tt := range tests {
		got, err := openai.TranscriptText([]byte(tt.body))
		if !errors.Is(err, tt.err) || got != tt.want {
			t.Errorf("%s: got %q, %v; want %q, %v", tt.name, got, err, tt.want, tt.err)
		}
	}
}

// replyBody is shaped like a Responses API answer: the "text" key of the
// format settings and the instructions come before the output.
const replyBody = `{
  "id": "resp_1",
  "object": "response",
  "instructions": "say \"text\": no",
  "output": [
    {"type": "reasoning", "summary": []},
    {"type": "message", "role": "assistant", "content": [
      {"type": "output_text", "annotations": [], "text": "かんぱーいモン！"}
    ]}
  ],
  "text": {"format": {"type": "text"}},
  "usage": {"input_tokens": 10}
}`

func TestReplyText(t *testing.T) {
	got, err := openai.ReplyText([]byte(replyBody))
	if err != nil || got != "かんぱーいモン！" {
		t.Errorf("got %q, %v", got, err)
	}
	// "text" holds an object before any output_text.
	if _, err := openai.ReplyText([]byte(`{"text":{"format":{"type":"text"}},"output":[]}`)); !errors.Is(err, openai.ErrNoText) {
		t.Errorf("no output: got %v, want ErrNoText", err)
	}
}

func TestErrorCode(t *testing.T) {
	tests := []struct{ body, want string }{
		{`{"error":{"message":"Incorrect API key provided: sk-ab***yz","type":"invalid_request_error","param":null,"code":"invalid_api_key"}}`, "invalid_api_key"},
		{`{"error":{"message":"m","type":"server_error","param":null,"code":null}}`, "server_error"},
		{`<html>bad gateway</html>`, "unknown"},
	}
	for _, tt := range tests {
		if got := openai.ErrorCode([]byte(tt.body)); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.body, got, tt.want)
		}
	}
}

func TestReplyStatus(t *testing.T) {
	tests := []struct{ body, status, reason string }{
		{replyBody, "unknown", ""},
		{`{"id":"r","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[]}`, "incomplete", "max_output_tokens"},
		{`{"id":"r","status":"completed","incomplete_details":null}`, "completed", ""},
	}
	for _, tt := range tests {
		status, reason := openai.ReplyStatus([]byte(tt.body))
		if status != tt.status || reason != tt.reason {
			t.Errorf("%s: got %q, %q; want %q, %q", tt.body, status, reason, tt.status, tt.reason)
		}
	}
}

func TestReplyTextKeyOrder(t *testing.T) {
	tests := []struct {
		name, body, want string
		err              error
	}{
		{"text before type", `{"output":[{"type":"message","content":[{"annotations":[],"logprobs":[],"text":"そうだモン","type":"output_text"}]}],"text":{"format":{"type":"text"}}}`, "そうだモン", nil},
		{"format settings first", `{"text":{"format":{"type":"text"}},"output":[{"content":[{"text":"うん","type":"output_text"}]}]}`, "うん", nil},
		{"type key holds an object elsewhere", `{"text":"x","type":{"a":"output_text"},"output":[]}`, "", openai.ErrNoText},
		{"array string is not a value", `{"type":"output_text","list":["text"],"text":"ok"}`, "ok", nil},
		{"no text in part", `{"output":[{"content":[{"type":"output_text"}]}]}`, "", openai.ErrNoText},
		{"refusal", `{"output":[{"content":[{"type":"refusal","refusal":"no"}]}]}`, "", openai.ErrNoText},
		{"unbalanced", `}`, "", openai.ErrBadJSON},
	}
	for _, tt := range tests {
		got, err := openai.ReplyText([]byte(tt.body))
		if !errors.Is(err, tt.err) || got != tt.want {
			t.Errorf("%s: got %q, %v; want %q, %v", tt.name, got, err, tt.want, tt.err)
		}
	}
}

func TestReplyTypes(t *testing.T) {
	got := openai.ReplyTypes([]byte(`{"output":[{"type":"reasoning"},{"type":"message","content":[{"type":"refusal","refusal":"no"}]}],"text":{"format":{"type":"text"}}}`))
	want := []string{"reasoning", "refusal", "message", "text"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("got %v, want %v", got, want)
	}
}
