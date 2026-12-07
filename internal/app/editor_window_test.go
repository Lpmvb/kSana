package app

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"kSana/internal/capture"
	"kSana/internal/editor"
)

func pt(x, y float32) ui.Point { return ui.Point{X: x, Y: y} }

func testShotEditor() *shotEditor {
	img := image.NewRGBA(image.Rect(0, 0, 1200, 600))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{248, 249, 251, 255}), image.Point{}, draw.Src)
	capture.DrawText(img, 60, 55, 36, "kSana · 原生截图编辑器")
	capture.DrawText(img, 60, 125, 24, "矩形、箭头、文字、尺寸标注与高亮")
	d := &editor.Document{Image: img, Width: 600, Height: 300}
	d.SelectAll()
	return newShotEditor(d)
}

func editorScreenPoint(e *shotEditor, p editor.Point) (float32, float32) {
	dest, z := e.camera(e.viewW, e.viewH)
	extra := float64(0)
	if e.optionsVisible() {
		extra = editorOptionsHeight
	}
	return float32(dest.X + (p.X-e.doc.Selection.X)*z), float32(editorToolbarHeight + extra + dest.Y + (p.Y-e.doc.Selection.Y)*z)
}
func dragInEditor(tt *ui.Tester, e *shotEditor, a, b editor.Point) {
	x, y := editorScreenPoint(e, a)
	xx, yy := editorScreenPoint(e, b)
	drag(tt, x, y, xx, yy)
}

func TestShotEditorToolsZoomCropUndoRedo(t *testing.T) {
	e := testShotEditor()
	copied := 0
	saved := false
	e.onExport = func(save bool) { copied++; saved = save }
	tt := ui.NewTester(e.view, 1240, 800)
	if err := tt.Click("箭头"); err != nil {
		t.Fatal(err)
	}
	dragInEditor(tt, e, editor.Point{X: 100, Y: 200}, editor.Point{X: 380, Y: 100})
	if len(e.doc.Marks) != 1 || e.doc.Marks[0].Tool != editor.Arrow {
		t.Fatalf("arrow failed %+v", e.doc.Marks)
	}
	// The center of a diagonal arrow must be painted; Painter.Line only
	// draws horizontal/vertical lines and would turn this into a rectangle.
	ax, ay := editorScreenPoint(e, editor.Point{X: 240, Y: 150})
	pixel := tt.Image().RGBAAt(int(ax), int(ay))
	if pixel.R < 180 || pixel.G > 150 {
		t.Fatalf("diagonal arrow missing at %v,%v: %v", ax, ay, pixel)
	}
	if err := tt.Click("放大"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("矩形"); err != nil {
		t.Fatal(err)
	}
	dragInEditor(tt, e, editor.Point{X: 40, Y: 40}, editor.Point{X: 200, Y: 130})
	mark := e.doc.Marks[1]
	if math.Abs(mark.A.X-40) > 0.1 || math.Abs(mark.B.X-200) > 0.1 {
		t.Fatalf("zoom mapping failed %+v", mark)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if len(e.doc.Marks) != 1 {
		t.Fatal("undo failed")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if len(e.doc.Marks) != 2 {
		t.Fatal("redo failed")
	}
	if err := tt.Click("高亮"); err != nil {
		t.Fatal(err)
	}
	e.ink = color.RGBA{255, 194, 40, 255}
	dragInEditor(tt, e, editor.Point{X: 70, Y: 210}, editor.Point{X: 250, Y: 240})
	if len(e.doc.Marks) != 3 || e.doc.Marks[2].Tool != editor.Highlight {
		t.Fatal("highlight failed")
	}
	if err := tt.Click("尺寸标注"); err != nil {
		t.Fatal(err)
	}
	dragInEditor(tt, e, editor.Point{X: 300, Y: 250}, editor.Point{X: 500, Y: 250})
	if len(e.doc.Marks) != 4 || e.doc.Marks[3].Tool != editor.Measure {
		t.Fatal("measure failed")
	}
	if dir := os.Getenv("KSANA_ARTIFACTS"); dir != "" {
		saveTestImage(t, dir, "shottr-editor.png", tt.Image())
	}
	if err := tt.Click("裁切"); err != nil {
		t.Fatal(err)
	}
	dragInEditor(tt, e, editor.Point{X: 50, Y: 30}, editor.Point{X: 550, Y: 270})
	if math.Abs(e.doc.Selection.W-500) > 0.1 || math.Abs(e.doc.Selection.H-240) > 0.1 {
		t.Fatalf("crop failed %+v", e.doc.Selection)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.doc.Selection.W != 600 {
		t.Fatal("crop undo failed")
	}
	tt.Key(ui.Cmd, ui.KeyS)
	if copied != 1 || !saved {
		t.Fatal("save failed")
	}
	tt.Key(ui.Cmd, ui.KeyC)
	if copied != 2 || saved {
		t.Fatal("copy failed")
	}
	tt.Key(0, ui.KeyEnter)
	if copied != 3 || saved {
		t.Fatal("enter copy failed")
	}
	if tt.FrameRequested() {
		t.Fatal("idle editor keeps rendering")
	}
	tt.SetDark(true)
	if dir := os.Getenv("KSANA_ARTIFACTS"); dir != "" {
		saveTestImage(t, dir, "shottr-editor-dark.png", tt.Image())
	}
}

func TestShotEditorPenPickerMoveAndText(t *testing.T) {
	e := testShotEditor()
	tt := ui.NewTester(e.view, 1240, 800)
	if err := tt.Click("画笔"); err != nil {
		t.Fatal(err)
	}
	x, y := editorScreenPoint(e, editor.Point{X: 100, Y: 150})
	tt.Press(pt(x, y), 0)
	for _, p := range []editor.Point{{X: 130, Y: 170}, {X: 160, Y: 150}, {X: 130, Y: 130}, {X: 100, Y: 150}} {
		x, y = editorScreenPoint(e, p)
		tt.MoveTo(pt(x, y))
	}
	tt.Release(pt(x, y))
	if len(e.doc.Marks) != 1 || len(e.doc.Marks[0].Points) < 4 {
		t.Fatal("closed pen path dropped")
	}
	if err := tt.Click("选择"); err != nil {
		t.Fatal(err)
	}
	dragInEditor(tt, e, editor.Point{X: 130, Y: 150}, editor.Point{X: 150, Y: 160})
	if math.Abs(e.doc.Marks[0].A.X-120) > 0.1 {
		t.Fatalf("move failed %+v", e.doc.Marks[0])
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.doc.Marks[0].A.X != 100 {
		t.Fatal("move undo failed")
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("取色"); err != nil {
		t.Fatal(err)
	}
	x, y = editorScreenPoint(e, editor.Point{X: 500, Y: 200})
	tt.ClickAt(pt(x, y))
	if e.ink != (color.RGBA{248, 249, 251, 255}) {
		t.Fatalf("picker failed %v", e.ink)
	}
	if err := tt.Click("文字"); err != nil {
		t.Fatal(err)
	}
	e.text = "中文标注"
	tt.Frame()
	x, y = editorScreenPoint(e, editor.Point{X: 250, Y: 200})
	tt.ClickAt(pt(x, y))
	if len(e.doc.Marks) != 2 || e.doc.Marks[1].Text != "中文标注" {
		t.Fatal("text failed")
	}
}

func TestSelectionOpensEditorOnRelease(t *testing.T) {
	o := testOverlay()
	opened := 0
	o.onEdit = func() { opened++ }
	tt := ui.NewTester(o.view, 800, 600)
	drag(tt, 100, 100, 500, 350)
	if opened != 1 {
		t.Fatalf("editor opened %d times", opened)
	}
}

func saveTestImage(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
}
