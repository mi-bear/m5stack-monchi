package test

import (
	"strings"
	"testing"

	"github.com/mi-bear/m5stack-monchi/internal/dialogue"
	"github.com/mi-bear/m5stack-monchi/internal/screentext"
)

func TestFit(t *testing.T) {
	tests := []struct {
		name, text, want string
	}{
		{"short", "かんぱーいモン！", "かんぱーいモン！"},
		{"drops kanji and emoji", "乾杯だモン🍺！", "だモン！"},
		{"wraps at 14", strings.Repeat("あ", 20), strings.Repeat("あ", 14) + "\n" + strings.Repeat("あ", 6)},
		{"cuts past 3 lines", strings.Repeat("い", 50), strings.Repeat("い", 14) + "\n" + strings.Repeat("い", 14) + "\n" + strings.Repeat("い", 14)},
		{"keeps newlines, drops empty lines", "うん\n\n  \nそうモン", "うん\nそうモン"},
		{"nothing left", "漢字🍺", ""},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		got := screentext.Fit(tt.text, dialogue.CanShow)
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
		if err := screentext.Check(got); err != nil {
			t.Errorf("%s: result does not fit: %v", tt.name, err)
		}
	}
}
