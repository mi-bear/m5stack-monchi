// Command spritegen converts the lavender Monchi atlas into assets/sprites.bin.
package main

import (
	"flag"
	"fmt"
	"image/png"
	"log"
	"os"

	"github.com/mi-bear/m5stack-monchi/internal/spriteconv"
)

func main() {
	in := flag.String("in", "assets/source/spritesheet.png", "Codex v2 pet atlas (PNG)")
	out := flag.String("out", "assets/sprites.bin", "output file")
	flag.Parse()
	if err := run(*in, *out); err != nil {
		log.Fatal(err)
	}
}

func run(inPath, outPath string) error {
	f, err := os.Open(inPath)
	if err != nil {
		return fmt.Errorf("open atlas: %w", err)
	}
	defer f.Close()
	sheet, err := png.Decode(f)
	if err != nil {
		return fmt.Errorf("decode atlas %s: %w", inPath, err)
	}
	frames, err := spriteconv.Convert(sheet)
	if err != nil {
		return err
	}
	data, err := spriteconv.Encode(frames)
	if err != nil {
		return err
	}
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return fmt.Errorf("write sprites: %w", err)
	}
	fmt.Printf("wrote %s (%d bytes)\n", outPath, len(data))
	return nil
}
