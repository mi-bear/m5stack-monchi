//go:build tinygo && monchi_chatlog

package main

// The monchi_chatlog build tag prints what Monchi heard and answered, for
// checking the transcription and the replies. The serial log then holds
// what was said: check it before sharing it.
func logContent(label, text string) { println("chat:", label+":", text) }
