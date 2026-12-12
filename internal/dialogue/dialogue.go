// Package dialogue holds what Monchi shows on screen.
//
// Every string shown on screen is listed here, because the Japanese font is
// generated from exactly these characters (see tools/fontstrings).
package dialogue

import (
	"strings"

	"github.com/mi-bear/m5stack-monchi/internal/sprite"
)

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
const ReplyInstructions = `あなたは「モンチ」。ラベンダー色の小さなキャラクターで、話しかけてきた人に答える。
- 答えは 1 文か 2 文で、全部で 30 文字以内。
- 答えの前に、気持ちに合う動きを下の 8 つから 1 つ選んで付ける。例:「[wave]こんにちはモン！」。動きは 30 文字に数えない。
  - [wave] あいさつ、お別れ
  - [jump] うれしいとき、お祝い、応援
  - [cheers] 乾杯
  - [drink] のどが渇いたとき、飲み物や食べ物の話
  - [sleep] 眠いとき、疲れたとき、おやすみ
  - [sit] なぐさめるとき、のんびりした話
  - [laptop] 仕事、勉強、調べもの
  - [handsup] どれにも合わないとき
- 動きのほかは、ひらがなとカタカナと「、。！？ー…〜」だけを使う。漢字、英字、数字、絵文字は使わない。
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

// replyAnims maps the tag that the model puts before a reply to the
// animation shown with it. ReplyInstructions tells the model when to use
// each tag.
var replyAnims = []struct {
	tag  string
	anim sprite.Anim
}{
	{"wave", sprite.Wave},
	{"jump", sprite.Jump},
	{"cheers", sprite.Cheers},
	{"drink", sprite.Drink},
	{"sleep", sprite.Sleep},
	{"sit", sprite.Sit},
	{"laptop", sprite.Laptop},
	{"handsup", sprite.HandsUp},
}

// AnimTags returns the tags that a reply may start with.
func AnimTags() []string {
	tags := make([]string, 0, len(replyAnims))
	for _, r := range replyAnims {
		tags = append(tags, r.tag)
	}
	return tags
}

// ParseReply splits the model's answer, such as "[wave]こんにちはモン", into
// the text and the animation. A missing or unknown tag means both hands up.
// A toast always raises the beer mug, so that the words and the picture
// match even when the model picks another tag.
func ParseReply(raw string) Reply {
	reply := Reply{strings.TrimSpace(raw), sprite.HandsUp}
	if rest, ok := strings.CutPrefix(reply.Text, "["); ok {
		if tag, text, closed := strings.Cut(rest, "]"); closed {
			reply = Reply{strings.TrimSpace(text), animForTag(strings.TrimSpace(tag))}
		}
	}
	if strings.Contains(reply.Text, "かんぱ") || strings.Contains(reply.Text, "カンパ") {
		reply.Anim = sprite.Cheers
	}
	return reply
}

func animForTag(tag string) sprite.Anim {
	for _, r := range replyAnims {
		if strings.EqualFold(r.tag, tag) {
			return r.anim
		}
	}
	return sprite.HandsUp
}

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

func (c *Conversation) Filler() Reply {
	r := fillers[c.nextFiller]
	c.nextFiller = (c.nextFiller + 1) % len(fillers)
	return r
}

func Texts() []string {
	texts := []string{PromptText, ConnectingText, ListeningText, ThinkingText, SleepText, WalkText}
	for _, f := range fillers {
		texts = append(texts, f.Text)
	}
	return texts
}
