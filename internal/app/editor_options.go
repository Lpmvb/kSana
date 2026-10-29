package app

import (
	"github.com/egoist/mygo/ui"
	"image/color"
	"kSana/internal/editor"
)

func (e *shotEditor) optionsBar(c *ui.Context) {
	ui.Row(c.Key("tool-options")).Role(ui.RoleToolbar).Label("标注选项").Height(editorOptionsHeight).Padding(0, 20).Gap(8).AlignItems(ui.Center).Background(glassSurface(c)).Children(func() {
		if e.more {
			e.moreOptions(c)
		}
		if e.tool == editor.Text {
			e.textEditing = ui.TextInput(c.Key("editor-text"), &e.text).Label("标注文字").Width(220).Placeholder("输入文字后点击图像放置").Disabled(e.busy).Focused()
		}
		if e.styleTool() || e.palette {
			e.styleOptions(c)
		}
	})
}

func (e *shotEditor) moreOptions(c *ui.Context) {
	for _, item := range []struct {
		tool        editor.Tool
		icon, label string
	}{{editor.Redact, "redact", "遮挡"}, {editor.Eraser, "eraser", "橡皮"}, {editor.Picker, "picker", "取色"}} {
		if e.iconButton(c, item.icon, item.label, item.label, e.tool == item.tool, !e.busy) {
			e.selectTool(item.tool)
			e.more = false
		}
	}
	if e.iconButton(c, "trash", "删除标注", "删除选中标注 · Delete", false, e.selected >= 0 && !e.busy) {
		e.deleteSelected()
	}
	ui.Spacer(c)
}

func (e *shotEditor) styleOptions(c *ui.Context) {
	if ui.Button(c, "标注颜色").HandleInput(e.handleEditCommand).Height(30).Radius(15).Disabled(e.busy).Clicked() {
		e.palette = !e.palette
		e.more = false
	}
	if e.palette {
		e.colorPalette(c)
	}
	if e.usesLineWidth() {
		e.lineWidthOptions(c)
	}
	ui.Spacer(c)
	if e.viewW >= 1100 {
		ui.Text(c, "用于新标注").FontSize(12).TextColor(c.Theme().TextMuted)
	}
}

func (e *shotEditor) usesLineWidth() bool {
	return e.tool != editor.Text && e.tool != editor.Highlight && e.styleTool()
}

func (e *shotEditor) lineWidthOptions(c *ui.Context) {
	ui.Text(c, "线宽").FontSize(12).TextColor(c.Theme().TextMuted)
	index := 0
	widths := [...]float64{1, 3, 5, 9}
	for i, w := range widths {
		if e.width == w {
			index = i
		}
	}
	if ui.Segmented(c.Key("stroke-width"), &index, "1", "3", "5", "9").Label("线宽").Width(148).Height(28).Disabled(e.busy).Changed() {
		e.width = widths[index]
	}
}

func (e *shotEditor) colorPalette(c *ui.Context) {
	for _, item := range [...]struct {
		name string
		ink  color.RGBA
	}{
		{"红色", color.RGBA{255, 64, 77, 255}}, {"黄色", color.RGBA{255, 194, 40, 255}}, {"绿色", color.RGBA{38, 167, 102, 255}},
		{"蓝色", color.RGBA{45, 119, 237, 255}}, {"紫色", color.RGBA{151, 89, 214, 255}}, {"黑色", color.RGBA{0, 0, 0, 255}}, {"白色", color.RGBA{255, 255, 255, 255}},
	} {
		if e.colorSwatch(c, item.name, item.ink).Clicked() {
			e.ink = item.ink
		}
	}
}

func (e *shotEditor) colorSwatch(c *ui.Context, name string, ink color.RGBA) ui.Element {
	t := c.Theme()
	selected := e.ink == ink
	face := ui.Color{R: ink.R, G: ink.G, B: ink.B, A: 255}
	swatch := ui.Button(c.Key(name), "").HandleInput(e.handleEditCommand).Label(name).Tooltip(name).Size(28, 28).Padding(0).Shrink(0).Background(face).Radius(14).Border(1, t.Border).Selected(selected).Disabled(e.busy)
	if selected {
		swatch.Border(2, t.Accent)
		swatch.Draw(func(p *ui.Painter, r ui.Rect) { paintSelectedSwatch(p, r, face, t.Accent, name) })
	}
	return swatch
}

func paintSelectedSwatch(p *ui.Painter, r ui.Rect, face, accent ui.Color, name string) {
	// Selected supplies accessibility state; keep the original swatch color.
	p.Fill(r, face, 14)
	p.Stroke(r, accent, 14, 2)
	ink := ui.RGB(255, 255, 255)
	if name == "黄色" || name == "白色" {
		ink = ui.RGB(0, 0, 0)
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	var check ui.Path
	check.MoveTo(x-5, y)
	check.LineTo(x-1, y+4)
	check.LineTo(x+5, y-4)
	p.StrokePath(&check, 1.8, ink)
}
