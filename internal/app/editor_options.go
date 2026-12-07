package app

import (
	"image/color"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kSana/internal/editor"
)

func (e *shotEditor) optionsBar() {
	ui.Row().Key("tool-options").Role(ui.RoleToolbar).Label("标注选项").Style(
		s.Height(editorOptionsHeight), s.Padding(0, 20), s.Gap(8), s.Align(s.Center),
		s.Background(func() s.Color { return glassSurface() }),
	).Children(func() {
		ui.Show(func() bool { e.uiRev.Get(); return e.more }, func() { e.moreOptions() })
		ui.Show(func() bool { e.uiRev.Get(); return e.tool == editor.Text }, func() { e.textField() })
		ui.Show(func() bool { e.uiRev.Get(); return e.styleTool() || e.palette }, func() { e.styleOptions() })
	})
}

func (e *shotEditor) textField() {
	ui.TextInput(e.textSig).Placeholder("输入文字后点击图像放置").Key("editor-text").Label("标注文字").Style(s.Width(220)).Disabled(func() bool {
		e.uiRev.Get()
		return e.busy
	})
}

func (e *shotEditor) moreOptions() {
	for _, item := range []struct {
		tool        editor.Tool
		icon, label string
	}{{editor.Redact, "redact", "遮挡"}, {editor.Eraser, "eraser", "橡皮"}, {editor.Picker, "picker", "取色"}} {
		tool := item.tool
		e.iconButton(item.icon, item.label, item.label, func() bool { return e.tool == tool }, func() bool { return !e.busy }, func() {
			e.selectTool(tool)
			e.more = false
			e.changed()
		})
	}
	e.iconButton("trash", "删除标注", "删除选中标注 · Delete", func() bool { return false }, func() bool {
		return e.selected >= 0 && !e.busy
	}, e.deleteSelected)
	ui.Spacer()
}

func (e *shotEditor) styleOptions() {
	ui.Button("标注颜色").Style(s.Height(30), s.Radius(15)).Disabled(func() bool {
		e.uiRev.Get()
		return e.busy
	}).OnClick(func() {
		e.palette = !e.palette
		e.more = false
		e.changed()
	})
	ui.Show(func() bool { e.uiRev.Get(); return e.palette }, func() { e.colorPalette() })
	ui.Show(func() bool { e.uiRev.Get(); return e.usesLineWidth() }, func() { e.lineWidthOptions() })
	ui.Spacer()
	ui.Show(func() bool { return ui.Current().Size().Get().Width >= 1100 }, func() {
		ui.Text("用于新标注").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

func (e *shotEditor) usesLineWidth() bool {
	return e.tool != editor.Text && e.tool != editor.Highlight && e.styleTool()
}

func (e *shotEditor) lineWidthOptions() {
	ui.Text("线宽").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	widths := [...]float64{1, 3, 5, 9}
	index := 0
	for i, w := range widths {
		if e.width == w {
			index = i
		}
	}
	selected := ui.NewSignal(index)
	ui.Watch(selected.Get, func(i, _ int) {
		if i >= 0 && i < len(widths) {
			e.width = widths[i]
		}
	})
	ui.Segmented(selected, "1", "3", "5", "9").Key("stroke-width").Label("线宽").Style(s.Width(148), s.Height(28)).Disabled(func() bool {
		e.uiRev.Get()
		return e.busy
	})
}

func (e *shotEditor) colorPalette() {
	for _, item := range [...]struct {
		name string
		ink  color.RGBA
	}{
		{"红色", color.RGBA{255, 64, 77, 255}}, {"黄色", color.RGBA{255, 194, 40, 255}}, {"绿色", color.RGBA{38, 167, 102, 255}},
		{"蓝色", color.RGBA{45, 119, 237, 255}}, {"紫色", color.RGBA{151, 89, 214, 255}}, {"黑色", color.RGBA{0, 0, 0, 255}}, {"白色", color.RGBA{255, 255, 255, 255}},
	} {
		ink := item.ink
		e.colorSwatch(item.name, ink).OnClick(func() {
			e.ink = ink
			e.publish()
		})
	}
}

func (e *shotEditor) colorSwatch(name string, ink color.RGBA) ui.Element {
	face := s.RGB(ink.R, ink.G, ink.B)
	selected := func() bool {
		e.uiRev.Get()
		return e.ink == ink
	}
	swatch := ui.Button("").Key(name).Label(name).Tooltip(name).Style(
		s.Width(28), s.Height(28), s.Padding(0), s.NoShrink(true),
		s.Background(face), s.Radius(14),
		s.BorderWidth(func() float32 {
			if selected() {
				return 2
			}
			return 1
		}),
		s.BorderColor(func() s.Color {
			if selected() {
				return s.Palette.Accent
			}
			return s.Palette.Border
		}),
	).Selected(selected).Disabled(func() bool {
		e.uiRev.Get()
		return e.busy
	})
	swatch.Draw(func(p *ui.Painter, r ui.Rect) {
		if e.ink == ink {
			paintSelectedSwatch(p, r, face, s.Palette.Accent, name)
		}
	})
	return swatch
}

func paintSelectedSwatch(p *ui.Painter, r ui.Rect, face, accent s.Color, name string) {
	// Selected supplies accessibility state; keep the original swatch color.
	p.Fill(r, face, 14)
	p.Border(r, accent, 2, 14)
	ink := s.RGB(255, 255, 255)
	if name == "黄色" || name == "白色" {
		ink = s.RGB(0, 0, 0)
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	var check ui.Path
	check.MoveTo(x-5, y)
	check.LineTo(x-1, y+4)
	check.LineTo(x+5, y-4)
	p.StrokePath(&check, 1.8, ink)
}
