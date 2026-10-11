// Command enroll turns the serial log of the enrollment firmware into
// assets/templates.bin.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/mi-bear/m5stack-monchi/internal/dialogue"
	"github.com/mi-bear/m5stack-monchi/internal/voice"
)

func main() {
	in := flag.String("in", "-", "serial log file, or - for stdin")
	out := flag.String("out", "assets/templates.bin", "output file")
	flag.Parse()
	if err := run(*in, *out); err != nil {
		log.Fatal(err)
	}
}

func run(inPath, outPath string) error {
	var r io.Reader = os.Stdin
	if inPath != "-" {
		f, err := os.Open(inPath)
		if err != nil {
			return fmt.Errorf("open serial log: %w", err)
		}
		defer f.Close()
		r = f
	}
	templates, err := voice.ParseEnrollLog(r)
	if err != nil {
		return err
	}
	if len(templates) == 0 {
		return fmt.Errorf("no %q lines found in %s", voice.EnrollLinePrefix, inPath)
	}
	report(templates)
	threshold := voice.SuggestThreshold(templates)
	data, err := voice.EncodeSet(templates, threshold)
	if err != nil {
		return err
	}
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return fmt.Errorf("write templates: %w", err)
	}
	fmt.Printf("wrote %s: %d templates, threshold %.3f\n", outPath, len(templates), threshold)
	return nil
}

func report(templates []voice.Template) {
	counts := map[string]int{}
	for _, t := range templates {
		counts[t.Key]++
	}
	for _, p := range dialogue.Phrases {
		n := counts[p.Key]
		status := "ok"
		if n < 2 {
			status = "WARNING: fewer than 2 takes, threshold ignores this phrase"
		}
		fmt.Printf("%-12s %-8s %d takes  %s\n", p.Key, p.Words, n, status)
	}
}
