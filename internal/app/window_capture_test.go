package app

import (
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kSana/internal/capture"
	"kSana/internal/editor"
)

func testWindowOverlay(windows []capture.Window) *overlay {
	o := testOverlay()
	o.onEdit = func() {}
	o.screenBounds = ui.Rect{W: 800, H: 600}
	o.scale = 2
	o.windows = windows
	o.onWindowModeChanged = func(on bool) { o.applyWindowMode(on, windows, nil) }
	return o
}

func TestOverlayWindowModeHighlightsAndCapturesFrontmost(t *testing.T) {
	windows := []capture.Window{
		{ID: 7, X: 100, Y: 100, Width: 300, Height: 200, App: "Safari", Title: "Example"},
		{ID: 8, X: 50, Y: 50, Width: 400, Height: 300, App: "Backdrop"},
		{ID: 9, X: 450, Y: 50, Width: 300, Height: 250, App: "Terminal"},
	}
	o := testWindowOverlay(windows)
	var captured []capture.Window
	o.onWindowCapture = func(w capture.Window) { captured = append(captured, w) }
	tt := ui.NewTester(o.view, 800, 600)

	if err := tt.Click("截取窗口"); err != nil {
		t.Fatal(err)
	}
	if !o.windowMode {
		t.Fatal("window button did not enter window mode")
	}
	tt.MoveTo(pt(150, 150))
	if !o.hasHover || o.hovered.ID != 7 {
		t.Fatalf("hover %+v ok=%v, want the front window 7", o.hovered, o.hasHover)
	}
	if title, _ := o.hintText(); title != "点击截取「Safari」窗口" {
		t.Fatalf("hint title %q", title)
	}
	saveWindowArtifact(t, tt, "window-mode.png")
	tt.ClickAt(pt(150, 150))
	if len(captured) != 1 || captured[0].ID != 7 {
		t.Fatalf("captured %+v", captured)
	}

	// A gap without any window must neither highlight nor capture.
	tt.MoveTo(pt(700, 550))
	if o.hasHover {
		t.Fatalf("empty area hovered window %+v", o.hovered)
	}
	tt.ClickAt(pt(700, 550))
	if len(captured) != 1 {
		t.Fatal("clicking empty space captured a window")
	}

	tt.Key(0, ui.KeyW)
	if o.windowMode {
		t.Fatal("W did not leave window mode")
	}
	if _, ok := tt.Find("截取窗口"); !ok {
		t.Fatal("region hint did not return the window button")
	}
	saveWindowArtifact(t, tt, "region-window-hint.png")
}

// saveWindowArtifact writes the headless overlay frame only when the
// caller asks for visual review, as the editor preview test does.
func saveWindowArtifact(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("KSANA_ARTIFACTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOverlayWindowModeKeyboardCaptureAndBusyGuard(t *testing.T) {
	windows := []capture.Window{{ID: 7, X: 100, Y: 100, Width: 300, Height: 200, App: "Safari"}}
	o := testWindowOverlay(windows)
	var captured []capture.Window
	o.onWindowCapture = func(w capture.Window) { captured = append(captured, w) }
	tt := ui.NewTester(o.view, 800, 600)
	tt.Key(0, ui.KeyW)
	tt.MoveTo(pt(150, 150))
	tt.Key(0, ui.KeyEnter)
	if len(captured) != 1 || captured[0].ID != 7 {
		t.Fatalf("Enter captured %+v", captured)
	}
	tt.Key(ui.Cmd, ui.KeyC)
	if len(captured) != 2 || captured[1].ID != 7 {
		t.Fatalf("Command-C captured %+v", captured)
	}

	// While a capture is pending, keys and clicks must not start another,
	// and the preview drops its highlight instead of inviting a second click.
	tt.MoveTo(pt(150, 150))
	if !o.hasHover {
		t.Fatal("hover missing before the busy frame")
	}
	o.windowBusy = true
	o.syncHover()
	tt.Frame()
	if o.hasHover {
		t.Fatalf("busy overlay kept hover %+v", o.hovered)
	}
	tt.Key(0, ui.KeyEnter)
	tt.ClickAt(pt(150, 150))
	if len(captured) != 2 {
		t.Fatalf("busy overlay captured again: %+v", captured)
	}
	o.windowBusy = false

	// Region-only keys have no effect in window mode.
	tt.Key(0, ui.KeySpace)
	if o.magnify {
		t.Fatal("space toggled the magnifier in window mode")
	}
}

func TestOverlayWindowModeIgnoresRegionCommands(t *testing.T) {
	windows := []capture.Window{{ID: 7, X: 100, Y: 100, Width: 300, Height: 200, App: "Safari"}}
	o := testWindowOverlay(windows)
	exports := 0
	o.onExport = func(bool) { exports++ }
	tt := ui.NewTester(o.view, 800, 600)
	tt.Key(0, ui.KeyW)
	tt.MoveTo(pt(150, 150))
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyZ)
	if exports != 0 {
		t.Fatal("Command-S exported while choosing a window")
	}
	if o.doc.Selection != (editor.Rect{}) {
		t.Fatalf("Command-A selected the frozen screen: %+v", o.doc.Selection)
	}
}

func TestOverlayRegionWithoutWindowCaptureHidesWindowUI(t *testing.T) {
	o := testOverlay()
	o.onEdit = func() {}
	tt := ui.NewTester(o.view, 800, 600)
	if _, ok := tt.Find("截取窗口"); ok {
		t.Fatal("window button shown without window-capture support")
	}
	tt.Key(0, ui.KeyW)
	if o.windowMode {
		t.Fatal("W entered window mode without support")
	}
	if title, detail := o.hintText(); title != "拖动选择截图区域" || detail != "松开鼠标后开始标注" {
		t.Fatalf("region hint %q / %q", title, detail)
	}
}

func TestWindowHintButtonsDoNotCaptureWindowBehind(t *testing.T) {
	windows := []capture.Window{{ID: 1, X: 0, Y: 0, Width: 800, Height: 600, App: "Full"}}
	o := testWindowOverlay(windows)
	var captured []capture.Window
	o.onWindowCapture = func(w capture.Window) { captured = append(captured, w) }
	tt := ui.NewTester(o.view, 800, 600)
	if err := tt.Click("截取窗口"); err != nil {
		t.Fatal(err)
	}
	tt.MoveTo(pt(400, 550))
	if err := tt.Click("区域选择"); err != nil {
		t.Fatal(err)
	}
	if len(captured) != 0 {
		t.Fatalf("hint button captured the window behind it: %+v", captured)
	}
	if o.windowMode {
		t.Fatal("region button did not leave window mode")
	}
}

func TestOverlayWindowModeKeepsSelectionAndHandlesEmptyList(t *testing.T) {
	o := testWindowOverlay(nil)
	selection := editor.Rect{X: 10, Y: 20, W: 300, H: 200}
	o.doc.Selection = selection
	tt := ui.NewTester(o.view, 800, 600)
	tt.Key(0, ui.KeyW)
	if !o.windowMode || o.doc.Selection != (editor.Rect{}) {
		t.Fatalf("mode=%v selection=%+v", o.windowMode, o.doc.Selection)
	}
	if title, detail := o.hintText(); title != "无法截取窗口" || detail != "未发现可截取的应用窗口" {
		t.Fatalf("empty list hint: %q / %q", title, detail)
	}
	tt.Key(0, ui.KeyW)
	if o.windowMode || o.doc.Selection != selection {
		t.Fatalf("selection not restored: %+v", o.doc.Selection)
	}
}

func TestOverlayWindowHoverUsesScreenSpaceOfSecondDisplay(t *testing.T) {
	o := testWindowOverlay([]capture.Window{{ID: 3, X: 1920 + 40, Y: 30, Width: 500, Height: 300, App: "Terminal"}})
	o.screenBounds = ui.Rect{X: 1920, Y: 0, W: 800, H: 600}
	tt := ui.NewTester(o.view, 800, 600)
	tt.Key(0, ui.KeyW)
	tt.MoveTo(pt(50, 50))
	if !o.hasHover || o.hovered.ID != 3 {
		t.Fatalf("second display hover %+v ok=%v", o.hovered, o.hasHover)
	}
	tt.MoveTo(pt(10, 50))
	if o.hasHover {
		t.Fatal("hovered a window outside the cursor point")
	}

	// The live cursor can report a point on another display. That window
	// must not light up this overlay's hint or its preview.
	o.windows = append([]capture.Window{{ID: 4, X: 40, Y: 30, Width: 500, Height: 300, App: "Left"}}, o.windows...)
	o.cursor = func() (float64, float64) { return 100, 100 }
	o.syncHover()
	tt.Frame()
	if o.hasHover {
		t.Fatalf("hovered display A window %+v from display B overlay", o.hovered)
	}
}

func TestWindowDocumentKeepsPointSpace(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 600, 400))
	for _, tc := range []struct {
		name string
		win  capture.Window
		w, h float64
	}{
		{"retina", capture.Window{Width: 300, Height: 200}, 300, 200},
		{"no frame", capture.Window{}, 600, 400},
		// Both dimensions must be usable; one missing dimension is not a
		// frame and falls back to the pixels.
		{"width only", capture.Window{Width: 300}, 600, 400},
		{"height only", capture.Window{Height: 200}, 600, 400},
		// The smallest positive frame is still a frame.
		{"one point", capture.Window{Width: 1, Height: 1}, 1, 1},
	} {
		doc := windowDocument(tc.win, img)
		if doc.Width != tc.w || doc.Height != tc.h || doc.Selection != (editor.Rect{W: tc.w, H: tc.h}) {
			t.Fatalf("%s: doc %+v, want %vx%v", tc.name, doc, tc.w, tc.h)
		}
	}
}

func TestWindowModeReportsListingAndCaptureErrors(t *testing.T) {
	o := testOverlay()
	o.onEdit = func() {}
	o.screenBounds = ui.Rect{W: 800, H: 600}
	o.onWindowModeChanged = func(on bool) { o.applyWindowMode(on, nil, errors.New("屏幕录制权限被拒绝")) }
	tt := ui.NewTester(o.view, 800, 600)
	if err := tt.Click("截取窗口"); err != nil {
		t.Fatal(err)
	}
	if title, detail := o.hintText(); title != "无法截取窗口" || detail != "屏幕录制权限被拒绝" {
		t.Fatalf("listing error hint: %q / %q", title, detail)
	}
	o.windowBusy = true
	if title, _ := o.hintText(); title != "正在截取窗口…" {
		t.Fatalf("busy hint %q", title)
	}
}

func TestVerificationWindowSkipsDisplaySizedWindows(t *testing.T) {
	displays := []mygo.Display{{Bounds: mygo.Rectangle{Width: 1920, Height: 1080}}}
	for _, tc := range []struct {
		name    string
		windows []capture.Window
		want    uint32
	}{
		{"largest non-display area", []capture.Window{
			{ID: 1, Width: 1920, Height: 1080}, {ID: 2, Width: 1280, Height: 800}, {ID: 3, Width: 800, Height: 600},
		}, 2},
		// Multiplication ranks area, not aspect ratio.
		{"area ranks by multiplication", []capture.Window{
			{ID: 1, Width: 1000, Height: 100}, {ID: 2, Width: 400, Height: 400},
		}, 2},
		// A tie keeps the front window.
		{"equal areas keep the front window", []capture.Window{
			{ID: 1, Width: 400, Height: 400}, {ID: 2, Width: 200, Height: 800},
		}, 1},
		// With nothing but display-sized windows, fall back to the largest.
		{"only display-sized windows", []capture.Window{
			{ID: 1, Width: 1920, Height: 1080}, {ID: 2, Width: 1920, Height: 1080},
		}, 1},
		// Two points of difference is outside the display-sized tolerance.
		{"two points wider", []capture.Window{
			{ID: 1, Width: 1922, Height: 1080}, {ID: 2, Width: 800, Height: 600},
		}, 1},
		{"two points taller", []capture.Window{
			{ID: 1, Width: 1920, Height: 1082}, {ID: 2, Width: 800, Height: 600},
		}, 1},
		// Both dimensions must match a display.
		{"one matching dimension", []capture.Window{
			{ID: 1, Width: 1920, Height: 800}, {ID: 2, Width: 800, Height: 600},
		}, 1},
	} {
		if got := verificationWindow(tc.windows, displays); got.ID != tc.want {
			t.Fatalf("%s: chose %+v, want %d", tc.name, got, tc.want)
		}
	}
}

func TestOverlayWindowHintTextStates(t *testing.T) {
	o := testWindowOverlay(nil)
	o.windowMode = true
	o.windowBusy = true
	if title, detail := o.hintText(); title != "正在截取窗口…" || detail != "完成后会在编辑器中打开" {
		t.Fatalf("busy hint %q / %q", title, detail)
	}
	o.windowBusy = false
	o.windowError = "屏幕录制权限被拒绝"
	if title, detail := o.hintText(); title != "无法截取窗口" || detail != o.windowError {
		t.Fatalf("error hint %q / %q", title, detail)
	}
	o.windowError = ""
	o.hasHover = true
	o.hovered = capture.Window{App: "Safari", Title: "Example"}
	if title, detail := o.hintText(); title != "点击截取「Safari」窗口" || detail != "Example · 点击或按 Enter 截取 · W 返回区域选择" {
		t.Fatalf("hover hint %q / %q", title, detail)
	}
	o.hovered.Title = ""
	if _, detail := o.hintText(); detail != "点击或按 Enter 截取 · W 返回区域选择" {
		t.Fatalf("untitled hover detail %q", detail)
	}
	o.hasHover = false
	if title, detail := o.hintText(); title != "移动鼠标到要截取的应用窗口" || detail != "点亮的窗口会被完整截取 · W 返回区域选择 · Esc 取消" {
		t.Fatalf("empty hover hint %q / %q", title, detail)
	}
	o.windowMode = false
	o.dragging = true
	if title, detail := o.hintText(); title != "松开鼠标完成框选" || detail != "Esc 取消本次截图" {
		t.Fatalf("dragging hint %q / %q", title, detail)
	}
	o.dragging = false
	o.onWindowModeChanged = func(bool) {}
	if title, detail := o.hintText(); title != "拖动选择截图区域" || detail != "松开鼠标后开始标注 · 按 W 截取应用窗口" {
		t.Fatalf("region hint %q / %q", title, detail)
	}
	o.onWindowModeChanged = nil
	if _, detail := o.hintText(); detail != "松开鼠标后开始标注" {
		t.Fatalf("plain region detail %q", detail)
	}
}

func TestOverlayApplyWindowModeResetsTransientState(t *testing.T) {
	o := testWindowOverlay(nil)
	selection := editor.Rect{X: 10, Y: 20, W: 300, H: 200}
	o.doc.Selection = selection
	o.dragging = true
	o.draft = &editor.Mark{Tool: editor.Rectangle}
	o.windowBusy = true
	o.hasHover = true
	o.hovered = capture.Window{ID: 99}
	first := []capture.Window{{ID: 1, X: 100, Y: 100, Width: 300, Height: 200, App: "First"}}
	o.applyWindowMode(true, first, nil)
	if !o.windowMode || len(o.windows) != 1 || o.windows[0].ID != 1 {
		t.Fatalf("first enter: mode=%v windows=%+v", o.windowMode, o.windows)
	}
	if o.dragging || o.draft != nil || o.windowBusy || o.hasHover || o.hovered.ID != 0 {
		t.Fatalf("enter kept transient state: drag=%v draft=%+v busy=%v hover=%+v/%v",
			o.dragging, o.draft, o.windowBusy, o.hovered, o.hasHover)
	}
	// A refresh replaces the list and reports the error instead.
	o.windowBusy = true
	o.applyWindowMode(true, nil, errors.New("刷新失败"))
	if !o.windowMode || len(o.windows) != 0 || o.windowError != "刷新失败" || o.windowBusy {
		t.Fatalf("refresh: windows=%+v error=%q busy=%v", o.windows, o.windowError, o.windowBusy)
	}
	// Leaving restores the saved region and every transient flag.
	o.windowBusy = true
	o.hasHover = true
	o.hovered = capture.Window{ID: 99}
	o.applyWindowMode(false, nil, nil)
	if o.windowMode || o.doc.Selection != selection || o.windows != nil || o.windowError != "" {
		t.Fatalf("exit: mode=%v selection=%+v windows=%+v error=%q", o.windowMode, o.doc.Selection, o.windows, o.windowError)
	}
	if o.windowBusy || o.hasHover || o.hovered.ID != 0 {
		t.Fatalf("exit kept transient state: busy=%v hover=%+v/%v", o.windowBusy, o.hovered, o.hasHover)
	}
	// A second round trip keeps the original region, not the cleared one.
	o.applyWindowMode(true, first, nil)
	o.applyWindowMode(false, nil, nil)
	if o.doc.Selection != selection {
		t.Fatalf("second round trip lost the region: %+v", o.doc.Selection)
	}
}

func TestOverlayWindowHoverAtDisplayBounds(t *testing.T) {
	for _, tc := range []struct {
		name string
		win  capture.Window
		want bool
	}{
		{"starts at the right edge", capture.Window{ID: 1, X: 2720, Y: 100, Width: 300, Height: 200}, false},
		{"starts below the bottom edge", capture.Window{ID: 2, X: 1970, Y: 600, Width: 300, Height: 200}, false},
		{"ends at the left edge", capture.Window{ID: 3, X: 1620, Y: 100, Width: 300, Height: 200}, false},
		{"ends at the top edge", capture.Window{ID: 4, X: 1970, Y: -300, Width: 300, Height: 300}, false},
		{"one point on the right", capture.Window{ID: 5, X: 1621, Y: 100, Width: 300, Height: 200}, true},
		{"one point at the bottom", capture.Window{ID: 6, X: 1970, Y: -299, Width: 300, Height: 300}, true},
	} {
		o := testWindowOverlay([]capture.Window{tc.win})
		o.screenBounds = ui.Rect{X: 1920, Y: 0, W: 800, H: 600}
		o.cursor = func() (float64, float64) { return tc.win.X + 10, tc.win.Y + 10 }
		tt := ui.NewTester(o.view, 800, 600)
		tt.Key(0, ui.KeyW)
		tt.Frame()
		if o.hasHover != tc.want {
			t.Fatalf("%s: hover=%v want %v (%+v)", tc.name, o.hasHover, tc.want, o.hovered)
		}
	}
}

func TestOverlayWindowHoverUsesLiveCursorAndRejectsOtherDisplays(t *testing.T) {
	o := testWindowOverlay([]capture.Window{{ID: 1, X: 100, Y: 100, Width: 300, Height: 200, App: "In"}})
	o.cursor = func() (float64, float64) { return 150, 150 }
	tt := ui.NewTester(o.view, 800, 600)
	tt.Key(0, ui.KeyW)
	tt.Frame()
	if !o.hasHover || o.hovered.ID != 1 {
		t.Fatalf("live cursor hover %+v ok=%v", o.hovered, o.hasHover)
	}
	for name, win := range map[string]capture.Window{
		"above": {ID: 2, X: 100, Y: -400, Width: 300, Height: 200},
		"right": {ID: 3, X: 900, Y: 100, Width: 300, Height: 200},
		"below": {ID: 4, X: 100, Y: 700, Width: 300, Height: 200},
	} {
		o.windows = []capture.Window{win}
		o.cursor = func() (float64, float64) { return win.X + 10, win.Y + 10 }
		o.syncHover()
		tt.Frame()
		if o.hasHover {
			t.Fatalf("%s window lit up from this display: %+v", name, o.hovered)
		}
	}
}
