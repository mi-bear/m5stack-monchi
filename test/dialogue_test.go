package test

import (
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/mi-bear/m5stack-monchi/internal/dialogue"
	"github.com/mi-bear/m5stack-monchi/internal/screentext"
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
	for _, text := range dialogue.Texts() {
		if err := screentext.Check(text); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
}

// TestMissing builds its cases from dialogue.Phrases, so that it keeps
// passing when words are added to phrases.json.
func TestMissing(t *testing.T) {
	all := keysOf(dialogue.Phrases)
	if len(all) < 3 {
		t.Skip("needs at least 3 phrases")
	}
	first, last := all[0], all[len(all)-1]
	// Every key but the first and last, one of them twice, and a key that
	// is no longer in phrases.json.
	someEnrolled := append(slices.Clone(all[1:len(all)-1]), all[1], "old_word")
	cases := []struct {
		name     string
		enrolled iter.Seq[string]
		want     []string
	}{
		{"none enrolled", slices.Values([]string(nil)), all},
		{"all enrolled", slices.Values(all), nil},
		{"first and last missing", slices.Values(someEnrolled), []string{first, last}},
	}
	for _, c := range cases {
		if got := keysOf(dialogue.Missing(c.enrolled)); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func keysOf(phrases []dialogue.Phrase) []string {
	var keys []string
	for _, p := range phrases {
		keys = append(keys, p.Key)
	}
	return keys
}

func TestRespondKnownKey(t *testing.T) {
	var c dialogue.Conversation
	want := dialogue.Phrases[0]
	if got := c.Respond(want.Key, true); got != want.Reply {
		t.Fatalf("got %+v, want %+v", got, want.Reply)
	}
}

func TestRespondFallsBackToFillers(t *testing.T) {
	var c dialogue.Conversation
	cases := []struct {
		key      string
		accepted bool
	}{
		{dialogue.Phrases[0].Key, false}, // recognized but too far
		{"unknown", true},                // key not in Phrases
		{"", false},                      // nothing heard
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
	got := screentext.EnrollPrompt("おはよう", 2)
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

func TestTextsIncludePoseMessages(t *testing.T) {
	texts := dialogue.Texts()
	for _, want := range []string{dialogue.SleepText, dialogue.WalkText} {
		if !slices.Contains(texts, want) {
			t.Errorf("Texts() is missing %q", want)
		}
	}
}
