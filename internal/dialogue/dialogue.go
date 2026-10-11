// Package dialogue holds what Monchi can hear and how it answers.
//
// Every string shown on screen is listed here, because the Japanese font is
// generated from exactly these characters (see tools/fontstrings).
package dialogue

import (
	"fmt"

	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

// MaxLineRunes is how many full-width characters fit on one bubble line.
const MaxLineRunes = 14

// EnrollTakes is how many recordings are made for each phrase.
const EnrollTakes = 3

// Screen messages outside of replies.
const (
	PromptText      = "タッチして\nはなしかけてモン"
	ListeningText   = "きいてるモン…"
	ThinkingText    = "かんがえてるモン…"
	NoTemplatesText = "ことばがまだ\nとうろくされてないモン"
	EnrollDoneText  = "とうろくおわりモン!\nUSBでMacにおくってモン"
	RetryText       = "きこえなかったモン\nもういっかい!"
)

// Phrase is one word the user can say and Monchi's answer to it.
type Phrase struct {
	Key   string // ASCII id stored in the voice templates
	Words string // what the user says, shown while enrolling
	Reply Reply
}

// Reply is what Monchi shows in answer.
type Reply struct {
	Text string
	Anim sprite.Anim
}

var Phrases = []Phrase{
	{Key: "ohayo", Words: "おはよう", Reply: Reply{"おはようモン!\nきょうもがんばるモン", sprite.HandsUp}},
	{Key: "konnichiwa", Words: "こんにちは", Reply: Reply{"こんにちはモン!\nあえてうれしいモン", sprite.Wave}},
	{Key: "oyasumi", Words: "おやすみ", Reply: Reply{"おやすみモン…\nいいゆめみるモン", sprite.Sleep}},
	{Key: "arigato", Words: "ありがとう", Reply: Reply{"どういたしましてモン!", sprite.Jump}},
	{Key: "kawaii", Words: "かわいいね", Reply: Reply{"えへへ、てれるモン", sprite.Jump}},
	{Key: "genki", Words: "げんき?", Reply: Reply{"げんきいっぱいモン!", sprite.HandsUp}},
	{Key: "nanishiteru", Words: "なにしてるの?", Reply: Reply{"コードをかいてたモン", sprite.Laptop}},
	{Key: "monchi", Words: "モンチ", Reply: Reply{"よんだモン?", sprite.Wave}},
}

// fillers answer anything Monchi could not recognize.
var fillers = []Reply{
	{"うんうん、そうなんだモン", sprite.Sit},
	{"ふーん、おもしろいモン", sprite.Sit},
	{"もういっかい\nいってほしいモン", sprite.Sit},
}

// Lookup returns the phrase enrolled under key.
func Lookup(key string) (Phrase, bool) {
	for _, p := range Phrases {
		if p.Key == key {
			return p, true
		}
	}
	return Phrase{}, false
}

// Conversation picks replies. Fillers rotate so the same one is not
// repeated twice in a row.
type Conversation struct {
	nextFiller int
}

// Respond returns the reply for a recognized key, or a filler when the
// utterance was not accepted or the key is unknown.
func (c *Conversation) Respond(key string, accepted bool) Reply {
	if accepted {
		if p, ok := Lookup(key); ok {
			return p.Reply
		}
	}
	r := fillers[c.nextFiller]
	c.nextFiller = (c.nextFiller + 1) % len(fillers)
	return r
}

// EnrollPrompt asks the user to say p, for take (1-based) of EnrollTakes.
func EnrollPrompt(p Phrase, take int) string {
	return fmt.Sprintf("「%s」って\nいってモン (%d/%d)", p.Words, take, EnrollTakes)
}

// Texts returns every string the firmware can show.
func Texts() []string {
	texts := []string{PromptText, ListeningText, ThinkingText, NoTemplatesText, EnrollDoneText, RetryText}
	for _, p := range Phrases {
		texts = append(texts, p.Reply.Text)
		for take := 1; take <= EnrollTakes; take++ {
			texts = append(texts, EnrollPrompt(p, take))
		}
	}
	for _, f := range fillers {
		texts = append(texts, f.Text)
	}
	return texts
}
