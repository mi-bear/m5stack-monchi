// Package font holds the Japanese font for the speech bubble. It contains
// the characters of the fixed texts in package dialogue and every kana for
// the replies; regenerate it after changing any text:
//
//	go generate ./assets/font
package font

//go:generate sh -c "go run ../../tools/fontstrings > fontstrings.txt"
//go:generate go run tinygo.org/x/tinyfont/cmd/tinyfontgen-ttf@v0.7.0 --size 18 --package font --fontname Rounded18 --string-file fontstrings.txt --output rounded18.go ../source/fonts/MPLUSRounded1c-Medium.ttf
