package app

import (
	"embed"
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

func iconControl(c *ui.Context, icon, label, tip string, active bool, enabled ...bool) ui.Element {
	b := ui.Button(c.Key(label), "").Label(label).Tooltip(tip).Size(36, 36).Padding(8).
		Background(ui.Transparent).Border(0, ui.Transparent).Radius(18)
	if len(enabled) > 0 {
		b.Disabled(!enabled[0])
	}
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover.Alpha(.75))
	}
	if b.Pressed() {
		b.Background(c.Theme().SurfacePressed.Alpha(.8))
	}
	b.Selected(active)
	if active {
		b.Background(c.Theme().SurfacePressed.Alpha(.8)).TextColor(c.Theme().Accent)
	}
	b.Children(func() { ui.Icon(c, toolIcons[icon]).Size(20, 20) })
	return b
}

func iconButton(c *ui.Context, icon, label, tip string, active bool, enabled ...bool) bool {
	return iconControl(c, icon, label, tip, active, enabled...).Clicked()
}
func (e *shotEditor) iconButton(c *ui.Context, icon, label, tip string, active bool, enabled ...bool) bool {
	return iconControl(c, icon, label, tip, active, enabled...).HandleInput(e.handleEditCommand).Clicked()
}
