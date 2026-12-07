package app

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPermissionRequestDefersWindowAndCapture(t *testing.T) {
	a := &App{permissionRequestPending: true}
	// No native window exists: these actions must return before touching it.
	a.showPanel()
	if !a.permissionPanelDeferred {
		t.Fatal("settings must wait for the permission request")
	}
	a.start()
	if _, ok := a.gate.Begin(); !ok {
		t.Fatal("capture started while the permission dialog was pending")
	}
	a.gate.Cancel()
}

func TestSettingsScrollReachesBottomWithLongStatus(t *testing.T) {
	for _, size := range []struct{ w, h int }{{520, 500}, {380, 340}} {
		a := &App{shortcut: "CmdOrCtrl+Shift+2", directory: "/Users/test/Pictures/kSana",
			status: strings.Repeat("请在系统设置中允许屏幕录制权限，然后重新打开应用。", 24)}
		tt := ui.NewTester(a.panelView, float32(size.w), float32(size.h))
		before, ok := tt.Find("退出")
		if !ok || before.Y < float32(size.h) {
			t.Fatalf("expected overflowing settings at %dx%d: %+v", size.w, size.h, before)
		}
		tt.Scroll(pt(float32(size.w/2), float32(size.h/2)), 0, 10000)
		after, ok := tt.Find("退出")
		if !ok || after.Y < 0 || after.Y+after.H > float32(size.h) {
			t.Fatalf("bottom action unreachable at %dx%d: %+v", size.w, size.h, after)
		}
		if dir := os.Getenv("KSANA_ARTIFACTS"); dir != "" && size.w == 520 {
			saveTestImage(t, dir, "settings-scrolled.png", tt.Image())
		}
		tt.Scroll(pt(float32(size.w/2), float32(size.h/2)), 0, -10000)
		top, ok := tt.Find("kSana")
		if !ok || top.Y < 0 || top.Y >= float32(size.h) {
			t.Fatal("cannot return to settings header")
		}
		if dir := os.Getenv("KSANA_ARTIFACTS"); dir != "" && size.w == 520 {
			saveTestImage(t, dir, "settings.png", tt.Image())
		}
	}
}
