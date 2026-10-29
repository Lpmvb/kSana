package app

import (
	"bytes"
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
	e.pngMeasured, e.pngBytes = e.pngRevision, 2048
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
	revision := e.pngRevision
	e.undo()
	e.redo()
	if e.pngRevision != revision+2 {
		t.Fatal("undo/redo did not invalidate PNG size")
	}
}

func TestPNGSizeFitsMinimumEditorWidth(t *testing.T) {
	e := testShotEditor()
	e.pngMeasured, e.pngBytes = e.pngRevision, 123*1024*1024
	tt := ui.NewTester(e.view, 980, 700)
	for _, label := range []string{"PNG 文件大小", "复制颜色", "适应窗口"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > 980 {
			t.Fatalf("%s is outside footer: %+v", label, r)
		}
	}
}
