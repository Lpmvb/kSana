package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
	"kSana/internal/editor"
)

func TestEditorToolbarFitsAndBusyActions(t *testing.T) {
	for _, width := range []int{980, 1240} {
		e := testShotEditor()
		exports := 0
		e.onExport = func(bool) { exports++ }
		tt := ui.NewTester(e.view, float32(width), 700)
		for _, label := range []string{"撤销", "重做", "选择", "更多", "保存", "复制", "缩小", "放大", "适应窗口"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.X+r.W > float32(width) || r.Y < 0 || r.Y+r.H > 700 {
				t.Fatalf("%d: %s is outside window: %+v", width, label, r)
			}
		}
		// Disabled undo must not alter a new document.
		r, _ := tt.Find("撤销")
		tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
		if e.history.CanRedo() {
			t.Fatal("disabled undo changed history")
		}
		e.busy = true
		e.publish()
		tt.Frame()
		r, _ = tt.Find("复制")
		tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
		tt.Key(ui.Cmd, ui.KeyC)
		tt.Key(ui.Cmd, ui.KeyS)
		tt.Key(0, ui.KeyEnter)
		if exports != 0 {
			t.Fatal("busy editor exported again")
		}
		e.busy = false
		e.publish()
		tt.Frame()
		if err := tt.Click("复制"); err != nil {
			t.Fatal(err)
		}
		if exports != 1 {
			t.Fatal("primary action did not export")
		}
	}
}

func TestContextOptionsAndZoomShortcuts(t *testing.T) {
	e := testShotEditor()
	tt := ui.NewTester(e.view, 980, 700)
	if err := tt.Click("画笔"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("线宽"); !ok {
		t.Fatal("drawing tool has no line width")
	}
	if err := tt.Click("9"); err != nil {
		t.Fatal(err)
	}
	if e.width != 9 {
		t.Fatalf("line width=%v", e.width)
	}
	if err := tt.Click("标注颜色"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("蓝色"); err != nil {
		t.Fatal(err)
	}
	if e.ink.B != 237 {
		t.Fatal("named color did not select blue")
	}
	tt.Key(ui.Cmd, ui.Key0)
	if e.fit || e.zoom != 1 {
		t.Fatal("Cmd+0 did not select actual size")
	}
	tt.Key(ui.Cmd, ui.KeyEqual)
	if e.zoom != 1.25 {
		t.Fatal("Cmd+plus did not zoom in")
	}
	tt.Key(ui.Cmd, ui.KeyMinus)
	if e.zoom != 1 {
		t.Fatal("Cmd+minus did not zoom out")
	}
	if err := tt.Click("选择"); err != nil {
		t.Fatal(err)
	}
	e.palette = false
	tt.Frame()
	if e.optionsVisible() {
		t.Fatal("selection keeps drawing options open")
	}
}

func TestTextCopyDoesNotExportImage(t *testing.T) {
	e := testShotEditor()
	e.tool = editor.Text
	e.text = "选中的文字"
	exports := 0
	e.onExport = func(bool) { exports++ }
	tt := ui.NewTester(e.view, 1240, 800)
	if err := tt.Click("标注文字"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if exports != 0 {
		t.Fatal("copying text exported the image")
	}
	if tt.Clipboard() != e.text {
		t.Fatalf("text copy failed: %q", tt.Clipboard())
	}
}

func TestShortcutRecorderKeyboardActivation(t *testing.T) {
	value := "CmdOrCtrl+Shift+2"
	r := shortcutRecorder{}
	tt := ui.NewTester(func() { r.view(&value) }, 520, 100)
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("录入截图快捷键") {
		t.Fatal("recorder not reachable by Tab")
	}
	tt.Key(0, ui.KeyEnter)
	if !r.recording {
		t.Fatal("Return did not activate recorder")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.Key5)
	if r.recording || value != "Shift+Cmd+5" {
		t.Fatalf("keyboard recording failed: %s", value)
	}
}

func TestSettingsFormAndValidation(t *testing.T) {
	cfg := settings{Shortcut: "CmdOrCtrl+Shift+2", Directory: "/Users/test/Pictures/kSana"}
	a := &App{config: cfg, shortcut: cfg.Shortcut, directory: cfg.Directory}
	tt := ui.NewTester(a.panelView, 520, 488)
	if a.settingsDirty() {
		t.Fatal("unchanged settings are dirty")
	}
	save, saveOK := tt.Find("保存")
	quit, quitOK := tt.Find("退出")
	if !saveOK || !quitOK || save.Y != quit.Y || quit.X < 300 || save.Y+save.H > 464 {
		t.Fatalf("settings actions do not fit together at the right: save=%+v quit=%+v", save, quit)
	}
	for _, label := range []string{"保存目录", "选择文件夹…", "录制系统声音", "保存"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("missing %s", label)
		}
	}
	for _, status := range []string{"", "屏幕录制权限已允许", "设置已保存", "保存位置已更改，点击保存生效。", "请在系统设置 → 隐私与安全性 → 屏幕与系统音频录制中允许 kSana；系统要求时退出并重新打开应用"} {
		a.status = status
		tt.Frame()
		before, _ := tt.Find("保存")
		tt.Scroll(pt(260, 224), 0, 1000)
		after, _ := tt.Find("保存")
		if before.Y != after.Y || after.Y+after.H > 466 {
			t.Fatalf("normal status causes settings overflow: %q before=%+v after=%+v", status, before, after)
		}
	}
	if dir := os.Getenv("KSANA_ARTIFACTS"); dir != "" {
		saveTestImage(t, dir, "hig-settings-light.png", tt.Image())
		tt.SetDark(true)
		saveTestImage(t, dir, "hig-settings-dark.png", tt.Image())
	}
	a.directory = "relative/path"
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyS)
	if !a.settingsError || a.status != "保存目录必须是绝对路径" || a.config != cfg {
		t.Fatal("invalid directory saved without feedback")
	}
}

func TestNativeEditCommandsRespectFocus(t *testing.T) {
	e := testShotEditor()
	exports := 0
	e.onExport = func(bool) { exports++ }
	tt := ui.NewTester(e.view, 1240, 800)
	// The same command a native Edit > Copy menu item sends.
	tt.Command("copy")
	if exports != 1 {
		t.Fatal("native Copy on canvas did not export image")
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Command("copy")
	if exports != 3 {
		t.Fatal("native Copy from a toolbar control did not export image")
	}
	e.tool = editor.Text
	e.text = "原生菜单文字复制"
	e.publish()
	tt.Frame()
	if err := tt.Click("标注文字"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Command("copy")
	if exports != 3 || tt.Clipboard() != e.text {
		t.Fatal("native Copy did not preserve text editing")
	}
}

func TestTabNavigatesInsteadOfCopyingColor(t *testing.T) {
	e := testShotEditor()
	copied := 0
	e.onCopyText = func(string) { copied++ }
	tt := ui.NewTester(e.view, 1240, 800)
	tt.Key(0, ui.KeyTab)
	if copied != 0 {
		t.Fatal("Tab copied color instead of navigating")
	}
	if err := tt.Click("复制颜色"); err != nil {
		t.Fatal(err)
	}
	if copied != 1 {
		t.Fatal("color copy button failed")
	}
}
