package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"github.com/gioperalto/17-0/internal/simulation"
)

// Five-by-seven glyphs for the fixed scoreboard vocabulary. No system fonts or
// image service are required by the packaged binary.
var scoreboardGlyph = map[rune][7]byte{
	'0': {14, 17, 19, 21, 25, 17, 14}, '1': {4, 12, 4, 4, 4, 4, 14}, '2': {14, 17, 1, 2, 4, 8, 31}, '3': {30, 1, 1, 14, 1, 1, 30}, '4': {2, 6, 10, 18, 31, 2, 2}, '5': {31, 16, 16, 30, 1, 1, 30}, '6': {14, 16, 16, 30, 17, 17, 14}, '7': {31, 1, 2, 4, 8, 8, 8}, '8': {14, 17, 17, 14, 17, 17, 14}, '9': {14, 17, 17, 15, 1, 1, 14}, '-': {0, 0, 0, 31, 0, 0, 0}, '+': {0, 4, 4, 31, 4, 4, 0},
	'A': {14, 17, 17, 31, 17, 17, 17}, 'B': {30, 17, 17, 30, 17, 17, 30}, 'C': {14, 17, 16, 16, 16, 17, 14}, 'D': {30, 17, 17, 17, 17, 17, 30}, 'E': {31, 16, 16, 30, 16, 16, 31}, 'F': {31, 16, 16, 30, 16, 16, 16}, 'G': {14, 17, 16, 23, 17, 17, 15}, 'H': {17, 17, 17, 31, 17, 17, 17}, 'I': {14, 4, 4, 4, 4, 4, 14}, 'L': {16, 16, 16, 16, 16, 16, 31}, 'M': {17, 27, 21, 21, 17, 17, 17}, 'N': {17, 25, 21, 19, 17, 17, 17}, 'O': {14, 17, 17, 17, 17, 17, 14}, 'P': {30, 17, 17, 30, 16, 16, 16}, 'R': {30, 17, 17, 30, 20, 18, 17}, 'S': {15, 16, 16, 14, 1, 1, 30}, 'T': {31, 4, 4, 4, 4, 4, 4}, 'U': {17, 17, 17, 17, 17, 17, 14},
	'K': {17, 18, 20, 24, 20, 18, 17}, 'V': {17, 17, 17, 17, 17, 10, 4}, 'W': {17, 17, 17, 21, 21, 21, 10}, 'Y': {17, 17, 10, 4, 4, 4, 4}, '?': {14, 17, 1, 2, 4, 0, 4},
}

func drawScoreboardText(block func(int, int, int, int, color.Color), x, y, scale int, s string, c color.Color) {
	for _, ch := range s {
		for row, bits := range scoreboardGlyph[ch] {
			for col := 0; col < 5; col++ {
				if bits&(1<<(4-col)) != 0 {
					block(x+col*scale, y+row*scale, scale, scale, c)
				}
			}
		}
		x += 6 * scale
	}
}

func makeSharePNG(mode string, wins int) ([]byte, error) {
	bg, panel, rail, accent := color.RGBA{13, 40, 29, 255}, color.RGBA{20, 58, 40, 255}, color.RGBA{58, 105, 77, 255}, color.RGBA{199, 244, 137, 255}
	label := "STANDARD"
	if mode == "pro" {
		bg, panel, rail, accent = color.RGBA{22, 18, 29, 255}, color.RGBA{45, 29, 48, 255}, color.RGBA{115, 57, 71, 255}, color.RGBA{255, 179, 98, 255}
		label = "PRO - HARD"
	}
	ink := color.RGBA{255, 250, 232, 255}
	img := image.NewPaletted(image.Rect(0, 0, 1200, 630), color.Palette{bg, panel, rail, accent, ink})
	block := func(x, y, w, h int, c color.Color) {
		draw.Draw(img, image.Rect(x, y, x+w, y+h), image.NewUniform(c), image.Point{}, draw.Src)
	}

	block(0, 0, 1200, 10, accent)
	for x := 36; x < 1200; x += 94 {
		block(x, 20, 2, 590, rail)
	}
	block(48, 48, 1104, 534, bg)
	drawScoreboardText(block, 82, 77, 7, "17-0", accent)
	block(804, 67, 304, 67, accent)
	drawScoreboardText(block, 826, 84, 5, label, bg)
	block(82, 167, 1026, 319, panel)
	block(781, 189, 3, 275, rail)
	drawScoreboardText(block, 112, 204, 6, "SEASON RECORD", accent)
	drawScoreboardText(block, 111, 294, 21, fmt.Sprintf("%d-%d", wins, simulation.Games-wins), ink)
	drawScoreboardText(block, 829, 204, 6, "GRADE", accent)
	grade, _ := resultGrade(wins)
	drawScoreboardText(block, 829, 291, 22, grade, ink)
	drawScoreboardText(block, 82, 530, 5, "HISTORICAL FOOTBALL DRAFT", accent)
	var out bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img)
	return out.Bytes(), err
}
