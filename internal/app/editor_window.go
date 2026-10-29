package app

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kSana/internal/editor"
)

// shotEditor keeps geometry in document DIPs. Zoom/pan only alter the
// camera: pointer input is mapped through its inverse before editing.
type shotEditor struct {
	win                                      *mygo.Window
	doc                                      *editor.Document
	bitmap                                   *ui.Bitmap
	checker                                  checkerCache
	opaque                                   bool
	strokes                                  []strokeCache
	draftStroke                              strokeCache
	history                                  editor.History
	tool                                     editor.Tool
	ink                                      color.RGBA
	width                                    float64
	zoom                                     float64
	fit                                      bool
	pan                                      editor.Point
	pointer                                  editor.Point
	sample                                   color.RGBA
	selected                                 int
	dragging, panning, pinned, palette, more bool
	start, last                              editor.Point
	draft                                    *editor.Mark
	text, status                             string
	busy                                     bool
	pngRevision, pngMeasured                 uint64
	pngBytes                                 int64
	pngPending, pngFailed, closed            bool
	statusError                              bool
	onStateChanged                           func()
	viewW, viewH                             float64
	onExport                                 func(bool)
	onCopyText                               func(string)
	textEditing                              bool
	onPin                                    func(bool)
	onRetake                                 func()
	onClose                                  func()
}

func newShotEditor(doc *editor.Document) *shotEditor {
	return &shotEditor{doc: doc, bitmap: ui.NewBitmap(doc.Image), opaque: doc.Image.Opaque(), ink: color.RGBA{255, 64, 77, 255}, width: 3,
		fit: true, zoom: 1, selected: -1, sample: color.RGBA{0, 0, 0, 255}, text: "文字", status: "", pngRevision: 1}
}

func (e *shotEditor) view(c *ui.Context) {
	prepareGlass(c)
	if e.onStateChanged != nil {
		defer e.onStateChanged()
	}
	t := c.Theme()
	cw, ch := c.Size()
	e.viewW = float64(cw)
	e.viewH = float64(ch) - editorToolbarHeight - editorFooterHeight
	if e.optionsVisible() {
		e.viewH -= editorOptionsHeight
	}
	if c.Shortcut(ui.Cmd, ui.KeyC) && e.onExport != nil && !e.busy {
		e.onExport(false)
	}
	if c.Shortcut(ui.Cmd, ui.KeyS) && e.onExport != nil && !e.busy {
		e.onExport(true)
	}
	if c.Shortcut(ui.Cmd, ui.KeyZ) && !e.busy {
		e.undo()
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ) && !e.busy {
		e.redo()
	}
	if (c.Shortcut(ui.Cmd, ui.KeyW) || c.Shortcut(0, ui.KeyEscape)) && e.onClose != nil {
		e.onClose()
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyMinus) {
		e.setZoom(1 / 1.25)
	}
	if c.Shortcut(ui.Cmd, ui.KeyEqual) || c.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual) {
		e.setZoom(1.25)
	}
	if c.Shortcut(ui.Cmd, ui.Key0) {
		e.zoom = 1
		e.fit = false
		e.pan = editor.Point{}
	}
	if e.tool != editor.Text && !e.busy {
		if c.Shortcut(0, ui.KeyEnter) && e.onExport != nil && !e.busy {
			e.onExport(false)
		}
		for _, s := range []struct {
			k    ui.Key
			tool editor.Tool
		}{{ui.KeyV, editor.Select}, {ui.KeyA, editor.Arrow}, {ui.KeyT, editor.Text},
			{ui.KeyR, editor.Rectangle}, {ui.KeyP, editor.Pencil}, {ui.KeyH, editor.Highlight}, {ui.KeyC, editor.Crop}, {ui.KeyI, editor.Picker}, {ui.KeyE, editor.Eraser}, {ui.KeyM, editor.Measure}} {
			if c.Shortcut(0, s.k) {
				e.selectTool(s.tool)
			}
		}

		if c.Shortcut(0, ui.KeyBackspace) || c.Shortcut(0, ui.KeyDelete) {
			e.deleteSelected()
		}
	}
	ui.Column(c).Fill().Gap(0).Children(func() {
		e.textEditing = false
		e.toolbar(c)
		if e.optionsVisible() {
			e.optionsBar(c)
		}
		area := ui.Box(c.Key("editor-canvas")).Grow(1).WidthPercent(100).Label("编辑画布").HandleInput(e.handleEditCommand).AutoFocus().Cursor(ui.CursorCrosshair)
		if e.tool == editor.Select {
			area.Cursor(ui.CursorGrab)
		}
		x, y, over := area.PointerPosition()
		_, _, held := area.Dragged()
		// Previous layout is stable during input; on resize, use the new
		// view's size rather than retaining a stale transform.
		cw, ch := c.Size()
		e.viewW = float64(cw)
		e.viewH = float64(ch) - editorToolbarHeight - editorFooterHeight
		if e.optionsVisible() {
			e.viewH -= editorOptionsHeight
		}
		dest, z := e.camera(e.viewW, e.viewH)
		point := editor.Point{X: (float64(x)-dest.X)/z + e.doc.Selection.X, Y: (float64(y)-dest.Y)/z + e.doc.Selection.Y}
		e.pointer = point
		if over {
			e.sampleAt(point)
		}
		e.input(point, held, over, z)
		area.Draw(func(p *ui.Painter, r ui.Rect) { e.paintCanvas(p, r, t) })
		e.footer(c)
	})
}

func (e *shotEditor) camera(w, h float64) (editor.Rect, float64) {
	sel := e.doc.Selection
	z := e.zoom
	if e.fit {
		z = min(1, min(max(1, w-96)/max(1, sel.W), max(1, h-96)/max(1, sel.H)))
	}
	z = max(0.05, z)
	return editor.Rect{X: (w-sel.W*z)/2 + e.pan.X, Y: (h-sel.H*z)/2 + e.pan.Y, W: sel.W * z, H: sel.H * z}, z
}

func (e *shotEditor) setZoom(factor float64) {
	_, z := e.camera(e.viewW, e.viewH)
	e.zoom = max(0.1, min(8, z*factor))
	e.fit = false
}
func (e *shotEditor) undo() {
	if !e.history.Undo(e.doc) {
		return
	}
	e.selected = -1
	e.status = "已撤销"
	e.pngRevision++
	e.statusError = false
}
func (e *shotEditor) redo() {
	if !e.history.Redo(e.doc) {
		return
	}
	e.selected = -1
	e.status = "已重做"
	e.pngRevision++
	e.statusError = false
}
func (e *shotEditor) deleteSelected() {
	if e.selected < 0 || e.selected >= len(e.doc.Marks) {
		return
	}
	e.history.Record(e.doc)
	i := e.selected
	e.doc.Marks = append(e.doc.Marks[:i:i], e.doc.Marks[i+1:]...)
	e.selected = -1
	e.status = "已删除标注"
	e.pngRevision++
	e.statusError = false
}
func (e *shotEditor) sampleHex() string {
	return fmt.Sprintf("#%02X%02X%02X", e.sample.R, e.sample.G, e.sample.B)
}
func (e *shotEditor) sampleAt(p editor.Point) {
	if !e.doc.Selection.Contains(p) {
		return
	}
	x := int(p.X*float64(e.doc.Image.Rect.Dx())/e.doc.Width) + e.doc.Image.Rect.Min.X
	y := int(p.Y*float64(e.doc.Image.Rect.Dy())/e.doc.Height) + e.doc.Image.Rect.Min.Y
	if image.Pt(x, y).In(e.doc.Image.Rect) {
		e.sample = e.doc.Image.RGBAAt(x, y)
	}
}

func (e *shotEditor) input(point editor.Point, held, over bool, z float64) {
	if e.busy {
		return
	}
	if held && !e.dragging {
		e.dragging = true
		e.start = point
		e.last = point
		e.selected = -1
		if !e.doc.Selection.Contains(point) {
			e.panning = true
			return
		}
		switch e.tool {
		case editor.Select:
			for i := len(e.doc.Marks) - 1; i >= 0; i-- {
				r := e.doc.Marks[i].Bounds()
				r.X -= 6 / z
				r.Y -= 6 / z
				r.W += 12 / z
				r.H += 12 / z
				if r.Contains(point) {
					e.selected = i
					e.history.Record(e.doc)
					e.pngRevision++
					break
				}
			}
			e.panning = e.selected < 0
		case editor.Picker:
			e.ink = e.sample
			e.status = "标注颜色已设为 " + e.sampleHex()
		case editor.Eraser:
			for i := len(e.doc.Marks) - 1; i >= 0; i-- {
				r := e.doc.Marks[i].Bounds()
				r.X -= 5
				r.Y -= 5
				r.W += 10
				r.H += 10
				if r.Contains(point) {
					e.selected = i
					e.deleteSelected()
					break
				}
			}
		case editor.Text:
			if e.text != "" {
				e.history.Record(e.doc)
				e.doc.Marks = append(e.doc.Marks, editor.Mark{Tool: editor.Text, A: point, Text: e.text, Color: e.ink})
				e.pngRevision++
			}
		default:
			e.draft = &editor.Mark{Tool: e.tool, A: point, B: point, Color: e.ink, Width: e.width}
			if e.tool == editor.Pencil {
				e.draft.Points = []editor.Point{point}
			}
		}
	}
	if held && e.dragging {
		if e.panning {
			e.pan.X += (point.X - e.last.X) * z
			e.pan.Y += (point.Y - e.last.Y) * z
			// Moving the camera changes the inverse transform; the next
			// pointer position is relative to this same document point.
			return
		}
		if e.tool == editor.Select && e.selected >= 0 {
			e.doc.Marks[e.selected].Move(point.X-e.last.X, point.Y-e.last.Y)
		}
		if e.draft != nil {
			s := e.doc.Selection
			point.X = max(s.X, min(point.X, s.X+s.W))
			point.Y = max(s.Y, min(point.Y, s.Y+s.H))
			e.draft.B = point
			if e.tool == editor.Pencil && math.Hypot(point.X-e.last.X, point.Y-e.last.Y) > 0.5/z {
				e.draft.Points = append(e.draft.Points, point)
			}
		}
		e.last = point
	}
	if !held && e.dragging {
		e.dragging = false
		e.panning = false
		if e.draft != nil && (math.Hypot(e.draft.B.X-e.draft.A.X, e.draft.B.Y-e.draft.A.Y) > 1/z || len(e.draft.Points) > 1) {
			e.history.Record(e.doc)
			if e.tool == editor.Crop {
				e.pngRevision++
				e.doc.Selection = editor.Between(e.draft.A, e.draft.B)
				e.pan = editor.Point{}
				e.fit = true
				e.tool = editor.Select
			} else {
				e.doc.Marks = append(e.doc.Marks, *e.draft)
				e.pngRevision++
			}
		}
		e.draft = nil
		e.draftStroke = strokeCache{}
	}
	_ = over
}

func (e *shotEditor) paintCanvas(p *ui.Painter, r ui.Rect, t *ui.Theme) {
	dest, z := e.camera(float64(r.W), float64(r.H))
	dest.X += float64(r.X)
	dest.Y += float64(r.Y)
	box := uiRect(dest)
	covered := ui.Rect{}
	if e.opaque {
		covered = box
	}
	e.checker.paint(p, r, t.Dark, covered)
	crop := e.doc.CropBounds()
	p.ImageRegion(e.bitmap, ui.Rect{X: float32(crop.Min.X), Y: float32(crop.Min.Y), W: float32(crop.Dx()), H: float32(crop.Dy())}, box, ui.ImageOptions{})
	mapPoint := func(a editor.Point) editor.Point {
		return editor.Point{X: dest.X + (a.X-e.doc.Selection.X)*z, Y: dest.Y + (a.Y-e.doc.Selection.Y)*z}
	}
	paint := func(m editor.Mark) {
		measure := ""
		if m.Tool == editor.Measure {
			sx := float64(e.doc.Image.Rect.Dx()) / e.doc.Width
			sy := float64(e.doc.Image.Rect.Dy()) / e.doc.Height
			measure = fmt.Sprintf("%.0f px", math.Hypot((m.A.X-m.B.X)*sx, (m.A.Y-m.B.Y)*sy))
		}
		m.A, m.B = mapPoint(m.A), mapPoint(m.B)
		paintMarkAt(p, m, z, measure)
	}
	if cap(e.strokes) < len(e.doc.Marks) {
		e.strokes = append(e.strokes, make([]strokeCache, len(e.doc.Marks)-len(e.strokes))...)
	} else {
		if len(e.strokes) > len(e.doc.Marks) {
			clear(e.strokes[len(e.doc.Marks):])
		}
		e.strokes = e.strokes[:len(e.doc.Marks)]
	}
	p.Clip(box, 0, func() {
		for i, m := range e.doc.Marks {
			if m.Tool == editor.Pencil {
				e.paintPencil(p, m, &e.strokes[i], dest, z)
			} else {
				e.strokes[i] = strokeCache{}
				paint(m)
			}
		}
		if e.draft != nil {
			if e.draft.Tool == editor.Crop {
				a, b := mapPoint(e.draft.A), mapPoint(e.draft.B)
				p.Stroke(uiRect(editor.Between(a, b)), t.Accent, 0, 1.5)
			} else if e.draft.Tool == editor.Pencil {
				e.paintPencil(p, *e.draft, &e.draftStroke, dest, z)
			} else {
				paint(*e.draft)
			}
		}
	})
	p.Stroke(box, t.Border, 0, 1)
	if e.selected >= 0 && e.selected < len(e.doc.Marks) {
		bounds := e.doc.Marks[e.selected].Bounds()
		a := mapPoint(editor.Point{X: bounds.X, Y: bounds.Y})
		bounds.X, bounds.Y, bounds.W, bounds.H = a.X, a.Y, bounds.W*z, bounds.H*z
		p.StrokeDashed(uiRect(bounds), t.Accent, 0, 1)
	}
}

const (
	editorToolbarHeight = 64
	editorFooterHeight  = 44
	editorOptionsHeight = 46
)

func (e *shotEditor) optionsVisible() bool {
	return e.more || e.palette || e.styleTool()
}
func (e *shotEditor) styleTool() bool {
	switch e.tool {
	case editor.Arrow, editor.Rectangle, editor.Pencil, editor.Text, editor.Highlight, editor.Measure:
		return true
	}
	return false
}

func toolbarDivider(c *ui.Context) { ui.Box(c).Size(1, 22).Margin(0, 7).Background(c.Theme().Border) }

func (e *shotEditor) toolbar(c *ui.Context) {
	bar := c.TitleBar()
	ui.Row(c.Key("editor-toolbar")).Role(ui.RoleToolbar).Label("截图工具栏").Height(editorToolbarHeight).Padding(0, 16, 0, max(82, bar.Left+12)).Gap(4).AlignItems(ui.Center).Background(chromeBackground(c)).DragWindow().Children(func() {
		if e.iconButton(c, "undo", "撤销", "撤销 ⌘Z", false, e.history.CanUndo() && !e.busy) {
			e.undo()
		}
		if e.iconButton(c, "redo", "重做", "重做 ⇧⌘Z", false, e.history.CanRedo() && !e.busy) {
			e.redo()
		}
		toolbarDivider(c)
		for _, item := range []struct {
			tool             editor.Tool
			icon, label, key string
		}{
			{editor.Select, "cursor", "选择", "V"}, {editor.Crop, "crop", "裁切", "C"}, {editor.Arrow, "arrow", "箭头", "A"},
			{editor.Text, "text", "文字", "T"}, {editor.Measure, "measure", "尺寸标注", "M"}, {editor.Rectangle, "rect", "矩形", "R"},
			{editor.Pencil, "pencil", "画笔", "P"}, {editor.Highlight, "highlight", "高亮", "H"},
		} {
			if e.iconButton(c, item.icon, item.label, item.label+" · "+item.key, e.tool == item.tool, !e.busy) {
				e.selectTool(item.tool)
			}
		}
		if e.iconButton(c, "more", "更多", "遮挡、橡皮、取色与删除", e.more, !e.busy) {
			e.more = !e.more
			e.palette = false
		}
		ui.Spacer(c)
		if e.iconButton(c, "pin", "置顶", "保持编辑窗口置顶", e.pinned) {
			e.pinned = !e.pinned
			if e.onPin != nil {
				e.onPin(e.pinned)
			}
		}
		if e.iconButton(c, "refresh", "重新截图", "重新截图", false, !e.busy) && e.onRetake != nil {
			e.onRetake()
		}
		toolbarDivider(c)
		if e.iconButton(c, "save", "保存", "保存 PNG · ⌘S", false, !e.busy) && e.onExport != nil {
			e.onExport(true)
		}
		ui.Box(c).Width(8)
		label := "复制"
		if e.busy {
			label = "导出中…"
		}
		if ui.PrimaryButton(c.Key("copy-image"), label).HandleInput(e.handleEditCommand).Label("复制").Tooltip("复制图像并关闭 · ⌘C / Return").Height(32).Width(86).Radius(16).Disabled(e.busy).Clicked() && e.onExport != nil {
			e.onExport(false)
		}
	})
}

func (e *shotEditor) footer(c *ui.Context) {
	t := c.Theme()
	ui.Row(c.Key("editor-status")).Height(editorFooterHeight).Padding(0, 16).Gap(8).AlignItems(ui.Center).Background(chromeBackground(c)).Children(func() {
		ink := t.TextMuted
		if e.statusError {
			ink = t.Danger
		}
		message := e.status
		if message == "" {
			message = e.toolHint()
		}
		ui.Text(c, message).FontSize(12).TextColor(ink).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").Tooltip(message)
		sample := ui.Color{R: e.sample.R, G: e.sample.G, B: e.sample.B, A: 255}
		ui.Box(c).Size(14, 14).Radius(4).Background(sample).Border(1, t.Border)
		if ui.Button(c.Key("copy-color"), e.sampleHex()).HandleInput(e.handleEditCommand).Label("复制颜色").Tooltip("复制取样颜色").Height(28).Width(84).Padding(4, 8).FontSize(12).Radius(14).Background(glassSurface(c)).Border(1, glassBorder(c)).Clicked() && e.onCopyText != nil {
			e.copySampleColor()
		}
		ui.Textf(c, "%d × %d px", e.doc.CropBounds().Dx(), e.doc.CropBounds().Dy()).FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, e.pngSizeLabel()).Label("PNG 文件大小").Tooltip("PNG 文件大小，与保存时的编码一致").FontSize(12).TextColor(t.TextMuted)
		toolbarDivider(c)
		if e.iconButton(c, "minus", "缩小", "缩小 · ⌘−", false) {
			e.setZoom(1 / 1.25)
		}
		_, z := e.camera(e.viewW, e.viewH)
		if ui.Button(c.Key("actual-size"), fmt.Sprintf("%.0f%%", z*100)).HandleInput(e.handleEditCommand).Label("实际大小").Tooltip("实际大小 · ⌘0").Width(58).Height(28).Padding(4, 8).FontSize(12).Radius(14).Background(glassSurface(c)).Border(1, glassBorder(c)).Clicked() {
			e.zoom = 1
			e.fit = false
			e.pan = editor.Point{}
		}
		if e.iconButton(c, "plus", "放大", "放大 · ⌘+", false) {
			e.setZoom(1.25)
		}
		if e.iconButton(c, "fit", "适应窗口", "适应窗口", e.fit) {
			e.fit = true
			e.pan = editor.Point{}
		}
	})
}

func (e *shotEditor) optionsBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c.Key("tool-options")).Role(ui.RoleToolbar).Label("标注选项").Height(editorOptionsHeight).Padding(0, 20).Gap(8).AlignItems(ui.Center).Background(glassSurface(c)).Children(func() {
		if e.more {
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
		if e.tool == editor.Text {
			e.textEditing = ui.TextInput(c.Key("editor-text"), &e.text).Label("标注文字").Width(220).Placeholder("输入文字后点击图像放置").Disabled(e.busy).Focused()
		}
		if e.styleTool() || e.palette {
			if ui.Button(c, "标注颜色").HandleInput(e.handleEditCommand).Height(30).Radius(15).Disabled(e.busy).Clicked() {
				e.palette = !e.palette
				e.more = false
			}
			if e.palette {
				for _, item := range []struct {
					name string
					ink  color.RGBA
				}{
					{"红色", color.RGBA{255, 64, 77, 255}}, {"黄色", color.RGBA{255, 194, 40, 255}}, {"绿色", color.RGBA{38, 167, 102, 255}},
					{"蓝色", color.RGBA{45, 119, 237, 255}}, {"紫色", color.RGBA{151, 89, 214, 255}}, {"黑色", color.RGBA{0, 0, 0, 255}}, {"白色", color.RGBA{255, 255, 255, 255}},
				} {
					selected := e.ink == item.ink
					swatch := ui.Button(c.Key(item.name), "").HandleInput(e.handleEditCommand).Label(item.name).Tooltip(item.name).Size(28, 28).Padding(0).Shrink(0).Background(ui.Color{R: item.ink.R, G: item.ink.G, B: item.ink.B, A: 255}).Radius(14).Border(1, t.Border).Selected(selected).Disabled(e.busy)
					if selected {
						swatch.Border(2, t.Accent)
						swatch.Draw(func(p *ui.Painter, r ui.Rect) {
							// Selected supplies accessibility state; retain the swatch color
							// instead of the framework's default accent-colored face.
							p.Fill(r, ui.Color{R: item.ink.R, G: item.ink.G, B: item.ink.B, A: 255}, 14)
							p.Stroke(r, t.Accent, 14, 2)
							ink := ui.RGB(255, 255, 255)
							if item.name == "黄色" || item.name == "白色" {
								ink = ui.RGB(0, 0, 0)
							}
							x, y := r.X+r.W/2, r.Y+r.H/2
							var check ui.Path
							check.MoveTo(x-5, y)
							check.LineTo(x-1, y+4)
							check.LineTo(x+5, y-4)
							p.StrokePath(&check, 1.8, ink)
						})
					}
					if swatch.Clicked() {
						e.ink = item.ink
					}
				}
			}
			if e.tool != editor.Text && e.tool != editor.Highlight && e.styleTool() {
				ui.Text(c, "线宽").FontSize(12).TextColor(t.TextMuted)
				index := 0
				widths := []float64{1, 3, 5, 9}
				for i, w := range widths {
					if e.width == w {
						index = i
					}
				}
				if ui.Segmented(c.Key("stroke-width"), &index, "1", "3", "5", "9").Label("线宽").Width(148).Height(28).Disabled(e.busy).Changed() {
					e.width = widths[index]
				}
			}
			ui.Spacer(c)
			if e.viewW >= 1100 {
				ui.Text(c, "用于新标注").FontSize(12).TextColor(t.TextMuted)
			}
		}
	})
}

func (e *shotEditor) copySampleColor() {
	if e.onCopyText == nil {
		return
	}
	e.onCopyText(e.sampleHex())
	e.statusError = false
	e.status = "已复制颜色 " + e.sampleHex()
}

func (e *shotEditor) handleEditCommand(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputCommand || e.textEditing {
		return false
	}
	switch ev.Text {
	case "copy":
		if !e.busy && e.onExport != nil {
			e.onExport(false)
		}
	case "undo":
		if !e.busy && e.history.CanUndo() {
			e.undo()
		}
	case "redo":
		if !e.busy && e.history.CanRedo() {
			e.redo()
		}
	default:
		return false
	}
	return true
}

func (e *shotEditor) selectTool(tool editor.Tool) {
	e.tool = tool
	e.selected = -1
	e.status = ""
	e.statusError = false
}

func (e *shotEditor) toolHint() string {
	if e.dragging {
		if e.panning {
			return "拖动画布，松开鼠标结束"
		}
		if e.tool == editor.Crop {
			return "松开鼠标完成裁切"
		}
		if e.selected >= 0 {
			return "松开鼠标放置标注"
		}
		return "松开鼠标完成标注"
	}
	switch e.tool {
	case editor.Select:
		if e.selected >= 0 {
			return "拖动移动标注，按 Delete 删除"
		}
		return "点击选择标注，拖动空白处移动画布"
	case editor.Crop:
		return "拖动框选要保留的区域"
	case editor.Arrow:
		return "拖动绘制箭头"
	case editor.Rectangle:
		return "拖动绘制矩形"
	case editor.Pencil:
		return "按住鼠标自由绘制"
	case editor.Highlight:
		return "拖动高亮重点内容"
	case editor.Text:
		return "输入文字后，点击图像放置"
	case editor.Measure:
		return "拖动测量两点距离"
	case editor.Redact:
		return "拖动遮挡敏感内容"
	case editor.Eraser:
		return "点击删除标注"
	case editor.Picker:
		return "点击取样并设为标注颜色"
	}
	return "选择工具开始标注"
}
