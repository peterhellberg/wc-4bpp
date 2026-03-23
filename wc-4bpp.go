package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	width  = 128
	height = 128
)

// ---- PICO-8 Palette ----
var palette = []color.RGBA{
	{0, 0, 0, 255},
	{29, 43, 83, 255},
	{126, 37, 83, 255},
	{0, 135, 81, 255},
	{171, 82, 54, 255},
	{95, 87, 79, 255},
	{194, 195, 199, 255},
	{255, 241, 232, 255},
	{255, 0, 77, 255},
	{255, 163, 0, 255},
	{255, 236, 39, 255},
	{0, 228, 54, 255},
	{41, 173, 255, 255},
	{131, 118, 156, 255},
	{255, 119, 168, 255},
	{255, 204, 170, 255},
}

type config struct {
	source string
	target string
}

func main() {
	if err := run(os.Args, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(1)
	}
}

func parse(args []string, stderr io.Writer) (config, error) {
	var cfg config

	flags := flag.NewFlagSet(args[0], flag.ExitOnError)
	flags.SetOutput(stderr)

	flags.StringVar(&cfg.source, "source", "", "Source file to convert from [4bpp|png]")
	flags.StringVar(&cfg.target, "target", "", "Target file to convert to [4bpp|png]")

	flags.Usage = func() {
		format := "Usage: %s <OPTIONS>\n\nOptions:\n"

		fmt.Fprintf(flags.Output(), format, os.Args[0])

		flags.PrintDefaults()
	}

	if err := flags.Parse(args[1:]); err != nil {
		return cfg, err
	}

	var (
		sourcePNG  = hasExt(cfg.source, ".png")
		targetPNG  = hasExt(cfg.target, ".png")
		source4bpp = hasExt(cfg.source, ".4bpp")
		target4bpp = hasExt(cfg.target, ".4bpp")
	)

	if !sourcePNG && !source4bpp {
		return cfg, fmt.Errorf("-source must be either .png or .4bpp")
	}

	if !targetPNG && !target4bpp {
		return cfg, fmt.Errorf("-target must be either .png or .4bpp")
	}

	if sourcePNG && targetPNG {
		return cfg, fmt.Errorf("-source and target must not both be .png")
	}

	if source4bpp && target4bpp {
		return cfg, fmt.Errorf("-source and target must not both be .4bpp")
	}

	return cfg, nil
}

func run(args []string, stderr io.Writer) error {
	cfg, err := parse(args, stderr)
	if err != nil {
		return err
	}

	if hasExt(cfg.target, ".png") {
		return toPNG(cfg)
	}

	return to4BPP(cfg)
}

func hasExt(path, ext string) bool {
	return strings.ToLower(filepath.Ext(path)) == ext
}

func toPNG(cfg config) error {
	src, err := os.Open(cfg.source)
	if err != nil {
		return err
	}
	defer src.Close()

	img := image.NewRGBA(image.Rect(0, 0, width, height))

	// ---- Decode Tiles (16x16) ----
	for ty := range 16 {
		for tx := range 16 {

			for row := range 8 {
				for col := 0; col < 8; col += 2 {

					var b [1]byte
					if _, readErr := io.ReadFull(src, b[:]); readErr != nil {
						return fmt.Errorf("unexpected EOF")
					}

					// Packed 4bpp:
					// low nibble = first pixel
					// high nibble = second pixel
					p1 := b[0] & 0x0F
					p2 := b[0] >> 4

					x := tx*8 + col
					y := ty*8 + row

					img.Set(x, y, palette[p1])
					img.Set(x+1, y, palette[p2])
				}
			}
		}
	}

	dst, err := os.Create(cfg.target)
	if err != nil {
		return err
	}
	defer dst.Close()

	return png.Encode(dst, img)
}

func to4BPP(cfg config) error {
	src, err := os.Open(cfg.source)
	if err != nil {
		return err
	}
	defer src.Close()

	img, err := png.Decode(src)
	if err != nil {
		return err
	}

	if rect := img.Bounds(); rect.Dx() != width || rect.Dy() != height {
		return fmt.Errorf("image must be exactly 128x128")
	}

	dst, err := os.Create(cfg.target)
	if err != nil {
		return err
	}
	defer dst.Close()

	// Reverse palette lookup (RGBA → index)
	colorIndex := make(map[color.RGBA]uint8)

	for i, c := range palette {
		colorIndex[c] = uint8(i)
	}

	const (
		tile   = 8
		tilesX = width / tile
		tilesY = height / tile
	)

	// ---- Encode Tiles in Correct Order ----
	for ty := range tilesY {
		for tx := range tilesX {
			for row := range tile {
				for col := 0; col < tile; col += 2 {
					var (
						x1 = tx*tile + col
						y  = ty*tile + row
						x2 = x1 + 1

						c1 = colorIndex[img.At(x1, y).(color.RGBA)]
						c2 = colorIndex[img.At(x2, y).(color.RGBA)]

						// Packed format:
						// low nibble = first pixel
						// high nibble = second pixel
						b = (c2 << 4) | c1
					)

					if _, err := dst.Write([]byte{b}); err != nil {
						return err
					}
				}
			}
		}
	}

	return nil
}
