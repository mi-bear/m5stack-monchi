// Command fontstrings prints every character the firmware can show, one
// string per line, for tinyfontgen-ttf's -string-file option: the fixed
// texts and the kana and punctuation that a reply may use.
package main

import (
	"fmt"

	"github.com/mi-bear/m5stack-monchi/internal/dialogue"
)

func main() {
	for _, t := range dialogue.Texts() {
		fmt.Println(t)
	}
	fmt.Println(dialogue.ShowableRunes())
}
