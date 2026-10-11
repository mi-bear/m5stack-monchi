package test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mi-bear/m5stack-monchi/internal/dialogue"
	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

func TestPhraseKeysAreUniqueASCII(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range dialogue.Phrases {
		if seen[p.Key] {
			t.Errorf("duplicate key %q", p.Key)
		}
		seen[p.Key] = true
		for _, r := range p.Key {
			if r > 0x7F {
				t.Errorf("key %q is not ASCII", p.Key)
			}
		}
		if p.Reply.Anim >= sprite.NumAnims {
			t.Errorf("key %q uses unknown anim %d", p.Key, p.Reply.Anim)
		}
	}
}

func TestTextsFitBubble(t *testing.T) {
	const maxLines = 3
	for _, text := range dialogue.Texts() {
		lines := strings.Split(text, "\n")
		if len(lines) > maxLines {
			t.Errorf("%q has %d lines", text, len(lines))
		}
		for _, line := range lines {
			if n := utf8.RuneCountInString(line); n > dialogue.MaxLineRunes {
				t.Errorf("%q has a line of %d runes", text, n)
			}
		}
	}
}

func TestRespondKnownKey(t *testing.T) {
	var c dialogue.Conversation
	want, _ := dialogue.Lookup("ohayo")
	if got := c.Respond("ohayo", true); got != want.Reply {
		t.Fatalf("got %+v, want %+v", got, want.Reply)
	}
}

func TestRespondFallsBackToFillers(t *testing.T) {
	var c dialogue.Conversation
	cases := []struct {
		key      string
		accepted bool
	}{
		{"ohayo", false},  // recognized but too far
		{"unknown", true}, // key not in Phrases
		{"", false},       // nothing heard
	}
	var prev dialogue.Reply
	for _, tc := range cases {
		got := c.Respond(tc.key, tc.accepted)
		if got.Anim != sprite.Sit {
			t.Errorf("%+v: got %+v, want a filler", tc, got)
		}
		if got == prev {
			t.Errorf("%+v: filler %q repeated", tc, got.Text)
		}
		prev = got
	}
}

func TestLookupUnknown(t *testing.T) {
	if _, ok := dialogue.Lookup("nope"); ok {
		t.Fatal("Lookup found an unknown key")
	}
}

func TestEnrollPrompt(t *testing.T) {
	got := dialogue.EnrollPrompt(dialogue.Phrases[0], 2)
	want := "「おはよう」って\nいってモン (2/3)"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestTextsIncludeEveryReply(t *testing.T) {
	all := strings.Join(dialogue.Texts(), "\n")
	for _, p := range dialogue.Phrases {
		if !strings.Contains(all, p.Reply.Text) {
			t.Errorf("Texts() is missing the reply for %q", p.Key)
		}
	}
}
