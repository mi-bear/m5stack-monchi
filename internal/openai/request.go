// Package openai builds the requests that Monchi sends to the OpenAI API and
// reads the answers. It does no I/O, so it runs in host tests.
package openai

import (
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
)

const (
	Host               = "api.openai.com"
	TranscriptionPath  = "/v1/audio/transcriptions"
	ResponsesPath      = "/v1/responses"
	TranscriptionModel = "gpt-transcribe"
	// ReplyModel is the smallest model in the catalog
	// (https://developers.openai.com/api/docs/models, 2026-12-06).
	ReplyModel = "gpt-6-luna"
	// TranscriptionLanguage is the ISO-639-1 code of what is spoken.
	TranscriptionLanguage = "ja"

	// boundary separates the multipart parts. The audio is sent with its
	// length known, but a parser still scans for the boundary, so it is
	// long enough not to occur in 80 KB of audio by chance.
	boundary             = "monchi-boundary-7f3a9c1e5b2d40868d1e"
	MultipartContentType = "multipart/form-data; boundary=" + boundary
	JSONContentType      = "application/json"
)

// WAV header fields for 16-bit mono PCM (RIFF WAVE, format tag 1).
const (
	WAVHeaderBytes   = 44
	wavFmtChunkBytes = 16
	wavFormatPCM     = 1
	wavChannels      = 1
	wavBitsPerSample = 16
	wavBytesPerFrame = wavChannels * wavBitsPerSample / 8
	// wavRIFFRest is the RIFF size minus the data: everything after the
	// RIFF size field up to the data.
	wavRIFFRest = WAVHeaderBytes - 8
)

// ErrHeaderValue means that a value would break the request header.
var ErrHeaderValue = errors.New("openai: header value holds a control character")

// WAVHeader returns the header of a 16-bit mono PCM WAV file whose samples
// take dataBytes bytes.
func WAVHeader(dataBytes, sampleRateHz int) [WAVHeaderBytes]byte {
	var h [WAVHeaderBytes]byte
	le := binary.LittleEndian
	copy(h[0:], "RIFF")
	le.PutUint32(h[4:], uint32(wavRIFFRest+dataBytes))
	copy(h[8:], "WAVEfmt ")
	le.PutUint32(h[16:], wavFmtChunkBytes)
	le.PutUint16(h[20:], wavFormatPCM)
	le.PutUint16(h[22:], wavChannels)
	le.PutUint32(h[24:], uint32(sampleRateHz))
	le.PutUint32(h[28:], uint32(sampleRateHz*wavBytesPerFrame))
	le.PutUint16(h[32:], wavBytesPerFrame)
	le.PutUint16(h[34:], wavBitsPerSample)
	copy(h[36:], "data")
	le.PutUint32(h[40:], uint32(dataBytes))
	return h
}

// The multipart body of a transcription request is formHead, the WAV file
// and formTail. The fields come before the file so that the file can be
// written straight from the recording buffer.
const (
	formHead = "--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"model\"\r\n\r\n" +
		TranscriptionModel + "\r\n" +
		"--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"languages[]\"\r\n\r\n" +
		TranscriptionLanguage + "\r\n" +
		"--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"response_format\"\r\n\r\n" +
		"json\r\n" +
		"--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"file\"; filename=\"speech.wav\"\r\n" +
		"Content-Type: audio/wav\r\n\r\n"
	formTail = "\r\n--" + boundary + "--\r\n"
)

// TranscriptionForm returns the parts of the multipart body that come
// before and after the WAV file.
func TranscriptionForm() (head, tail string) { return formHead, formTail }

// RequestHead returns the request line and header fields of a POST to path.
// The connection is closed after the response, so the response ends with
// the connection.
func RequestHead(path, apiKey, contentType string, contentLength int) (string, error) {
	if hasControl(apiKey) || hasControl(contentType) {
		return "", ErrHeaderValue
	}
	var b strings.Builder
	b.WriteString("POST " + path + " HTTP/1.1\r\n")
	b.WriteString("Host: " + Host + "\r\n")
	b.WriteString("Authorization: Bearer " + apiKey + "\r\n")
	b.WriteString("Content-Type: " + contentType + "\r\n")
	b.WriteString("Content-Length: " + strconv.Itoa(contentLength) + "\r\n")
	b.WriteString("User-Agent: monchi\r\nConnection: close\r\n\r\n")
	return b.String(), nil
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f })
}

// ReplyRequest returns the JSON body of a Responses API request that asks
// for a reply to heard. Reasoning is off, because the reply is short and
// must come fast, and store is off, so OpenAI does not keep the exchange
// for later requests.
func ReplyRequest(instructions, heard string, maxOutputTokens int) []byte {
	b := []byte(`{"model":"` + ReplyModel + `","instructions":`)
	b = AppendJSONString(b, instructions)
	b = append(b, `,"input":`...)
	b = AppendJSONString(b, heard)
	b = append(b, `,"max_output_tokens":`...)
	b = strconv.AppendInt(b, int64(maxOutputTokens), 10)
	b = append(b, `,"reasoning":{"effort":"none"},"store":false}`...)
	return b
}
