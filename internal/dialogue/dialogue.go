// Package dialogue holds what Monchi can hear and how it answers.
//
// Every string shown on screen is listed here, because the Japanese font is
// generated from exactly these characters (see tools/fontstrings). The
// phrases themselves are in phrases.json (see generate.go).
package dialogue

import (
	"iter"

	"github.com/mi-bear/m5stack-monchi/internal/screentext"
	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

// Screen messages outside of replies.
const (
	PromptText      = "タッチして\nはなしかけてモン"
	ListeningText   = "きいてるモン…"
	ThinkingText    = "かんがえてるモン…"
	NoTemplatesText = "ことばがまだ\nとうろくされてないモン"
	EnrollDoneText  = "とうろくおわりモン!\nUSBでMacにおくってモン"
	RetryText       = "きこえなかったモン\nもういっかい!"
	SleepText       = "すやすやモン…"
	WalkText        = "てくてくモン…"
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

// Missing returns the phrases that have no key in enrolled, in the order of
// Phrases.
func Missing(enrolled iter.Seq[string]) []Phrase {
	have := map[string]bool{}
	for key := range enrolled {
		have[key] = true
	}
	var missing []Phrase
	for _, p := range Phrases {
		if !have[p.Key] {
			missing = append(missing, p)
		}
	}
	return missing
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

// Texts returns every string the firmware can show.
func Texts() []string {
	texts := []string{PromptText, ListeningText, ThinkingText, NoTemplatesText, EnrollDoneText, RetryText, SleepText, WalkText}
	for _, p := range Phrases {
		texts = append(texts, p.Reply.Text)
		for take := 1; take <= screentext.EnrollTakes; take++ {
			texts = append(texts, screentext.EnrollPrompt(p.Words, take))
		}
	}
	for _, f := range fillers {
		texts = append(texts, f.Text)
	}
	return texts
}
