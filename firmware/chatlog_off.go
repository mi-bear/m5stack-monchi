//go:build tinygo && !monchi_chatlog

package main

// logContent prints nothing: the normal log holds no words that were said
// (see chatlog_on.go).
func logContent(label, text string) {}
