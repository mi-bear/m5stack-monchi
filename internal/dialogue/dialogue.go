// Package dialogue holds what Monchi shows on screen.
//
// Every string shown on screen is listed here, because the Japanese font is
// generated from exactly these characters (see tools/fontstrings).
package dialogue

import "github.com/mi-bear/m5stack-monchi/internal/sprite"

// Screen messages outside of replies.
const (
	PromptText    = "タッチして\nはなしかけてモン"
	ListeningText = "きいてるモン…"
	ThinkingText  = "かんがえてるモン…"
	SleepText     = "すやすやモン…"
	WalkText      = "てくてくモン…"
)

// Reply is what Monchi shows in answer.
type Reply struct {
	Text string
	Anim sprite.Anim
}

// fillers answer when Monchi has no reply of its own.
var fillers = []Reply{
	{"うんうん、そうなんだモン", sprite.Sit},
	{"ふーん、おもしろいモン", sprite.Sit},
	{"もういっかい\nいってほしいモン", sprite.Sit},
}

// Conversation picks replies. Fillers rotate so the same one is not
// repeated twice in a row.
type Conversation struct {
	nextFiller int
}

// Filler returns the next filler.
func (c *Conversation) Filler() Reply {
	r := fillers[c.nextFiller]
	c.nextFiller = (c.nextFiller + 1) % len(fillers)
	return r
}

// Texts returns every string the firmware can show.
func Texts() []string {
	texts := []string{PromptText, ListeningText, ThinkingText, SleepText, WalkText}
	for _, f := range fillers {
		texts = append(texts, f.Text)
	}
	return texts
}
