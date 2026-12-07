package app

import (
	"embed"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

//go:embed assets/lucide/*.svg
var lucideAssets embed.FS

// Parse bundled vectors once, never on the rendering path.
var toolIcons = func() map[string]*ui.SVG {
	names := map[string]string{
		"copy": "copy", "save": "save", "pin": "pin",
		"cursor": "mouse-pointer-2", "arrow": "move-up-right", "text": "type",
		"measure": "ruler", "rect": "square", "redact": "square",
		"pencil": "pencil", "highlight": "highlighter", "crop": "crop",
		"eraser": "eraser", "picker": "pipette", "undo": "undo-2", "redo": "redo-2",
		"refresh": "scan-line", "minus": "minus", "plus": "plus", "fit": "maximize",
		"more": "ellipsis", "trash": "trash-2",
	}
	out := make(map[string]*ui.SVG, len(names))
	for name, asset := range names {
		data, err := lucideAssets.ReadFile("assets/lucide/" + asset + ".svg")
		if err != nil {
			panic(err)
		}
		svg := strings.ReplaceAll(string(data), "stroke-width=\"2\"", "stroke-width=\"1.75\"")
		if name == "redact" {
			svg = strings.ReplaceAll(svg, "fill=\"none\"", "fill=\"currentColor\"")
		}
		out[name] = ui.MustParseSVG([]byte(svg))
	}
	return out
}()

func iconControl(icon, label, tip string, active func() bool, enabled func() bool) ui.Element {
	if active == nil {
		active = func() bool { return false }
	}
	if enabled == nil {
		enabled = func() bool { return true }
	}
	b := ui.Button("").Key(label).Label(label).Tooltip(tip).Style(
		s.Width(36), s.Height(36), s.Padding(8),
		s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Radius(18),
		s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(.75))),
		s.Pressed(s.Background(s.Palette.SurfacePressed.Alpha(.8))),
		s.Checked(s.Background(s.Palette.SurfacePressed.Alpha(.8)), s.TextColor(s.Palette.Accent)),
	).Selected(active).Disabled(func() bool { return !enabled() })
	b.Children(func() { ui.Icon(toolIcons[icon]).Style(s.Width(20), s.Height(20)) })
	return b
}

func (e *shotEditor) iconButton(icon, label, tip string, active func() bool, enabled func() bool, onClick func()) {
	e.iconButtonRev(e.uiRev, icon, label, tip, active, enabled, onClick)
}

func (e *shotEditor) iconButtonRev(rev *ui.Signal[int], icon, label, tip string, active func() bool, enabled func() bool, onClick func()) {
	read := func() {
		if rev != nil {
			rev.Get()
		}
	}
	b := iconControl(icon, label, tip, func() bool {
		read()
		return active != nil && active()
	}, func() bool {
		read()
		return enabled == nil || enabled()
	})
	b.OnClick(func() {
		if enabled != nil && !enabled() {
			return
		}
		if onClick != nil {
			onClick()
		}
	})
}
