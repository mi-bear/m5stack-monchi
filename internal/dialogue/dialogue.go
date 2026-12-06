// Package dialogue holds what Monchi shows on screen.
//
// Every string shown on screen is listed here, because the Japanese font is
// generated from exactly these characters (see tools/fontstrings).
package dialogue

import (
	"strings"

	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

// Screen messages outside of replies.
const (
	PromptText     = "タッチして\nはなしかけてモン"
	ConnectingText = "つないでるモン…"
	ListeningText  = "きいてるモン…"
	ThinkingText   = "かんがえてるモン…"
	SleepText      = "すやすやモン…"
	WalkText       = "てくてくモン…"
)

// ReplyInstructions tells the model how Monchi answers. The font has no
// kanji, so the replies use kana; CanShow drops anything else.
const ReplyInstructions = `あなたは「モンチ」。ラベンダー色の小さなおさるのキャラクターで、話しかけてきた人に答える。
- 答えは 1 文か 2 文で、全部で 30 文字以内。
- ひらがなとカタカナと「、。！？ー…〜」だけを使う。漢字、英字、数字、絵文字は使わない。
- 文の終わりは「モン」にする。
- 乾杯しようと言われたら「かんぱーいモン！」と元気に答える。
- 聞き取った文が空のときや意味がわからないときは、もう一度言ってほしいと答える。`

// Runes outside ASCII that a reply may use, besides hiragana and katakana.
const replyPunctuation = "、。！？「」『』…ー〜～・♪"

// Unicode blocks: Hiragana U+3041-U+3096, Katakana U+30A1-U+30FA.
const (
	firstHiragana = 'ぁ'
	lastHiragana  = 'ゖ'
	firstKatakana = 'ァ'
	lastKatakana  = 'ヺ'
	firstASCII    = ' '
	lastASCII     = '~'
)

// CanShow reports whether the font has r. The font is generated from
// Texts and ShowableRunes, and tinyfontgen-ttf always adds ASCII. Every
// rune in Texts passes CanShow (test/dialogue_test.go).
func CanShow(r rune) bool {
	switch {
	case firstASCII <= r && r <= lastASCII,
		firstHiragana <= r && r <= lastHiragana,
		firstKatakana <= r && r <= lastKatakana:
		return true
	}
	return strings.ContainsRune(replyPunctuation, r)
}

// ShowableRunes returns the kana and punctuation that a reply may use, for
// the font generator.
func ShowableRunes() string {
	var b strings.Builder
	for r := firstHiragana; r <= lastHiragana; r++ {
		b.WriteRune(r)
	}
	for r := firstKatakana; r <= lastKatakana; r++ {
		b.WriteRune(r)
	}
	b.WriteString(replyPunctuation)
	return b.String()
}

// ReplyFor returns the reply that shows text. Monchi raises a beer mug when
// the reply is a toast.
func ReplyFor(text string) Reply {
	if strings.Contains(text, "かんぱ") || strings.Contains(text, "カンパ") {
		return Reply{text, sprite.Cheers}
	}
	return Reply{text, sprite.HandsUp}
}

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
	texts := []string{PromptText, ConnectingText, ListeningText, ThinkingText, SleepText, WalkText}
	for _, f := range fillers {
		texts = append(texts, f.Text)
	}
	return texts
}
