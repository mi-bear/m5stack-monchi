// Package screentext holds the rules for text in the speech bubble.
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
