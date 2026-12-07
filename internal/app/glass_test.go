package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGlassChromeKeepsScreenshotOpaque(t *testing.T) {
	e := testShotEditor()
	tt := ui.NewTester(e.view, 1240, 800)
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		tt.SetVibrancy(true)
		img := tt.Image()
		if alpha := img.RGBAAt(8, 12).A; alpha != 0 {
			t.Fatalf("glass toolbar covered native material: alpha=%d", alpha)
		}
		if alpha := img.RGBAAt(2, 798).A; alpha != 0 {
			t.Fatalf("glass footer covered native material: alpha=%d", alpha)
		}
		// The checkerboard is content too: no desktop pixels may show through it.
		if alpha := img.RGBAAt(8, 120).A; alpha != 255 {
			t.Fatalf("canvas became translucent: alpha=%d", alpha)
		}
		dest, _ := e.camera(e.viewW, e.viewH)
		if alpha := img.RGBAAt(int(dest.X+50), int(editorToolbarHeight+dest.Y+50)).A; alpha != 255 {
			t.Fatalf("screenshot became translucent: alpha=%d", alpha)
		}
		if tt.FrameRequested() {
			t.Fatal("static glass requests continuous frames")
		}
		if dir := os.Getenv("KSANA_ARTIFACTS"); dir != "" {
			name := "liquid-glass-light.png"
			if dark {
				name = "liquid-glass-dark.png"
			}
			saveTestImage(t, dir, name, img)
		}
	}
	tt.SetPreferences(ui.Preferences{HighContrast: true})
	if alpha := tt.Image().RGBAAt(8, 12).A; alpha != 255 {
		t.Fatal("high contrast did not restore opaque chrome")
	}
	tt.SetPreferences(ui.Preferences{})
	tt.SetVibrancy(false)
	if alpha := tt.Image().RGBAAt(8, 12).A; alpha != 255 {
		t.Fatal("missing system material did not restore opaque chrome")
	}
}

func TestGlassSettingsAndContrastFallback(t *testing.T) {
	cfg := settings{Shortcut: "CmdOrCtrl+Shift+2", Directory: "/Users/test/Pictures/kSana"}
	a := &App{config: cfg, shortcut: cfg.Shortcut, directory: cfg.Directory}
	tt := ui.NewTester(a.panelView, 520, 620)
	tt.SetVibrancy(true)
	if alpha := tt.Image().RGBAAt(4, 4).A; alpha != 0 {
		t.Fatal("settings root hides native glass")
	}
	if dir := os.Getenv("KSANA_ARTIFACTS"); dir != "" {
		saveTestImage(t, dir, "liquid-glass-settings.png", tt.Image())
	}
	tt.SetPreferences(ui.Preferences{HighContrast: true, ReduceMotion: true})
	if alpha := tt.Image().RGBAAt(4, 4).A; alpha != 255 {
		t.Fatal("settings contrast fallback is translucent")
	}
	if _, ok := tt.Find("保存"); !ok {
		t.Fatal("glass removed settings controls")
	}
}

func TestCaptureHintsFollowSelectionAndDoNotBlockRelease(t *testing.T) {
	o := testOverlay()
	opened, canceled := 0, 0
	o.onEdit = func() { opened++ }
	o.onCancel = func() { canceled++ }
	tt := ui.NewTester(o.view, 800, 600)
	if _, ok := tt.Find("拖动选择截图区域"); !ok {
		t.Fatal("missing concise capture hint")
	}
	if _, ok := tt.Find("截取全屏"); !ok {
		t.Fatal("missing full-screen action")
	}
	if dir := os.Getenv("KSANA_ARTIFACTS"); dir != "" {
		saveTestImage(t, dir, "liquid-glass-capture-hint.png", tt.Image())
	}
	tt.Press(pt(150, 180), 0)
	tt.MoveTo(pt(400, 550))
	if _, ok := tt.Find("松开鼠标完成框选"); !ok {
		t.Fatal("hint did not follow selection state")
	}
	if _, ok := tt.Find("截取全屏"); ok {
		t.Fatal("capture actions remain active while dragging")
	}
	tt.Release(pt(400, 550))
	if opened != 1 {
		t.Fatal("drag release over hint failed to open editor")
	}
	if tt.FrameRequested() {
		t.Fatal("capture glass requests idle frames")
	}
	tt.Key(0, ui.KeyEscape)
	if canceled != 1 {
		t.Fatal("capture cancel stopped working")
	}
}

func TestEditorHintChangesWithToolAndRetainsError(t *testing.T) {
	e := testShotEditor()
	tt := ui.NewTester(e.view, 1240, 800)
	if _, ok := tt.Find("点击选择标注，拖动空白处移动画布"); !ok {
		t.Fatal("missing selection hint")
	}
	if err := tt.Click("箭头"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("拖动绘制箭头"); !ok {
		t.Fatal("hint did not follow tool")
	}
	e.status = "导出失败：测试错误"
	e.statusError = true
	e.publish()
	tt.Frame()
	if _, ok := tt.Find(e.status); !ok {
		t.Fatal("context hint hid export error")
	}
	if err := tt.Click("文字"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("输入文字后，点击图像放置"); !ok {
		t.Fatal("text hint not updated")
	}
}
