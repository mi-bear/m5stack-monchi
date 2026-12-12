package test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/mi-bear/m5stack-monchi/assets/font"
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

func TestTextsCanBeShown(t *testing.T) {
	for _, text := range dialogue.Texts() {
		for _, r := range strings.ReplaceAll(text, "\n", "") {
			if !dialogue.CanShow(r) {
				t.Errorf("%q: CanShow(%q) is false", text, r)
			}
		}
	}
}

// fontRunes returns the runes in the generated font. Its OffsetMap holds
// 6 bytes per glyph: the rune in 3 bytes, then the offset.
func fontRunes() map[rune]bool {
	m := font.Rounded18.OffsetMap
	runes := map[rune]bool{}
	for i := 0; i+6 <= len(m); i += 6 {
		runes[rune(m[i])<<16|rune(m[i+1])<<8|rune(m[i+2])] = true
	}
	return runes
}

// The font must have every rune that CanShow accepts; a missing glyph
// would be drawn as another one.
func TestFontHasShowableRunes(t *testing.T) {
	have := fontRunes()
	for _, r := range dialogue.ShowableRunes() {
		if !have[r] {
			t.Errorf("the font has no %q (U+%04X); run go generate ./assets/font", r, r)
		}
	}
	for r := rune(' '); r <= '~'; r++ {
		if !have[r] {
			t.Errorf("the font has no ASCII %q", r)
		}
	}
}

func TestFontStringsUpToDate(t *testing.T) {
	got, err := os.ReadFile("../assets/font/fontstrings.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join(dialogue.Texts(), "\n") + "\n" + dialogue.ShowableRunes() + "\n"
	if string(got) != want {
		t.Error("assets/font/fontstrings.txt is stale; run go generate ./assets/font")
	}
}

func TestParseReply(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		wantAnim sprite.Anim
		wantText string
	}{
		{"wave", "[wave]こんにちはモン！", sprite.Wave, "こんにちはモン！"},
		{"jump", "[jump]やったモン！", sprite.Jump, "やったモン！"},
		{"cheers", "[cheers]かんぱーいモン！", sprite.Cheers, "かんぱーいモン！"},
		{"drink", "[drink]ごくごくモン", sprite.Drink, "ごくごくモン"},
		{"sleep", "[sleep]おやすみモン", sprite.Sleep, "おやすみモン"},
		{"sit", "[sit]ゆっくりするモン", sprite.Sit, "ゆっくりするモン"},
		{"laptop", "[laptop]しらべるモン", sprite.Laptop, "しらべるモン"},
		{"handsup", "[handsup]そうなんだモン", sprite.HandsUp, "そうなんだモン"},
		{"spaces and capitals", " [ Wave ]\nこんにちはモン", sprite.Wave, "こんにちはモン"},
		{"unknown tag is not shown", "[dance]おどるモン", sprite.HandsUp, "おどるモン"},
		{"no tag", "そうなんだモン", sprite.HandsUp, "そうなんだモン"},
		{"toast without a tag", "かんぱーいモン！", sprite.Cheers, "かんぱーいモン！"},
		{"toast with another tag", "[jump]カンパイだモン", sprite.Cheers, "カンパイだモン"},
		{"tag only", "[wave]", sprite.Wave, ""},
		{"unclosed tag", "[wave", sprite.HandsUp, "[wave"},
		{"empty", "", sprite.HandsUp, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dialogue.ParseReply(tt.raw)
			if got.Anim != tt.wantAnim || got.Text != tt.wantText {
				t.Errorf("ParseReply(%q) = %+v, want anim %d, text %q", tt.raw, got, tt.wantAnim, tt.wantText)
			}
		})
	}
}

// The model only picks an animation that the instructions name.
func TestInstructionsNameEveryReplyAnim(t *testing.T) {
	tags := dialogue.AnimTags()
	if len(tags) != 8 {
		t.Errorf("got %d tags, want 8", len(tags))
	}
	for _, tag := range tags {
		if !strings.Contains(dialogue.ReplyInstructions, "["+tag+"]") {
			t.Errorf("ReplyInstructions does not name [%s]", tag)
		}
	}
}
