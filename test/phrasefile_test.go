package test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/mi-bear/m5stack-monchi/internal/phrasefile"
	"github.com/mi-bear/m5stack-monchi/internal/screentext"
	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

const validPhrase = `{"key": "ohayo", "words": "おはよう", "reply": "おはようモン!\nがんばるモン", "anim": "handsup"}`

func TestParseValid(t *testing.T) {
	entries, err := phrasefile.Parse([]byte("[" + validPhrase + "]"))
	if err != nil {
		t.Fatal(err)
	}
	want := phrasefile.Entry{Key: "ohayo", Words: "おはよう", Reply: "おはようモン!\nがんばるモン", Anim: "handsup"}
	if len(entries) != 1 || entries[0] != want {
		t.Fatalf("got %+v, want [%+v]", entries, want)
	}
}

func TestParseRejects(t *testing.T) {
	longWords := strings.Repeat("あ", screentext.MaxLineRunes)
	cases := map[string]struct {
		json string
		want string // part of the error message
	}{
		"not JSON":        {`[{"key":`, "phrases.json"},
		"empty list":      {`[]`, "no phrases"},
		"unknown field":   {`[{"key": "a", "words": "あ", "reply": "う", "anim": "sit", "voice": "x"}]`, "voice"},
		"uppercase key":   {`[{"key": "Ohayo", "words": "あ", "reply": "う", "anim": "sit"}]`, "key must be"},
		"empty key":       {`[{"key": "", "words": "あ", "reply": "う", "anim": "sit"}]`, "key must be"},
		"long key":        {`[{"key": "` + strings.Repeat("a", 33) + `", "words": "あ", "reply": "う", "anim": "sit"}]`, "key must be"},
		"duplicate key":   {"[" + validPhrase + "," + validPhrase + "]", "used twice"},
		"empty words":     {`[{"key": "a", "words": "", "reply": "う", "anim": "sit"}]`, "words must be"},
		"words two lines": {`[{"key": "a", "words": "あ\nい", "reply": "う", "anim": "sit"}]`, "words must be"},
		"long words":      {`[{"key": "a", "words": "` + longWords + `", "reply": "う", "anim": "sit"}]`, "too long"},
		"empty reply":     {`[{"key": "a", "words": "あ", "reply": "", "anim": "sit"}]`, "reply is empty"},
		"four lines":      {`[{"key": "a", "words": "あ", "reply": "1\n2\n3\n4", "anim": "sit"}]`, "4 lines"},
		"long line":       {`[{"key": "a", "words": "あ", "reply": "` + strings.Repeat("う", 15) + `", "anim": "sit"}]`, "15 characters"},
		"unknown anim":    {`[{"key": "a", "words": "あ", "reply": "う", "anim": "dance"}]`, "unknown anim"},
	}
	for name, c := range cases {
		_, err := phrasefile.Parse([]byte(c.json))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want one mentioning %q", name, err, c.want)
		}
	}
}

func TestParseReportsEveryProblem(t *testing.T) {
	_, err := phrasefile.Parse([]byte(`[{"key": "A", "words": "", "reply": "", "anim": "dance"}]`))
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{"key must be", "words must be", "reply is empty", "unknown anim"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestWordsUpToTheLimitFit(t *testing.T) {
	// 「」って takes 4 of the 14 characters on the prompt's first line.
	words := strings.Repeat("あ", screentext.MaxLineRunes-4)
	json := `[{"key": "a", "words": "` + words + `", "reply": "う", "anim": "sit"}]`
	if _, err := phrasefile.Parse([]byte(json)); err != nil {
		t.Fatalf("%d characters of words: %v", len(words)/3, err)
	}
}

func TestAnimIdentsCoverEverySprite(t *testing.T) {
	if len(phrasefile.AnimIdents) != int(sprite.NumAnims) {
		t.Fatalf("%d anim names for %d animations", len(phrasefile.AnimIdents), sprite.NumAnims)
	}
}

func TestGenerateEscapesText(t *testing.T) {
	src, err := phrasefile.Generate([]phrasefile.Entry{{Key: "q", Words: `"あ"`, Reply: "う\nえ", Anim: "sit"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`Words: "\"あ\""`, `Text: "う\nえ"`, "sprite.Sit"} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("generated code lacks %s:\n%s", want, src)
		}
	}
}

// The generated file must match phrases.json, so that editing the JSON
// without running go generate fails here and in CI.
func TestGeneratedPhrasesAreUpToDate(t *testing.T) {
	data, err := os.ReadFile("../phrases.json")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := phrasefile.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	want, err := phrasefile.Generate(entries)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../internal/dialogue/phrases_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("internal/dialogue/phrases_gen.go is out of date; run go generate ./internal/dialogue ./assets/font")
	}
}
