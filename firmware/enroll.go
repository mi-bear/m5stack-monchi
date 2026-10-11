//go:build tinygo

package main

import (
	"encoding/hex"
	"os"

	"github.com/mi-bear/m5stack-monchi/internal/dialogue"
	"github.com/mi-bear/m5stack-monchi/internal/sprite"
	"github.com/mi-bear/m5stack-monchi/internal/voice"
)

// enroll records every phrase dialogue.EnrollTakes times and prints each
// template as one serial line for tools/enroll.
func (a *app) enroll() {
	if a.templates.Len() == 0 {
		a.show(dialogue.NoTemplatesText, sprite.Sit)
		a.animateFor(noticeDuration)
	}
	var record []byte
	for _, p := range dialogue.Phrases {
		for take := 1; take <= dialogue.EnrollTakes; {
			a.show(dialogue.EnrollPrompt(p, take), sprite.Idle)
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
