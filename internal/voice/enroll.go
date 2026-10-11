package voice

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// EnrollLinePrefix starts a serial output line that carries one template
// record, hex encoded.
const EnrollLinePrefix = "ENROLL "

// maxEnrollLineBytes fits a hex-encoded record of MaxFrames frames.
const maxEnrollLineBytes = 2*(MaxFrames*bytesPerFrame+maxKeyLen+3) + len(EnrollLinePrefix) + 64

// ParseEnrollLog collects template records from a serial log. Lines
// without EnrollLinePrefix, such as debug output, are skipped.
func ParseEnrollLog(r io.Reader) ([]Template, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 4096), maxEnrollLineBytes)
	var templates []Template
	for lineNo := 1; scanner.Scan(); lineNo++ {
		_, payload, found := strings.Cut(scanner.Text(), EnrollLinePrefix)
		if !found {
			continue
		}
		record, err := hex.DecodeString(strings.TrimSpace(payload))
		if err != nil {
			return nil, fmt.Errorf("line %d: decode hex: %w", lineNo, err)
		}
		t, err := ParseRecord(record)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}
		templates = append(templates, t)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read enroll log: %w", err)
	}
	return templates, nil
}
