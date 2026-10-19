// Command spritegen converts the lavender Monchi sprite sheets into
// assets/sprites.bin.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/mi-bear/m5stack-monchi/internal/sprite"
	"github.com/mi-bear/m5stack-monchi/internal/spriteconv"
)

func main() {
	dir := flag.String("dir", "assets/source", "directory of the sprite sheets (PNG)")
	out := flag.String("out", "assets/sprites.bin", "output file")
	flag.Parse()
	if err := run(*dir, *out); err != nil {
		log.Fatal(err)
	}
}

func run(dir, outPath string) error {
	var sheets [sprite.NumSheets]image.Image
	for s := range sprite.Sheet(sprite.NumSheets) {
		img, err := decodePNG(filepath.Join(dir, s.File()))
		if err != nil {
			return err
		}
		sheets[s] = img
	}
	frames, err := spriteconv.Convert(sheets)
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

func decodePNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open sheet: %w", err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode sheet %s: %w", path, err)
	}
	return img, nil
}
