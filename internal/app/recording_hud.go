package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kSana/internal/capture"
)

const (
	recordingHUDWidth  = 280
	recordingHUDHeight = 68
)

// recordingHUD is the small floating control shown while a recording is
// counting down, running, saving, or has failed. It is a panel so it stays
// above full-screen apps, and it is excluded from the recording by the
// native content filter.
type recordingHUD struct {
	win          *mygo.Window
	phase        recordingPhase
	started      time.Time
	countdownEnd time.Time
	message      string
	onStop       func()
	onClose      func()
}

func newRecordingHUD(display mygo.Display, onStop, onClose func()) *recordingHUD {
	h := &recordingHUD{phase: recorderStarting, onStop: onStop, onClose: onClose}
	area := display.WorkArea
	if area.Width <= 0 || area.Height <= 0 {
		area = display.Bounds
	}
	x := area.X + area.Width - recordingHUDWidth - 16
	y := area.Y + 12
	h.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "kSana 录屏", X: x, Y: y, Width: recordingHUDWidth, Height: recordingHUDHeight,
		Hidden: true, Panel: true, Frameless: true, Transparent: true, AlwaysOnTop: true, CornerRadius: 16,
		DisableResize: true, DisableMove: true, DisableMinimize: true, DisableMaximize: true,
		DisableClose: true, DisableFullScreen: true, DisableShadow: true, Content: ui.View(h.view),
	})
	capture.ConfigurePrivateWindow(h.win.NativeHandle())
	return h
}

func (h *recordingHUD) show() {
	if h == nil || h.win == nil {
		return
	}
	h.win.ShowInactive()
	h.win.Update(func() {})
}

func (h *recordingHUD) close() {
	if h == nil || h.win == nil {
		return
	}
	h.win.Close()
	h.win = nil
}

func (h *recordingHUD) update() {
	if h == nil || h.win == nil {
		return
	}
	h.win.Update(func() {})
}

func (h *recordingHUD) view(c *ui.Context) {
	if h == nil {
		return
	}
	now := c.Now()
	if h.phase == recorderCounting || h.phase == recorderRecording {
		c.After(time.Second)
	}
	dark := ui.RGBA(24, 28, 37, 0.96)
	border := ui.RGBA(255, 255, 255, 0.14)
	text := ui.RGBA(245, 246, 248, 1)
	muted := ui.RGBA(185, 192, 206, 1)
	red := ui.RGBA(255, 64, 77, 1)
	ui.Row(c).Width(recordingHUDWidth).Height(recordingHUDHeight).Padding(11, 14).Gap(12).AlignItems(ui.Center).
		Background(dark).Border(1, border).Radius(16).Label("录屏控制条").Children(func() {
		switch h.phase {
		case recorderCounting:
			remaining := int(math.Ceil(h.countdownEnd.Sub(now).Seconds()))
			if remaining < 1 {
				remaining = 1
			}
			ui.Text(c, fmt.Sprintf("%d", remaining)).FontSize(26).Bold().TextColor(text).Width(28)
			ui.Column(c).Width(130).Gap(2).Children(func() {
				ui.Text(c, "秒后开始录屏").FontSize(13).Bold().TextColor(text).MaxLines(1)
				ui.Text(c, "切换到要演示的内容").FontSize(11).TextColor(muted).MaxLines(1)
			})
			if ui.Button(c, "取消").Background(ui.RGBA(255, 255, 255, 0.10)).TextColor(text).
				Radius(10).Height(30).Clicked() && h.onStop != nil {
				h.onStop()
			}
		case recorderStarting:
			ui.Box(c).Width(10).Height(10).Radius(5).Background(muted)
			title, detail := "正在开始录屏…", "准备屏幕采集"
			if h.message != "" {
				title, detail = h.message, "完成后会停止并保存"
			}
			ui.Column(c).Width(150).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(13).Bold().TextColor(text).MaxLines(1)
				ui.Text(c, detail).FontSize(11).TextColor(muted).MaxLines(1)
			})
			if h.message == "" {
				if ui.Button(c, "取消").Background(ui.RGBA(255, 255, 255, 0.10)).TextColor(text).
					Radius(10).Height(30).Clicked() && h.onStop != nil {
					h.onStop()
				}
			} else {
				ui.Button(c, "停止中…").Disabled(true).Radius(10).Height(30)
			}
		case recorderRecording:
			ui.Box(c).Width(10).Height(10).Radius(5).Background(red)
			ui.Column(c).Width(160).Gap(2).Children(func() {
				ui.Text(c, formatElapsed(now.Sub(h.started))).FontSize(17).Bold().TextColor(text).MaxLines(1)
				ui.Text(c, "正在录制 · 点击停止并保存").FontSize(11).TextColor(muted).MaxLines(1)
			})
			if ui.Button(c, "停止").Background(red).TextColor(ui.RGBA(255, 255, 255, 1)).
				Radius(10).Height(30).Clicked() && h.onStop != nil {
				h.onStop()
			}
		case recorderSaving:
			ui.Box(c).Width(10).Height(10).Radius(5).Background(muted)
			ui.Column(c).Width(160).Gap(2).Children(func() {
				ui.Text(c, "正在保存…").FontSize(13).Bold().TextColor(text).MaxLines(1)
				ui.Text(c, "正在完成 MP4 写入").FontSize(11).TextColor(muted).MaxLines(1)
			})
			ui.Button(c, "停止").Disabled(true).Radius(10).Height(30)
		case recorderFailed:
			ui.Box(c).Width(10).Height(10).Radius(5).Background(red)
			ui.Column(c).Width(160).Gap(2).Children(func() {
				ui.Text(c, "录屏未保存").FontSize(13).Bold().TextColor(text).MaxLines(1)
				message := h.message
				if message == "" {
					message = "请重试"
				}
				ui.Text(c, message).FontSize(11).TextColor(ui.RGBA(255, 150, 158, 1)).MaxLines(2).Ellipsis("…").Tooltip(message)
			})
			if ui.Button(c, "关闭").Background(ui.RGBA(255, 255, 255, 0.10)).TextColor(text).
				Radius(10).Height(30).Clicked() && h.onClose != nil {
				h.onClose()
			}
		}
	})
}

func formatElapsed(d time.Duration) string {
	seconds := int(d / time.Second)
	if seconds < 0 {
		seconds = 0
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}
