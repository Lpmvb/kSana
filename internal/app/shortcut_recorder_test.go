package app

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestShortcutRecorderKeyboardAndCancellation(t *testing.T) {
	value := "CmdOrCtrl+Shift+2"
	started, stopped := 0, 0
	r := shortcutRecorder{onBegin: func() { started++ }, onEnd: func() { stopped++ }}
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			r.view(&value)
			ui.TextInput(ui.NewSignal("")).Key("other").Label("其他输入")
		})
	}, 520, 200)
	click := func() {
		t.Helper()
		if err := tt.Click("录入截图快捷键"); err != nil {
			t.Fatal(err)
		}
	}
	click()
	if !r.recording || started != 1 {
		t.Fatal("click did not start recording")
	}
	tt.Key(0, ui.KeyA)
	if value != "CmdOrCtrl+Shift+2" || !r.recording {
		t.Fatal("plain text became a shortcut")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.Key4)
	if value != "Shift+Cmd+4" || r.recording || stopped != 1 {
		t.Fatalf("chord not recorded: %q %+v", value, r)
	}
	click()
	tt.Key(ui.Cmd, ui.KeyUnknown) // A modifier alone must keep listening.
	if !r.recording {
		t.Fatal("modifier-only key ended recording")
	}
	tt.Key(0, ui.KeyEscape)
	if value != "Shift+Cmd+4" || r.recording || stopped != 2 {
		t.Fatal("Escape did not preserve the prior shortcut")
	}
	click()
	if err := tt.Click("其他输入"); err != nil {
		t.Fatal(err)
	}
	if r.recording || stopped != 3 {
		t.Fatal("focus loss did not restore the shortcut")
	}
	click()
	tt.Key(0, ui.KeyF8)
	if value != "F8" || r.recording || stopped != 4 {
		t.Fatal("function key not recorded")
	}
}

func TestEditorEscapeClosesWithTextAndOptionsOpen(t *testing.T) {
	e := testShotEditor()
	closed := 0
	e.onClose = func() { closed++ }
	tt := ui.NewTester(e.view, 1240, 800)
	if err := tt.Click("文字"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("标注文字"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if closed != 1 {
		t.Fatal("Escape in text input did not close the editor")
	}
}
