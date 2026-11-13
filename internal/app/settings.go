package app

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kSana/internal/capture"
)

func (a *App) panelView(c *ui.Context) {
	prepareGlass(c)
	if !a.shortcutRecorder.recording && (c.Shortcut(0, ui.KeyEscape) || c.Shortcut(ui.Cmd, ui.KeyW)) {
		if a.panel != nil {
			a.panel.Close()
		}
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyS) && a.settingsDirty() && !a.shortcutRecorder.recording {
		a.applySettings()
	}
	t := c.Theme()
	ui.Scroll(c.Key("settings-scroll")).Fill().Padding(22).Gap(14).ScrollbarInsets(6, 4, 6, 0).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, "设置").FontSize(22).Bold()
			ui.Text(c, "kSana").FontSize(13).TextColor(t.TextMuted)
		})
		ui.Column(c).WidthPercent(100).Padding(16).Gap(10).Background(glassSurface(c)).Border(1, glassBorder(c)).Radius(16).Children(func() {
			ui.Text(c, "截图快捷键").FontSize(13).Bold()
			a.shortcutRecorder.view(c, &a.shortcut)
			ui.Text(c, "点击或按 Return 录入组合键；Esc 取消录入。").FontSize(12).TextColor(t.TextMuted)
		})
		ui.Column(c).WidthPercent(100).Padding(16).Gap(10).Background(glassSurface(c)).Border(1, glassBorder(c)).Radius(16).Children(func() {
			ui.Text(c, "保存与录屏").FontSize(13).Bold()
			ui.TextInput(c.Key("directory"), &a.directory).Label("保存目录").WidthPercent(100)
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, "选择文件夹…").Radius(14).Disabled(a.choosingDirectory).Clicked() {
					a.chooseDirectory()
				}
				ui.Spacer(c)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Checkbox(c, &a.recordAudio, "录制系统声音").Tooltip("系统声音会写入 MP4；不采集麦克风。")
				ui.Text(c, "不含麦克风").FontSize(11).TextColor(t.TextMuted).MaxLines(1)
			})
		})
		if a.status != "" {
			ink := t.TextMuted
			if a.settingsError {
				ink = t.Danger
			}
			ui.Text(c, a.status).FontSize(12).TextColor(ink).Selectable()
		}
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			ui.Button(c, "退出").Radius(14).OnClick(mygo.App.Quit)
			if ui.PrimaryButton(c, "保存").Radius(14).Tooltip("保存 · ⌘S").Disabled(!a.settingsDirty() || a.shortcutRecorder.recording || a.choosingDirectory).Clicked() {
				a.applySettings()
			}
		})
	})
}

func (a *App) settingsDirty() bool {
	return strings.TrimSpace(a.shortcut) != a.config.Shortcut ||
		strings.TrimSpace(a.directory) != a.config.Directory ||
		a.recordAudio != a.config.RecordAudio
}

func (a *App) chooseDirectory() {
	if a.choosingDirectory {
		return
	}
	a.choosingDirectory = true
	parent, defaultPath := a.panel, a.directory
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: "选择截图保存位置", ButtonLabel: "选择", DefaultPath: defaultPath, Directory: true, CreateDirectories: true})
		mygo.RunOnMain(func() {
			a.choosingDirectory = false
			if a.quitting {
				return
			}
			if err != nil {
				a.settingsError = true
				a.status = "无法选择文件夹：" + err.Error()
			} else if len(paths) > 0 {
				a.directory = paths[0]
				a.status = "保存位置已更改，点击保存生效。"
				a.settingsError = false
			}
			if a.panel != nil {
				a.panel.Update(func() {})
			}
		})
	}()
}

func (a *App) checkPermissionOnOpen() {
	if a.permissionRequestPending || a.quitting {
		return
	}
	granted := capture.HasPermission()
	log.Printf("屏幕录制权限检查：已允许=%t", granted)
	if granted {
		a.status = "屏幕录制权限已允许"
		return
	}
	a.permissionRequestPending = true
	a.status = "正在申请屏幕录制权限…"
	if a.panel != nil && a.panel.IsVisible() {
		a.permissionPanelDeferred = true
		a.panel.Hide()
	}
	go func() {
		granted := capture.RequestPermission()
		log.Printf("屏幕录制权限申请返回：已允许=%t", granted)
		mygo.RunOnMain(func() {
			a.permissionRequestPending = false
			if a.quitting {
				return
			}
			a.status = "请在系统设置 → 隐私与安全性 → 屏幕与系统音频录制中允许 kSana；系统要求时退出并重新打开应用"
			if granted {
				a.status = "屏幕录制权限已允许，可以开始截图"
			}
			if a.panel != nil {
				a.panel.Update(func() {})
			}
			// A denied request can return while macOS still presents its alert
			// or System Settings. Never activate our window over that UI.
			showPanel := granted && a.permissionPanelDeferred
			a.permissionPanelDeferred = false
			if showPanel {
				a.showPanel()
			}
		})
	}()
}

func (a *App) applySettings() {
	a.settingsError = true
	shortcut := strings.TrimSpace(a.shortcut)
	directory := strings.TrimSpace(a.directory)
	if !filepath.IsAbs(directory) {
		a.status = "保存目录必须是绝对路径"
		return
	}
	if shortcut == "" {
		a.status = "快捷键不能为空"
		return
	}
	changed := shortcut != a.config.Shortcut
	rebind := changed && !mygo.GlobalShortcut.IsRegistered(shortcut)
	if rebind {
		if err := mygo.GlobalShortcut.Register(shortcut, a.start); err != nil {
			a.status = "快捷键不可用：" + err.Error()
			return
		}
	}
	next := settings{Shortcut: shortcut, Directory: directory, RecordAudio: a.recordAudio}
	if err := writeSettings(next); err != nil {
		if rebind {
			mygo.GlobalShortcut.Unregister(shortcut)
		}
		a.status = "设置保存失败：" + err.Error()
		return
	}
	if rebind {
		mygo.GlobalShortcut.Unregister(a.config.Shortcut)
	}
	a.config = next
	a.status = "设置已保存"
	a.settingsError = false
	a.setRecordingTooltip()
}

func writeSettings(s settings) error {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".settings-*.json")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if _, err = temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	if err = os.Rename(name, filepath.Join(dir, "settings.json")); err != nil {
		return fmt.Errorf("保存配置：%w", err)
	}
	return nil
}
