package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type shortcutRecorder struct {
	recording      bool
	hint           string
	onBegin, onEnd func()
	rec            *ui.Signal[bool]
	hintSig        *ui.Signal[string]
	valueSig       *ui.Signal[string]
}

func (r *shortcutRecorder) stop() {
	if !r.recording {
		return
	}
	r.recording = false
	r.hint = ""
	if r.rec != nil {
		r.rec.Set(false)
	}
	if r.hintSig != nil {
		r.hintSig.Set("")
	}
	if r.onEnd != nil {
		r.onEnd()
	}
}

func (r *shortcutRecorder) bind(value *string) {
	r.rec = ui.NewSignal(r.recording)
	r.hintSig = ui.NewSignal(r.hint)
	r.valueSig = ui.NewSignal(*value)
	ui.Watch(r.valueSig.Get, func(v, _ string) { *value = v })
}

func (r *shortcutRecorder) begin() {
	if r.recording {
		return
	}
	r.recording = true
	r.hint = ""
	r.rec.Set(true)
	r.hintSig.Set("")
	if r.onBegin != nil {
		r.onBegin()
	}
}

func (r *shortcutRecorder) view(value *string) {
	r.bind(value)
	box := ui.Box().Key("shortcut-recorder").Style(
		s.Width(s.Percent(100)), s.Height(36), s.Padding(8, 12),
		s.Background(s.Palette.Surface),
		s.BorderWidth(func() float32 {
			if r.rec.Get() {
				return 2
			}
			return 1
		}),
		s.BorderColor(func() s.Color {
			if r.rec.Get() {
				return s.Palette.Accent
			}
			return s.Palette.Border
		}),
		s.Radius(7), s.Cursor(s.CursorPointer),
	).Focusable().Label("录入截图快捷键")
	box.OnClick(func() {
		box.Focus()
		r.begin()
	})
	box.OnPressOutside(func() {
		if r.recording {
			r.stop()
		}
	})
	box.OnFocus(func(on bool) {
		if !on && r.recording {
			r.stop()
		}
	})
	box.OnKey(func(ev ui.KeyEvent) bool {
		if !r.recording {
			return false
		}
		if ev.Repeat {
			return true
		}
		if ev.Key == ui.KeyEscape && ev.Mods == 0 {
			r.stop()
			return true
		}
		if ev.Key == ui.KeyTab && ev.Mods == 0 {
			r.stop()
			return false
		}
		key := ev.Key
		if key == ui.KeyUnknown {
			key = ev.Physical
		}
		if key == ui.KeyUnknown {
			r.hint = "请按含 ⌘、⌃ 或 ⌥ 的组合键，或 F1–F12"
			r.hintSig.Set(r.hint)
			return true
		}
		combo, ok := recordedShortcut(ev.Mods, key)
		if !ok {
			r.hint = "请按含 ⌘、⌃ 或 ⌥ 的组合键，或 F1–F12"
			r.hintSig.Set(r.hint)
			return true
		}
		*value = combo
		r.valueSig.Set(combo)
		r.stop()
		return true
	})
	box.Children(func() {
		ui.Text(func() string {
			if r.rec.Get() {
				if h := r.hintSig.Get(); h != "" {
					return h
				}
				return "请按下快捷键…  Esc 取消"
			}
			return displayShortcut(r.valueSig.Get()) + "  · 点击修改"
		}).Style(s.FontSize(13))
	})
}

func displayShortcut(value string) string {
	return strings.NewReplacer("CmdOrCtrl+", "⌘", "Command+", "⌘", "Cmd+", "⌘",
		"Super+", "⌘", "Ctrl+", "⌃", "Alt+", "⌥", "Shift+", "⇧").Replace(value)
}

func recordedShortcut(mods ui.Modifiers, key ui.Key) (string, bool) {
	var name string
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		name = string(rune('A' + key - ui.KeyA))
	case key >= ui.Key0 && key <= ui.Key9:
		name = string(rune('0' + key - ui.Key0))
	case key >= ui.KeyF1 && key <= ui.KeyF12:
		name = fmt.Sprintf("F%d", key-ui.KeyF1+1)
	default:
		name = map[ui.Key]string{
			ui.KeySpace: "Space", ui.KeyEnter: "Enter", ui.KeyTab: "Tab", ui.KeyEscape: "Escape",
			ui.KeyBackspace: "Backspace", ui.KeyDelete: "Delete", ui.KeyInsert: "Insert",
			ui.KeyHome: "Home", ui.KeyEnd: "End", ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown",
			ui.KeyUp: "Up", ui.KeyDown: "Down", ui.KeyLeft: "Left", ui.KeyRight: "Right",
			ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyComma: ",", ui.KeyPeriod: ".",
			ui.KeySlash: "/", ui.KeySemicolon: ";", ui.KeyQuote: "'", ui.KeyBracketLeft: "[",
			ui.KeyBracketRight: "]", ui.KeyBackslash: "\\", ui.KeyBackquote: "`",
		}[key]
	}
	if name == "" || (mods&(ui.Super|ui.Ctrl|ui.Alt) == 0 && !(key >= ui.KeyF1 && key <= ui.KeyF12)) {
		return "", false
	}
	var parts []string
	for _, m := range []struct {
		flag ui.Modifiers
		name string
	}{
		{ui.Ctrl, "Ctrl"}, {ui.Alt, "Alt"}, {ui.Shift, "Shift"}, {ui.Super, "Cmd"},
	} {
		if mods&m.flag != 0 {
			parts = append(parts, m.name)
		}
	}
	return strings.Join(append(parts, name), "+"), true
}
