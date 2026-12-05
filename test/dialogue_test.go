package test

import (
	"slices"
	"testing"

	"github.com/mi-bear/m5stack-monchi/internal/dialogue"
	"github.com/mi-bear/m5stack-monchi/internal/screentext"
	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

func TestTextsFitBubble(t *testing.T) {
	for _, text := range dialogue.Texts() {
		if err := screentext.Check(text); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestFillersRotate(t *testing.T) {
	var c dialogue.Conversation
	texts := dialogue.Texts()
	var prev dialogue.Reply
	for i := range 4 {
		got := c.Filler()
		if got.Anim != sprite.Sit {
			t.Errorf("filler %d: got anim %d, want sprite.Sit", i, got.Anim)
		}
		if got == prev {
			t.Errorf("filler %d: %q repeated", i, got.Text)
		}
		if !slices.Contains(texts, got.Text) {
			t.Errorf("filler %d: Texts() is missing %q", i, got.Text)
		}
		prev = got
	}
}

func TestTextsIncludePoseMessages(t *testing.T) {
	texts := dialogue.Texts()
	for _, want := range []string{dialogue.SleepText, dialogue.WalkText} {
		if !slices.Contains(texts, want) {
			t.Errorf("Texts() is missing %q", want)
		}
	}
}
