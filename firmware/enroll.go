//go:build tinygo

package main

import (
	"encoding/hex"
	"os"

	"github.com/mi-bear/m5stack-monchi/internal/dialogue"
	"github.com/mi-bear/m5stack-monchi/internal/screentext"
	"github.com/mi-bear/m5stack-monchi/internal/sprite"
	"github.com/mi-bear/m5stack-monchi/internal/voice"
)

// enroll records each of phrases screentext.EnrollTakes times and prints
// each template as one serial line for tools/enroll.
func (a *app) enroll(phrases []dialogue.Phrase) {
	a.show(dialogue.NoTemplatesText, sprite.Sit)
	a.animateFor(noticeDuration)
	var record []byte
	for _, p := range phrases {
		for take := 1; take <= screentext.EnrollTakes; {
			a.show(screentext.EnrollPrompt(p.Words, take), sprite.Idle)
			a.waitForTap()
			features := a.listen()
			if features == nil {
				a.show(dialogue.RetryText, sprite.Sit)
				a.animateFor(noticeDuration)
				continue
			}
			var err error
			record, err = voice.AppendRecord(record[:0], voice.Template{Key: p.Key, Features: features})
			if err != nil {
				println("enroll:", err.Error())
				continue
			}
			emitRecord(record)
			take++
		}
	}
	a.show(dialogue.EnrollDoneText, sprite.Jump)
	for {
		a.animateFor(replyDuration)
	}
}

func emitRecord(record []byte) {
	os.Stdout.WriteString(voice.EnrollLinePrefix)
	hex.NewEncoder(os.Stdout).Write(record)
	os.Stdout.WriteString("\r\n")
}
