package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

type shortcutRecorder struct {
	recording      bool
	hint           string
	onBegin, onEnd func()
}

func (r *shortcutRecorder) stop() {
	if !r.recording {
		return
	}
	r.recording = false
	r.hint = ""
	if r.onEnd != nil {
		r.onEnd()
	}
}

func (r *shortcutRecorder) view(c *ui.Context, value *string) {
	t := c.Theme()
	box := ui.Box(c.Key("shortcut-recorder")).WidthPercent(100).Height(36).
		Padding(8, 12).Background(t.Surface).Border(1, t.Border).Radius(7).
		Focusable().Label("录入截图快捷键").Cursor(ui.CursorPointer).
		HandleInput(func(ev ui.InputEvent) bool {
			if !r.recording {
				return false
			}
			if ev.Kind == ui.InputText || ev.Kind == ui.InputCompose {
				return true
			}
			if ev.Kind != ui.InputKeyDown {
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
				key = ev.PhysicalKey
			}
			if key == ui.KeyUnknown {
				return true
			} // Modifier-only presses.
			combo, ok := recordedShortcut(ev.Mods, key)
			if !ok {
				r.hint = "请按含 ⌘、⌃ 或 ⌥ 的组合键，或 F1–F12"
				return true
			}
			*value = combo
			r.stop()
			return true
		})
	if box.Clicked() || box.Shortcut(0, ui.KeyEnter) || box.Shortcut(0, ui.KeySpace) {
		box.Focus()
		if !r.recording {
			r.recording = true
			r.hint = ""
			if r.onBegin != nil {
				r.onBegin()
			}
		}
	}
	if r.recording && (!box.Focused() || box.PressedOutside()) {
		r.stop()
	}
	label := displayShortcut(*value) + "  · 点击修改"
	if r.recording {
		box.Border(2, t.Accent)
		label = "请按下快捷键…  Esc 取消"
		if r.hint != "" {
			label = r.hint
		}
	}
	box.Children(func() { ui.Text(c, label).FontSize(13) })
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
