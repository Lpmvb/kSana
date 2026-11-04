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
	if _, err := CaptureWindow(ctx, 7); err != context.Canceled {
		t.Fatalf("window: got %v", err)
	}
}

func TestWindowAtUsesFrontToBackOrderAndEdges(t *testing.T) {
	windows := []Window{
		{ID: 1, X: 100, Y: 100, Width: 400, Height: 300, App: "Front"},
		{ID: 2, X: 200, Y: 150, Width: 400, Height: 300, App: "Back"},
		{ID: 3, X: -80, Y: -40, Width: 120, Height: 90, App: "Corner"},
	}
	// The overlapping point belongs to the window listed first.
	if w, ok := WindowAt(windows, 250, 200); !ok || w.ID != 1 {
		t.Fatalf("overlap: %+v %v", w, ok)
	}
	// Only the back window covers this point.
	if w, ok := WindowAt(windows, 550, 400); !ok || w.ID != 2 {
		t.Fatalf("back window: %+v %v", w, ok)
	}
	// Windows may start at negative global coordinates on a second display.
	if w, ok := WindowAt(windows, -1, -1); !ok || w.ID != 3 {
		t.Fatalf("negative origin: %+v %v", w, ok)
	}
	// Left and top edges are inside the window; the first match stays front.
	if w, ok := WindowAt(windows, 100, 100); !ok || w.ID != 1 {
		t.Fatalf("top-left edge: %+v %v", w, ok)
	}
	// Right and bottom edges are exclusive, so adjacent windows never both match.
	if _, ok := WindowAt(windows, 500, 120); ok {
		t.Fatal("right edge matched")
	}
	if _, ok := WindowAt(windows, 100, 400); ok {
		t.Fatal("bottom edge matched")
	}
	if _, ok := WindowAt(windows, 900, 900); ok {
		t.Fatal("empty point matched")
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
