// Package screentext holds the rules for text in the speech bubble. It
// imports nothing from this module, so that tools/phrasegen can check
// phrases.json even when the generated code is missing or broken.
package screentext

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	// MaxLineRunes is how many full-width characters fit on one line.
	MaxLineRunes = 14
	// MaxLines is how many lines fit in the bubble.
	MaxLines = 3
	// EnrollTakes is how many recordings are made for each phrase. It is
	// here because the enrollment prompt shows it.
	EnrollTakes = 3
)

// Check reports whether text fits the bubble.
func Check(text string) error {
	lines := strings.Split(text, "\n")
	if len(lines) > MaxLines {
		return fmt.Errorf("%d lines, at most %d fit", len(lines), MaxLines)
	}
	for _, line := range lines {
		if n := utf8.RuneCountInString(line); n > MaxLineRunes {
			return fmt.Errorf("line %q has %d characters, at most %d fit", line, n, MaxLineRunes)
		}
	}
	return nil
}

// EnrollPrompt asks the user to say words, for take (1-based) of
// EnrollTakes.
func EnrollPrompt(words string, take int) string {
	return fmt.Sprintf("「%s」って\nいってモン (%d/%d)", words, take, EnrollTakes)
}
