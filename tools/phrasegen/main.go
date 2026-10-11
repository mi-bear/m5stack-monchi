// Command phrasegen turns phrases.json into internal/dialogue/phrases_gen.go.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/mi-bear/m5stack-monchi/internal/phrasefile"
)

func main() {
	in := flag.String("in", "phrases.json", "phrase list")
	out := flag.String("out", "internal/dialogue/phrases_gen.go", "generated Go file")
	flag.Parse()
	if err := run(*in, *out); err != nil {
		log.Fatal(err)
	}
}

func run(inPath, outPath string) error {
	data, err := os.ReadFile(inPath)
	if err != nil {
		return fmt.Errorf("read phrase list: %w", err)
	}
	entries, err := phrasefile.Parse(data)
	if err != nil {
		return err
	}
	src, err := phrasefile.Generate(entries)
	if err != nil {
		return err
	}
	if err := os.WriteFile(outPath, src, 0o644); err != nil {
		return fmt.Errorf("write generated code: %w", err)
	}
	fmt.Printf("wrote %s: %d phrases\n", outPath, len(entries))
	return nil
}
