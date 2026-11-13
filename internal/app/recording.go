package app

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"kSana/internal/capture"
	"kSana/internal/editor"
)

const recordingCountdown = 3 * time.Second

type recordingPhase int

const (
	recorderIdle recordingPhase = iota
	recorderCounting
	recorderStarting
	recorderRecording
	recorderSaving
	recorderFailed
)

func (p recordingPhase) String() string {
	switch p {
	case recorderCounting:
		return "counting"
	case recorderStarting:
		return "starting"
	case recorderRecording:
		return "recording"
	case recorderSaving:
		return "saving"
	case recorderFailed:
		return "failed"
	default:
		return "idle"
	}
}

type recordingSession struct {
	phase         recordingPhase
	target        capture.RecordingTarget
	display       mygo.Display
	scale         float64
	recorder      *capture.Recorder
	hud           *recordingHUD
	tempPath      string
	finalPath     string
	info          capture.RecordingInfo
	startedAt     time.Time
	countdownEnd  time.Time
	message       string
	stopRequested bool
	cancelMonitor context.CancelFunc
	countdown     *time.Timer
	token         uint64
	usageStart    processUsage
}

type processUsage struct {
	user, system time.Duration
	maxRSS       int64
}

func processUsageNow() processUsage {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return processUsage{}
	}
	return processUsage{
		user:   time.Duration(usage.Utime.Sec)*time.Second + time.Duration(usage.Utime.Usec)*time.Microsecond,
		system: time.Duration(usage.Stime.Sec)*time.Second + time.Duration(usage.Stime.Usec)*time.Microsecond,
		maxRSS: usage.Maxrss,
	}
}

func (u processUsage) since(start processUsage) processUsage {
	return processUsage{user: u.user - start.user, system: u.system - start.system, maxRSS: u.maxRSS}
}

func (a *App) recordingAvailable() bool {
	if a.quitting || a.recording != nil || a.exporting || a.permissionRequestPending {
		return false
	}
	if a.gate.Active() || len(a.overlays) > 0 {
		a.status = "请先完成当前截图"
		return false
	}
	if !capture.RecordingSupported() {
		a.status = "录屏需要 macOS 15 或更高版本；截图功能仍可使用"
		return false
	}
	if !capture.HasPermission() {
		a.status = "需要屏幕录制权限：请在系统设置 → 隐私与安全性 → 屏幕与系统音频录制中允许 kSana"
		return false
	}
	return true
}

func (a *App) startFullRecording() {
	if !a.recordingAvailable() {
		if a.panel != nil {
			a.panel.Update(func() {})
		}
		return
	}
	display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	target := capture.RecordingTarget{DisplayID: uint32(display.ID)}
	a.startRecordingSession(target, display, recordingCountdown)
}

func (a *App) startRegionRecording() {
	if !a.recordingAvailable() {
		if a.panel != nil {
			a.panel.Update(func() {})
		}
		return
	}
	a.beginCapture(captureRecord)
}

// recordRegion is the overlay callback. The overlay is still on screen while
// it runs, so close it before asking ScreenCaptureKit to start.
func (a *App) recordRegion(o *overlay, selection editor.Rect) {
	if a.recording != nil || a.exporting || a.quitting {
		return
	}
	display, ok := a.displayByID(o.displayID)
	if !ok {
		a.stop()
		a.status = "目标显示器已断开，请重新选择"
		return
	}
	target, ok := recordingTarget(display, selection)
	if !ok {
		return
	}
	a.stop()
	a.startRecordingSession(target, display, 0)
}

func (a *App) displayByID(id int64) (mygo.Display, bool) {
	for _, display := range mygo.Screen.Displays() {
		if display.ID == id {
			return display, true
		}
	}
	return mygo.Display{}, false
}

// recordingTarget clamps a point selection to the display and requires a
// usable area. It returns false for an empty selection.
func recordingTarget(display mygo.Display, selection editor.Rect) (capture.RecordingTarget, bool) {
	x, y := selection.X, selection.Y
	w, h := selection.W, selection.H
	if w < 0 {
		x, w = x+w, -w
	}
	if h < 0 {
		y, h = y+h, -h
	}
	x = math.Max(0, math.Min(x, float64(display.Bounds.Width)))
	y = math.Max(0, math.Min(y, float64(display.Bounds.Height)))
	w = math.Min(w, float64(display.Bounds.Width)-x)
	h = math.Min(h, float64(display.Bounds.Height)-y)
	if w < 8 || h < 8 {
		return capture.RecordingTarget{}, false
	}
	return capture.RecordingTarget{DisplayID: uint32(display.ID), X: x, Y: y, Width: w, Height: h}, true
}

func evenPixel(points, scale float64) int {
	if scale <= 0 {
		scale = 1
	}
	pixels := int(math.Round(points * scale))
	if pixels < 2 {
		pixels = 2
	}
	return pixels &^ 1
}

func recordingPaths(directory string, now time.Time) (final, temp string, err error) {
	directory = strings.TrimSpace(directory)
	if directory == "" {
		return "", "", fmt.Errorf("保存目录为空，请先在设置中选择目录")
	}
	if err = os.MkdirAll(directory, 0755); err != nil {
		return "", "", fmt.Errorf("创建保存目录：%w", err)
	}
	stamp := now.Format("20060102-150405.000000000")
	final = filepath.Join(directory, "kSana-"+stamp+".mp4")
	temp = filepath.Join(directory, ".kSana-"+stamp+".part.mp4")
	return final, temp, nil
}

func (a *App) startRecordingSession(target capture.RecordingTarget, display mygo.Display, countdown time.Duration) {
	if a.recording != nil {
		return
	}
	a.recordingToken++
	session := &recordingSession{
		phase:   recorderStarting,
		target:  target,
		display: display,
		scale:   display.ScaleFactor,
		token:   a.recordingToken,
	}
	if countdown > 0 {
		session.phase = recorderCounting
		session.countdownEnd = time.Now().Add(countdown)
	}
	a.recording = session
	if a.panel != nil {
		a.panel.Hide()
	}
	session.hud = newRecordingHUD(display, a.stopRecording, a.dismissRecording)
	session.hud.phase = session.phase
	session.hud.countdownEnd = session.countdownEnd
	session.hud.show()
	a.syncApplicationMenu()
	a.setRecordingTooltip()
	if countdown > 0 {
		session.countdown = time.AfterFunc(countdown, func() {
			mygo.RunOnMain(func() { a.finishRecordingCountdown(session) })
		})
		log.Printf("recording countdown: display=%d seconds=%.0f", display.ID, countdown.Seconds())
		return
	}
	a.beginNativeRecording(session)
}

func (a *App) finishRecordingCountdown(session *recordingSession) {
	if a.recording != session || session.phase != recorderCounting || a.quitting {
		return
	}
	session.phase = recorderStarting
	session.hud.phase = recorderStarting
	session.hud.message = ""
	session.hud.update()
	a.beginNativeRecording(session)
}

func (a *App) recordingOutputPaths(now time.Time) (final, temp string, err error) {
	output := strings.TrimSpace(a.opts.RecordOutput)
	if output == "" {
		return recordingPaths(a.config.Directory, now)
	}
	if !strings.HasSuffix(strings.ToLower(output), ".mp4") {
		output += ".mp4"
	}
	if err = os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return "", "", fmt.Errorf("创建保存目录：%w", err)
	}
	temp = strings.TrimSuffix(output, filepath.Ext(output)) + ".part.mp4"
	return output, temp, nil
}

func (a *App) beginNativeRecording(session *recordingSession) {
	final, temp, err := a.recordingOutputPaths(time.Now())
	if err != nil {
		a.failRecordingStart(session, err)
		return
	}
	session.finalPath, session.tempPath = final, temp
	options := capture.RecordingOptions{
		Target:     session.target,
		Audio:      a.config.RecordAudio,
		ShowCursor: true,
		ShowClicks: true,
	}
	token := session.token
	go func() {
		recorder, info, err := capture.StartRecording(options, temp)
		mygo.RunOnMain(func() {
			a.recordingStarted(session, token, recorder, info, err)
		})
	}()
}

func (a *App) recordingStarted(session *recordingSession, token uint64, recorder *capture.Recorder, info capture.RecordingInfo, err error) {
	if a.recording != session || session.token != token || a.quitting {
		if recorder != nil {
			go func() {
				_, _ = recorder.Stop()
				recorder.Free()
			}()
		}
		if session.tempPath != "" {
			_ = os.Remove(session.tempPath)
		}
		return
	}
	if err != nil {
		a.failRecordingStart(session, err)
		return
	}
	session.recorder = recorder
	session.info = info
	session.phase = recorderRecording
	session.startedAt = time.Now()
	session.usageStart = processUsageNow()
	session.hud.phase = recorderRecording
	session.hud.started = session.startedAt
	session.hud.update()
	a.status = fmt.Sprintf("正在录屏：%d × %d，30 fps%s", info.Width, info.Height, audioSuffix(info.HasAudio))
	a.setRecordingTooltip()
	a.syncApplicationMenu()
	log.Printf("RECORDING START: %dx%d audio=%t", info.Width, info.Height, info.HasAudio)
	if session.stopRequested {
		a.saveRecording(session, false)
		return
	}
	a.monitorRecording(session)
	if a.opts.RecordSeconds > 0 {
		time.AfterFunc(time.Duration(a.opts.RecordSeconds)*time.Second, func() {
			mygo.RunOnMain(func() {
				if a.recording == session {
					a.stopRecording()
				}
			})
		})
	}
}

func (a *App) monitorRecording(session *recordingSession) {
	if session.recorder == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	session.cancelMonitor = cancel
	recorder := session.recorder
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				state, message := recorder.Status()
				if state == 0 {
					continue
				}
				if message == "" {
					message = "录制流已提前结束"
				}
				mygo.RunOnMain(func() { a.recordingInterrupted(session, message) })
				return
			}
		}
	}()
}

func (a *App) recordingInterrupted(session *recordingSession, message string) {
	if a.recording != session || session.phase != recorderRecording {
		return
	}
	session.message = message
	a.saveRecording(session, true)
}

func (a *App) saveRecording(session *recordingSession, interrupted bool) {
	if a.recording != session {
		return
	}
	switch session.phase {
	case recorderCounting:
		if session.countdown != nil {
			session.countdown.Stop()
		}
		a.dismissRecording()
		return
	case recorderStarting:
		session.stopRequested = true
		session.message = "正在停止录屏…"
		session.hud.message = session.message
		session.hud.update()
		return
	case recorderRecording:
		// Continue below.
	case recorderFailed:
		a.dismissRecording()
		return
	default:
		return
	}
	session.phase = recorderSaving
	if session.cancelMonitor != nil {
		session.cancelMonitor()
		session.cancelMonitor = nil
	}
	if interrupted && session.message == "" {
		session.message = "录制被中断"
	}
	session.hud.phase = recorderSaving
	session.hud.update()
	a.setRecordingTooltip()
	a.syncApplicationMenu()
	recorder := session.recorder
	go func() {
		info, err := recorder.Stop()
		mygo.RunOnMain(func() { a.recordingStopped(session, info, err, interrupted) })
	}()
}

func (a *App) recordingStopped(session *recordingSession, info capture.RecordingInfo, stopErr error, interrupted bool) {
	if a.recording != session {
		// Quit finalizes synchronously; do not free a recorder another path
		// may still be using. The process is exiting in that case.
		return
	}
	if session.recorder != nil {
		session.recorder.Free()
		session.recorder = nil
	}
	if info.Duration > 0 {
		session.info = info
	}

	saved := false
	partial := false
	message := ""
	if interrupted {
		message = session.message
		if message == "" {
			message = "录制被中断"
		}
	}
	if stopErr == nil {
		if err := os.Rename(session.tempPath, session.finalPath); err != nil {
			message = "保存录像失败：" + err.Error()
		} else {
			saved = true
		}
	} else {
		// A stream can fail or a stop can time out after a playable file was
		// already written. Keep only a probe-able, non-empty partial file.
		if message == "" {
			message = stopErr.Error()
		}
		if a.keepPartialRecording(session) {
			if err := os.Rename(session.tempPath, session.finalPath); err == nil {
				saved = true
				partial = true
			} else {
				message = "保存已录部分失败：" + err.Error()
			}
		}
	}

	usage := processUsageNow().since(session.usageStart)
	if a.quitting {
		session.hud.close()
		a.recording = nil
		return
	}
	if saved {
		title, body := "录屏已保存", filepath.Base(session.finalPath)
		switch {
		case partial:
			title = "录制已中断，已保存已录部分"
			body = message + " · " + body
			a.status = title + "：" + message + "：" + session.finalPath
		case interrupted:
			title = "录制已中断"
			body = message + " · " + body
			a.status = title + "：" + session.finalPath
		default:
			a.status = "录屏已保存：" + session.finalPath
		}
		a.notifyRecording(title, body, session.finalPath)
		log.Printf("RECORDING SAVED: duration=%s size=%d dims=%dx%d audio=%t partial=%t cpu_user=%s cpu_sys=%s maxrss=%d",
			info.Duration.Round(time.Millisecond), info.FileSize, info.Width, info.Height, info.HasAudio, partial,
			usage.user.Round(time.Millisecond), usage.system.Round(time.Millisecond), usage.maxRSS)
		session.hud.close()
		a.recording = nil
		a.syncApplicationMenu()
		a.setRecordingTooltip()
		return
	}
	if message == "" {
		message = "录屏没有生成可播放文件"
	}
	a.recordingFailed(session, message)
}

// keepPartialRecording is deliberately stricter than "file exists": a
// half-written MP4 can parse but have no decodable video.
func (a *App) keepPartialRecording(session *recordingSession) bool {
	if session.tempPath == "" {
		return false
	}
	probe, err := capture.ProbeVideo(session.tempPath)
	if err != nil || probe.FileSize < 1024 || probe.Duration < 300*time.Millisecond {
		_ = os.Remove(session.tempPath)
		return false
	}
	if probe.Width <= 0 || probe.Height <= 0 {
		_ = os.Remove(session.tempPath)
		return false
	}
	at := probe.Duration / 2
	if at < 0 {
		at = 0
	}
	if _, err := capture.SampleVideoPixel(session.tempPath, at, probe.Width/2, probe.Height/2); err != nil {
		_ = os.Remove(session.tempPath)
		return false
	}
	return true
}

func (a *App) failRecordingStart(session *recordingSession, err error) {
	if session.tempPath != "" {
		_ = os.Remove(session.tempPath)
	}
	if session.countdown != nil {
		session.countdown.Stop()
	}
	message := err.Error()
	session.phase = recorderFailed
	session.message = message
	if session.hud != nil {
		session.hud.phase = recorderFailed
		session.hud.message = message
		session.hud.update()
	}
	a.status = "录屏未开始：" + message
	a.setRecordingTooltip()
	a.syncApplicationMenu()
	log.Print("RECORDING START FAILED: ", message)
	a.notifyRecording("录屏未开始", message, "")
}

func (a *App) recordingFailed(session *recordingSession, message string) {
	session.phase = recorderFailed
	session.message = message
	if session.hud != nil {
		session.hud.phase = recorderFailed
		session.hud.message = message
		session.hud.update()
	}
	a.status = "录屏保存失败：" + message
	a.setRecordingTooltip()
	a.syncApplicationMenu()
	log.Print("RECORDING FAILED: ", message)
	a.notifyRecording("录屏未保存", message, "")
}

func (a *App) stopRecording() {
	session := a.recording
	if session == nil {
		return
	}
	if session.phase == recorderFailed {
		a.dismissRecording()
		return
	}
	a.saveRecording(session, false)
}

func (a *App) dismissRecording() {
	session := a.recording
	if session == nil {
		return
	}
	if session.countdown != nil {
		session.countdown.Stop()
		session.countdown = nil
	}
	if session.cancelMonitor != nil {
		session.cancelMonitor()
		session.cancelMonitor = nil
	}
	if session.recorder != nil {
		session.recorder.Free()
		session.recorder = nil
	}
	if session.hud != nil {
		session.hud.close()
		session.hud = nil
	}
	a.recording = nil
	a.status = "已取消录屏"
	a.syncApplicationMenu()
	a.setRecordingTooltip()
}

// stopRecordingNow is used from OnBeforeQuit, where there is no later main
// loop turn to finish an asynchronous stop. It waits for the native stop, but
// leaves the recorder allocated because the process is about to exit.
func (a *App) stopRecordingNow() {
	session := a.recording
	if session == nil {
		return
	}
	if session.countdown != nil {
		session.countdown.Stop()
	}
	if session.cancelMonitor != nil {
		session.cancelMonitor()
	}
	if session.recorder == nil {
		session.hud.close()
		a.recording = nil
		return
	}
	info, err := session.recorder.Stop()
	if err == nil {
		if renameErr := os.Rename(session.tempPath, session.finalPath); renameErr == nil {
			log.Printf("RECORDING SAVED ON QUIT: duration=%s size=%d", info.Duration.Round(time.Millisecond), info.FileSize)
		} else {
			log.Print("RECORDING SAVE ON QUIT FAILED: ", renameErr)
		}
	} else {
		log.Print("RECORDING STOP ON QUIT FAILED: ", err)
		if a.keepPartialRecording(session) {
			if renameErr := os.Rename(session.tempPath, session.finalPath); renameErr == nil {
				log.Printf("RECORDING SAVED PARTIAL ON QUIT: duration=%s size=%d", info.Duration.Round(time.Millisecond), info.FileSize)
			} else {
				log.Print("RECORDING SAVE PARTIAL ON QUIT FAILED: ", renameErr)
			}
		}
	}
	session.hud.close()
	a.recording = nil
}

func (a *App) displaysChanged() {
	if a.recording != nil {
		a.recording.message = "显示器已变化，录制已停止"
		a.saveRecording(a.recording, true)
	}
	a.stop()
}

func (a *App) setRecordingTooltip() {
	if a.tray == nil {
		return
	}
	switch {
	case a.recording == nil:
		a.tray.SetToolTip("kSana · " + a.config.Shortcut)
	case a.recording.phase == recorderCounting:
		a.tray.SetToolTip("kSana · 3 秒后开始录屏，点击图标取消")
	case a.recording.phase == recorderRecording:
		a.tray.SetToolTip("kSana · 正在录屏，点击图标停止")
	case a.recording.phase == recorderSaving:
		a.tray.SetToolTip("kSana · 正在保存录屏")
	case a.recording.phase == recorderFailed:
		a.tray.SetToolTip("kSana · 录屏未保存")
	}
}

func audioSuffix(audio bool) string {
	if audio {
		return "，含系统声音"
	}
	return ""
}

func (a *App) notifyRecording(title, body, path string) {
	if a.quitting || !mygo.NotificationsSupported() {
		return
	}
	notification := mygo.NewNotification(mygo.NotificationOptions{
		Title:  title,
		Body:   body,
		Group:  "recording",
		Silent: true,
	})
	if path != "" {
		notification.OnClick(func() { mygo.Shell.ShowItemInFolder(path) })
	}
	go func() {
		if err := notification.Show(); err != nil {
			log.Printf("notification: %v", err)
		}
	}()
}
