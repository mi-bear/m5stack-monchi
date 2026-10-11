// Command enroll adds the templates in the serial log of the enrollment
// firmware to assets/templates.bin. Phrases in the log replace their old
// templates, and templates of phrases no longer in phrases.json are
// dropped.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"

	"github.com/mi-bear/m5stack-monchi/internal/dialogue"
	"github.com/mi-bear/m5stack-monchi/internal/voice"
)

func main() {
	in := flag.String("in", "-", "serial log file, or - for stdin")
	out := flag.String("out", "assets/templates.bin", "templates file to add to")
	flag.Parse()
	if err := run(*in, *out); err != nil {
		log.Fatal(err)
	}
}

func run(inPath, outPath string) error {
	added, err := readLog(inPath)
	if err != nil {
		return err
	}
	base, err := readTemplates(outPath)
	if err != nil {
		return err
	}
	known := func(key string) bool {
		_, ok := dialogue.Lookup(key)
		return ok
	}
	for _, t := range added {
		if !known(t.Key) {
			fmt.Printf("ignoring %q in the log: not in phrases.json\n", t.Key)
		}
	}
	templates := voice.Merge(base, added, known)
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

func readLog(path string) ([]voice.Template, error) {
	var r io.Reader = os.Stdin
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open serial log: %w", err)
		}
		defer f.Close()
		r = f
	}
	templates, err := voice.ParseEnrollLog(r)
	if err != nil {
		return nil, err
	}
	if len(templates) == 0 {
		return nil, fmt.Errorf("no %q lines found in %s", voice.EnrollLinePrefix, path)
	}
	return templates, nil
}

// readTemplates returns the templates already in path, or none when the
// file does not exist yet.
func readTemplates(path string) ([]voice.Template, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read templates: %w", err)
	}
	set, err := voice.ParseTemplateSet(data)
	if err != nil {
		return nil, fmt.Errorf("read templates %s: %w", path, err)
	}
	return set.Templates(), nil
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
