package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"sync"
	"time"
)

var homePreview = sync.OnceValues(makeHomePreview)

func registerHomePreview(mux *http.ServeMux) {
	mux.HandleFunc("GET /assets/home-preview.png", func(w http.ResponseWriter, r *http.Request) {
		data, err := homePreview()
		if err != nil {
			http.Error(w, "Preview unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		http.ServeContent(w, r, "home-preview.png", time.Time{}, bytes.NewReader(data))
	})
}

func makeHomePreview() ([]byte, error) {
	const width, height = 1200, 630
	bg := color.RGBA{12, 38, 29, 255}
	field := color.RGBA{22, 60, 42, 255}
	line := color.RGBA{45, 84, 59, 255}
	gold := color.RGBA{255, 222, 126, 255}
	ink := color.RGBA{255, 250, 232, 255}
	img := image.NewPaletted(image.Rect(0, 0, width, height), color.Palette{bg, field, line, gold, ink})
	block := func(x, y, w, h int, c color.Color) {
		draw.Draw(img, image.Rect(x, y, x+w, y+h), image.NewUniform(c), image.Point{}, draw.Src)
	}
	for x := 30; x < width; x += 120 {
		block(x, 16, 2, height-32, line)
	}
	block(48, 44, 1104, 542, field)
	block(48, 44, 1104, 4, gold)
	text := func(x, y, size int, s string, c color.Color) { drawScoreboardText(block, x, y, size, s, c) }
	text(94, 89, 9, "17-0", gold)
	text(420, 112, 5, "THE FOOTBALL DRAFT", ink)
	block(94, 182, 1012, 2, line)
	text(94, 234, 11, "THINK YOU KNOW", ink)
	text(94, 331, 11, "BALL?", ink)
	block(480, 322, 614, 97, gold)
	text(518, 345, 8, "PROVE IT", bg)
	block(94, 460, 1012, 2, line)
	text(94, 504, 5, "SEVEN PICKS - CAN YOU GO 17-0?", gold)
	var out bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img)
	return out.Bytes(), err
}
