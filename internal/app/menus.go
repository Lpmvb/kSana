package app

import (
	"github.com/egoist/mygo"
	"kSana/internal/capture"
	"kSana/internal/editor"
)

// Keep annotation commands separate from the standard Edit menu so text
// fields retain the system's copy/paste and undo behavior.
func (a *App) installApplicationMenu() {
	a.menuItems = make(map[string]*mygo.MenuItem)
	a.recordingMenuItems = make(map[string]*mygo.MenuItem)
	recordingCommand := func(id, label, tooltip string, fn func()) *mygo.MenuItem {
		item := &mygo.MenuItem{ID: id, Label: label, ToolTip: tooltip, Disabled: !capture.RecordingSupported(), Click: func(*mygo.MenuItem, *mygo.Window) { fn() }}
		a.recordingMenuItems[id] = item
		return item
	}
	command := func(id, label, key string, fn func(*shotEditor)) *mygo.MenuItem {
		item := &mygo.MenuItem{ID: id, Label: label, Accelerator: key, Disabled: true, Click: func(_ *mygo.MenuItem, w *mygo.Window) {
			e := a.editor
			if e == nil || e.win != w || e.busy {
				return
			}
			e.win.Update(func() {
				fn(e)
				e.relayout()
				e.publish()
			})
		}}
		a.menuItems[id] = item
		return item
	}
	annotations := []*mygo.MenuItem{
		command("undo-annotation", "撤销标注", "", func(e *shotEditor) { e.undo() }),
		command("redo-annotation", "重做标注", "", func(e *shotEditor) { e.redo() }),
		command("delete-annotation", "删除选中标注", "", func(e *shotEditor) { e.deleteSelected() }), mygo.Separator(),
	}
	for _, entry := range []struct {
		id, label string
		tool      editor.Tool
	}{
		{"select", "选择", editor.Select}, {"crop", "裁切", editor.Crop}, {"arrow", "箭头", editor.Arrow}, {"text", "文字", editor.Text},
		{"measure", "尺寸标注", editor.Measure}, {"rectangle", "矩形", editor.Rectangle}, {"pencil", "画笔", editor.Pencil}, {"highlight", "高亮", editor.Highlight},
		{"redact", "遮挡", editor.Redact}, {"eraser", "橡皮", editor.Eraser}, {"picker", "取色", editor.Picker},
	} {
		annotations = append(annotations, command(entry.id, entry.label, "", func(e *shotEditor) { e.selectTool(entry.tool) }))
	}
	annotations = append(annotations, mygo.Separator(), command("palette", "标注颜色…", "CmdOrCtrl+Shift+C", func(e *shotEditor) { e.palette = !e.palette; e.more = false }))
	a.appMenu = mygo.NewMenu([]*mygo.MenuItem{
		{Label: "kSana", Submenu: []*mygo.MenuItem{
			{Label: "设置…", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.showPanel() }}, mygo.Separator(),
			{Role: mygo.RoleServices}, mygo.Separator(), {Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide}, mygo.Separator(), {Role: mygo.RoleQuit},
		}},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "开始截图", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) { a.start() }},
			{Label: "截取窗口", Click: func(*mygo.MenuItem, *mygo.Window) { a.startWindow() }},
			mygo.Separator(),
			recordingCommand("record-full", "录制全屏", "录制鼠标所在显示器，先倒计时 3 秒", a.startFullRecording),
			recordingCommand("record-region", "录制区域…", "拖动选择要录制的屏幕区域", a.startRegionRecording),
			recordingCommand("stop-recording", "停止录屏", "停止并保存当前录像", a.stopRecording),
			mygo.Separator(),
			command("save-image", "保存图像", "CmdOrCtrl+S", func(e *shotEditor) { e.onExport(true) }),
			command("copy-image", "复制图像并关闭", "", func(e *shotEditor) { e.onExport(false) }),
			mygo.Separator(), {Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "标注", Submenu: annotations},
		{Label: "显示", Submenu: []*mygo.MenuItem{
			command("zoom-in", "放大", "CmdOrCtrl+=", func(e *shotEditor) { e.setZoom(1.25) }),
			command("zoom-out", "缩小", "CmdOrCtrl+-", func(e *shotEditor) { e.setZoom(1 / 1.25) }),
			command("actual-size", "实际大小", "CmdOrCtrl+0", func(e *shotEditor) { e.zoom = 1; e.fit = false; e.pan = editor.Point{} }),
			command("fit", "适应窗口", "", func(e *shotEditor) { e.fit = true; e.pan = editor.Point{} }),
			mygo.Separator(), command("pin", "切换窗口置顶", "", func(e *shotEditor) { e.pinned = !e.pinned; e.onPin(e.pinned) }),
		}},
		{Role: mygo.RoleWindowMenu},
	})
	mygo.App.SetMenu(a.appMenu)
}

func (a *App) syncApplicationMenu() {
	e := a.editor
	active := e != nil && e.win == mygo.FocusedWindow() && !e.busy
	for id, item := range a.menuItems {
		enabled := active
		if enabled {
			switch id {
			case "undo-annotation":
				enabled = e.history.CanUndo()
			case "redo-annotation":
				enabled = e.history.CanRedo()
			case "delete-annotation":
				enabled = e.selected >= 0
			}
		}
		if item.Disabled == enabled {
			item.SetEnabled(enabled)
		}
	}
	a.syncRecordingMenu()
}

func (a *App) syncRecordingMenu() {
	if a.recordingMenuItems == nil {
		return
	}
	supported := capture.RecordingSupported()
	active := a.recording != nil
	for _, id := range []string{"record-full", "record-region"} {
		if item := a.recordingMenuItems[id]; item != nil {
			item.SetEnabled(!active && supported)
		}
	}
	if item := a.recordingMenuItems["stop-recording"]; item != nil {
		item.SetEnabled(active)
	}
}

func (a *App) trayMenu() *mygo.Menu {
	supported := capture.RecordingSupported()
	active := a.recording != nil
	full := "录制全屏"
	region := "录制区域…"
	stop := "停止录屏"
	if !supported {
		full = "录制全屏（需 macOS 15）"
		region = "录制区域…（需 macOS 15）"
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "开始截图", Click: func(*mygo.MenuItem, *mygo.Window) { a.start() }},
		{Label: "截取窗口", Click: func(*mygo.MenuItem, *mygo.Window) { a.startWindow() }},
		mygo.Separator(),
		{Label: full, Disabled: active || !supported, Click: func(*mygo.MenuItem, *mygo.Window) { a.startFullRecording() }},
		{Label: region, Disabled: active || !supported, Click: func(*mygo.MenuItem, *mygo.Window) { a.startRegionRecording() }},
		{Label: stop, Disabled: !active, Click: func(*mygo.MenuItem, *mygo.Window) { a.stopRecording() }},
		mygo.Separator(),
		{Label: "设置…", Click: func(*mygo.MenuItem, *mygo.Window) { a.showPanel() }},
		mygo.Separator(), {Role: mygo.RoleQuit},
	})
}
