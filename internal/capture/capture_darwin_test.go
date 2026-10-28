package capture

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestCanceledCaptureDoesNotCallSystem(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Display(ctx, 0); err != context.Canceled {
		t.Fatalf("got %v", err)
	}
}

func TestUnicodeTextPositionAndColor(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 240))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	DrawText(img, 20, 15, 24, "截图 kSana")
	changed := 0
	for y := 0; y < 240; y++ {
		for x := 0; x < 400; x++ {
			pixel := img.RGBAAt(x, y)
			if pixel != (color.RGBA{255, 255, 255, 255}) {
				changed++
				if y < 10 || y > 55 || x < 15 || x > 220 {
					t.Fatalf("text flipped or offset: changed pixel at %d,%d", x, y)
				}
				if pixel.R < pixel.G || pixel.R < pixel.B {
					t.Fatalf("wrong color channel order: %v", pixel)
				}
			}
		}
	}
	if changed < 100 {
		t.Fatalf("text missing: only %d changed pixels", changed)
	}
}
