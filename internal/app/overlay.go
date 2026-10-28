package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kSana/internal/editor"
)

type overlay struct {
	win            *mygo.Window
	doc            *editor.Document
	bitmap         *ui.Bitmap
	tool           editor.Tool
	dragging       bool
	start, pointer editor.Point
	draft          *editor.Mark
	text           string
	magnify        bool
	onActivate     func()
	onCancel       func()
	onExport       func(bool)
	onEdit         func()
}

func (o *overlay) view(c *ui.Context) {
	if c.Shortcut(0, ui.KeyEscape) {
		o.onCancel()
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyZ) {
		o.doc.Undo()
	}
	if c.Shortcut(ui.Cmd, ui.KeyA) {
		o.doc.SelectAll()
		o.tool = editor.Select
	}
	if c.Shortcut(0, ui.KeyEnter) || c.Shortcut(ui.Cmd, ui.KeyC) {
		if o.onEdit != nil {
			o.onEdit()
			return
		}
		o.onExport(false)
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyS) {
		o.onExport(true)
		return
	}
	if c.Shortcut(0, ui.KeySpace) {
		o.magnify = !o.magnify
	}
	ui.Box(c).Fill().Children(func() {
		canvas := ui.Box(c.Key("canvas")).Fill().Cursor(ui.CursorCrosshair).Label("截图画布")
		x, y, over := canvas.PointerPosition()
		o.pointer = o.doc.Clamp(editor.Point{X: float64(x), Y: float64(y)})
		_, _, held := canvas.Dragged()
		if held && !o.dragging {
			o.onActivate()
			o.dragging = true
			o.start = o.pointer
			if o.tool == editor.Select {
				o.doc.Selection = editor.Rect{}
				o.doc.Marks = nil
			} else if o.tool == editor.Text {
				if o.doc.Selection.Contains(o.pointer) && o.text != "" {
					o.doc.Marks = append(o.doc.Marks, editor.Mark{Tool: editor.Text, A: o.pointer, Text: o.text})
				}
			} else if o.doc.Selection.Contains(o.pointer) {
				o.draft = &editor.Mark{Tool: o.tool, A: o.start, B: o.pointer}
			}
		}
		if held {
			if o.tool == editor.Select {
				o.doc.Selection = editor.Between(o.start, o.pointer)
			}
			if o.draft != nil {
				o.draft.B = o.pointer
			}
		}
		if !held && o.dragging {
			o.dragging = false
			if o.draft != nil {
				if math.Hypot(o.draft.B.X-o.draft.A.X, o.draft.B.Y-o.draft.A.Y) > 2 {
					o.doc.Marks = append(o.doc.Marks, *o.draft)
				}
				o.draft = nil
			}
			if o.onEdit != nil && !o.doc.CropBounds().Empty() {
				o.onEdit()
				return
			}
		}
		canvas.Draw(func(p *ui.Painter, r ui.Rect) { o.paint(p, r, over) })
		if !o.dragging && o.onEdit == nil {
			o.toolbar(c)
		}
		if o.onEdit != nil && !o.dragging {
			ui.Row(c).Absolute().Bottom(28).Left(28).Padding(12, 18).Gap(12).Background(ui.RGB(27, 31, 41)).Radius(10).Children(func() {
				ui.Text(c, "拖动框选，松手进入编辑器 · Esc 取消").FontSize(13).TextColor(ui.RGB(255, 255, 255))
				if ui.Button(c, "截取全屏").Clicked() {
					o.doc.SelectAll()
					o.onEdit()
				}
				if ui.Button(c, "取消").Clicked() {
					o.onCancel()
				}
			})
		}
	})
}

func uiRect(r editor.Rect) ui.Rect {
	return ui.Rect{X: float32(r.X), Y: float32(r.Y), W: float32(r.W), H: float32(r.H)}
}

var markColor = ui.RGB(255, 64, 77)

func (o *overlay) paint(p *ui.Painter, r ui.Rect, over bool) {
	p.Image(o.bitmap, r, ui.FillBox)
	sel := uiRect(o.doc.Selection)
	shade := ui.RGBA(0, 0, 0, 0.48)
	if sel.W > 0 && sel.H > 0 {
		p.Fill(ui.Rect{W: r.W, H: sel.Y}, shade, 0)
		p.Fill(ui.Rect{Y: sel.Y + sel.H, W: r.W, H: max(0, r.H-sel.Y-sel.H)}, shade, 0)
		p.Fill(ui.Rect{Y: sel.Y, W: sel.X, H: sel.H}, shade, 0)
		p.Fill(ui.Rect{X: sel.X + sel.W, Y: sel.Y, W: max(0, r.W-sel.X-sel.W), H: sel.H}, shade, 0)
		p.Clip(sel, 0, func() {
			for _, m := range o.doc.Marks {
				paintMark(p, m)
			}
			if o.draft != nil {
				paintMark(p, *o.draft)
			}
		})
		p.Stroke(sel, ui.RGB(255, 255, 255), 0, 1)
		crop := o.doc.CropBounds()
		label := fmt.Sprintf("%d × %d px", crop.Dx(), crop.Dy())
		y := max(8, sel.Y-30)
		p.Fill(ui.Rect{X: sel.X, Y: y, W: 160, H: 24}, ui.RGBA(20, 24, 34, 0.95), 5)
		p.Text(sel.X+8, y+4, label, 12, ui.RGB(255, 255, 255))
	} else {
		p.Fill(r, shade, 0)
	}
	if over && o.tool == editor.Select && !o.dragging {
		x, y := float32(o.pointer.X), float32(o.pointer.Y)
		p.Line(x, 0, x, r.H, 0.5, ui.RGBA(255, 255, 255, 0.6))
		p.Line(0, y, r.W, y, 0.5, ui.RGBA(255, 255, 255, 0.6))
		if o.magnify {
			o.paintMagnifier(p, r, x, y)
		}
	}
}

func paintMark(p *ui.Painter, m editor.Mark) {
	paintMarkAt(p, m, 1, "")
}

func paintMarkAt(p *ui.Painter, m editor.Mark, z float64, measurement string) {
	a, b := m.A, m.B
	ink := m.Ink()
	markColor := ui.Color{R: ink.R, G: ink.G, B: ink.B, A: ink.A}
	width := float32(m.Stroke() * z)
	switch m.Tool {
	case editor.Rectangle:
		p.Stroke(uiRect(editor.Between(a, b)), markColor, 0, width)
	case editor.Redact:
		p.Fill(uiRect(editor.Between(a, b)), ui.RGB(0, 0, 0), 0)
	case editor.Arrow:
		strokeLine(p, a, b, width, markColor)
		for _, e := range editor.ArrowHead(a, b, 14*z) {
			strokeLine(p, b, e, width, markColor)
		}
	case editor.Text:
		p.Text(float32(a.X), float32(a.Y), m.Text, float32(20*z), markColor)
	case editor.Pencil:
		var path ui.Path
		for i, point := range m.Points {
			if i == 0 {
				path.MoveTo(float32(point.X), float32(point.Y))
			} else {
				path.LineTo(float32(point.X), float32(point.Y))
			}
		}
		p.StrokePath(&path, width, markColor)
	case editor.Highlight:
		p.Fill(uiRect(editor.Between(a, b)), markColor.Alpha(80.0/255), 0)
	case editor.Measure:
		strokeLine(p, a, b, width, markColor)
		for _, point := range []editor.Point{a, b} {
			strokeLine(p, editor.Point{X: point.X, Y: point.Y - 6*z}, editor.Point{X: point.X, Y: point.Y + 6*z}, width, markColor)
		}
		p.Text(float32((a.X+b.X)/2), float32((a.Y+b.Y)/2-24*z), measurement, float32(14*z), markColor)
	}
}

func strokeLine(p *ui.Painter, a, b editor.Point, width float32, ink ui.Color) {
	path := (&ui.Path{}).MoveTo(float32(a.X), float32(a.Y)).LineTo(float32(b.X), float32(b.Y))
	p.StrokePath(path, width, ink)
}

func (o *overlay) paintMagnifier(p *ui.Painter, r ui.Rect, x, y float32) {
	const size float32 = 120
	dx, dy := x+24, y+24
	if dx+size > r.W {
		dx = x - size - 24
	}
	if dy+size > r.H {
		dy = y - size - 24
	}
	dx = max(0, dx)
	dy = max(0, dy)
	w, h := o.bitmap.Size()
	sx, sy := float32(w)/r.W, float32(h)/r.H
	src := ui.Rect{X: max(0, min(x*sx-12, float32(w)-24)), Y: max(0, min(y*sy-12, float32(h)-24)), W: 24, H: 24}
	dest := ui.Rect{X: dx, Y: dy, W: size, H: size}
	p.ImageRegion(o.bitmap, src, dest, ui.ImageOptions{})
	p.Stroke(dest, ui.RGB(255, 255, 255), 0, 2)
	p.Line(dx+size/2, dy, dx+size/2, dy+size, 1, markColor)
	p.Line(dx, dy+size/2, dx+size, dy+size/2, 1, markColor)
}

func (o *overlay) toolbar(c *ui.Context) {
	valid := !o.doc.CropBounds().Empty()
	width := float32(min(o.doc.Width-24, 640))
	left := max(12, min(float32(o.doc.Selection.X), float32(o.doc.Width)-width-12))
	top := float32(o.doc.Selection.Y+o.doc.Selection.H) + 12
	height := float32(100)
	if o.tool == editor.Text {
		height = 142
	}
	if !valid || top+height > float32(o.doc.Height)-12 {
		top = max(12, float32(o.doc.Selection.Y)-height-12)
	}
	ui.Column(c.Key("toolbar")).Absolute().Left(left).Top(top).Width(width).Padding(10).Gap(8).
		Background(ui.RGB(27, 31, 41)).Radius(12).Children(func() {
		ui.Row(c).Gap(6).Children(func() {
			for _, item := range []struct {
				tool editor.Tool
				name string
			}{
				{editor.Select, "框选"}, {editor.Rectangle, "矩形"}, {editor.Arrow, "箭头"}, {editor.Redact, "遮挡"}, {editor.Text, "文字"},
			} {
				name := item.name
				if o.tool == item.tool {
					name = "• " + name
				}
				if ui.Button(c.Key(item.name), name).Disabled(item.tool != editor.Select && !valid).Clicked() {
					o.tool = item.tool
				}
			}
			if ui.Button(c, "撤销").Disabled(len(o.doc.Marks) == 0).Clicked() {
				o.doc.Undo()
			}
			ui.Spacer(c)
			if ui.Button(c, "取消").Clicked() {
				o.onCancel()
			}
		})
		if o.tool == editor.Text {
			ui.TextInput(c.Key("annotation-text"), &o.text).Placeholder("输入文字，再点击选区放置").WidthPercent(100)
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, "空格 放大镜 · ⌘A 全屏").FontSize(11).TextColor(ui.RGB(185, 192, 206)).Grow(1)
			if ui.Button(c, "保存 ⌘S").Disabled(!valid).Clicked() {
				o.onExport(true)
			}
			if ui.PrimaryButton(c, "复制 ↵").Disabled(!valid).Clicked() {
				o.onExport(false)
			}
		})
	})
}
