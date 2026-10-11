package dialogue

// Phrases comes from phrases.json. After editing it, regenerate the code
// and then the font, in this order:
//
//	go generate ./internal/dialogue ./assets/font

//go:generate go run ../../tools/phrasegen -in ../../phrases.json -out phrases_gen.go
