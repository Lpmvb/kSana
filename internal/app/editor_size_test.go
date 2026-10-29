package app

import (
	"bytes"
	"errors"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"
	"kSana/internal/capture"
	"kSana/internal/editor"
)

func TestPNGSizeMatchesExportAfterEditing(t *testing.T) {
	e := testShotEditor()
	for _, cropped := range []bool{false, true} {
		if cropped {
			e.doc.Selection = editor.Rect{X: 10, Y: 20, W: 200, H: 150}
			e.doc.Marks = []editor.Mark{{Tool: editor.Rectangle, A: editor.Point{X: 30, Y: 40}, B: editor.Point{X: 100, Y: 90}, Color: e.ink, Width: 3}}
		}
		snapshot := e.doc.Snapshot()
		n, err := encodedPNGSize(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		img, err := snapshot.Render(capture.DrawTextColor)
		if err != nil {
			t.Fatal(err)
		}
		var output bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if err := enc.Encode(&output, img); err != nil {
			t.Fatal(err)
		}
		if n != int64(output.Len()) {
			t.Fatalf("reported %d bytes; export is %d", n, output.Len())
		}
	}
}

func TestPNGSizeRefreshesAfterEditUndoAndRedo(t *testing.T) {
	e := testShotEditor()
	e.pngSize.complete(pngSizeResult{bytes: 2048})
	if got := e.pngSizeLabel(); got != "PNG 2.0 KB" {
		t.Fatal(got)
	}
	e.tool = editor.Rectangle
	e.input(editor.Point{X: 30, Y: 40}, true, true, 1)
	e.input(editor.Point{X: 100, Y: 90}, true, true, 1)
	e.input(editor.Point{X: 100, Y: 90}, false, true, 1)
	if e.pngSizeLabel() != "PNG …" {
		t.Fatal("edit retained old size")
	}
	e.undo()
	if e.pngSizeLabel() != "PNG …" {
		t.Fatal("undo retained old size")
	}
	e.pngSize.complete(pngSizeResult{revision: e.pngSize.revision, bytes: 2048})
	e.redo()
	if e.pngSizeLabel() != "PNG …" {
		t.Fatal("redo retained old size")
	}
}

func TestPNGSizeFitsMinimumEditorWidth(t *testing.T) {
	e := testShotEditor()
	e.pngSize.complete(pngSizeResult{bytes: 123 * 1024 * 1024})
	tt := ui.NewTester(e.view, 980, 700)
	for _, label := range []string{"PNG 文件大小", "复制颜色", "适应窗口"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > 980 {
			t.Fatalf("%s is outside footer: %+v", label, r)
		}
	}
}

func TestPNGSizeLabelBoundaries(t *testing.T) {
	for _, tc := range []struct {
		bytes int64
		want  string
	}{{0, "PNG 0 B"}, {1023, "PNG 1023 B"}, {1024, "PNG 1.0 KB"}, {1048575, "PNG 1024.0 KB"}, {1048576, "PNG 1.0 MB"}} {
		e := testShotEditor()
		e.pngSize.complete(pngSizeResult{bytes: tc.bytes})
		if got := e.pngSizeLabel(); got != tc.want {
			t.Fatalf("%d: got %q, want %q", tc.bytes, got, tc.want)
		}
	}
	e := testShotEditor()
	e.pngSize.complete(pngSizeResult{err: errors.New("encoding failed")})
	if e.pngSizeLabel() != "PNG —" {
		t.Fatal("failed encoding must not display a byte count")
	}
}

func TestPNGSizeRejectsEmptyDocument(t *testing.T) {
	n, err := encodedPNGSize(editor.Document{})
	if err == nil || n != 0 {
		t.Fatalf("invalid document encoded: bytes=%d error=%v", n, err)
	}
}
