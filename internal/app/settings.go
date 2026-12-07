package app

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kSana/internal/capture"
)

func (a *App) refreshSettings() {
	if a.uiRev == nil {
		return
	}
	a.uiRev.Update(func(n int) int { return n + 1 })
}

func (a *App) panelView() {
	prepareGlass()
	a.uiRev = ui.NewSignal(0)
	a.dirSig = ui.NewSignal(a.directory)
	ui.Watch(a.dirSig.Get, func(v, _ string) { a.directory = v })
	a.audioSig = ui.NewSignal(a.recordAudio)
	ui.Watch(a.audioSig.Get, func(v, _ bool) { a.recordAudio = v; a.refreshSettings() })
	closePanel := func() {
		if a.shortcutRecorder.recording || a.panel == nil {
			return
		}
		a.panel.Close()
	}
	ui.Shortcut(0, ui.KeyEscape, closePanel)
	ui.Shortcut(ui.Cmd, ui.KeyW, closePanel)
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if !a.shortcutRecorder.recording && a.settingsDirty() {
			a.applySettings()
		}
	})

	card := func() []style.Attr {
		return []style.Attr{
			style.Width(style.Percent(100)), style.Padding(16), style.Gap(10), style.Radius(16),
			style.Background(func() style.Color { return glassSurface() }),
			style.BorderWidth(1), style.BorderColor(func() style.Color { return glassBorder() }),
		}
	}
	ui.ScrollView().Key("settings-scroll").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(22), style.Gap(14)).ScrollbarInsets(style.Pad(6, 4, 6, 0)).Children(func() {
		ui.Column().Style(style.Gap(4)).Children(func() {
			ui.Text("设置").Style(style.FontSize(22), style.FontWeight(style.Bold))
			ui.Text("kSana").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		})
		ui.Column().Style(card()...).Children(func() {
			ui.Text("截图快捷键").Style(style.FontSize(13), style.FontWeight(style.Bold))
			a.shortcutRecorder.view(&a.shortcut)
			ui.Text("点击或按 Return 录入组合键；Esc 取消录入。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
		ui.Column().Style(card()...).Children(func() {
			ui.Text("保存与录屏").Style(style.FontSize(13), style.FontWeight(style.Bold))
			ui.TextInput(a.dirSig).Key("directory").Label("保存目录").Style(style.Width(style.Percent(100)))
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Button("选择文件夹…").Style(style.Radius(14)).Disabled(func() bool {
					a.uiRev.Get()
					return a.choosingDirectory
				}).OnClick(func() {
					a.chooseDirectory()
				})
				ui.Spacer()
			})
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Checkbox(a.audioSig, "录制系统声音").Tooltip("系统声音会写入 MP4；不采集麦克风。")
				ui.Text("不含麦克风").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.MaxLines(1))
			})
		})
		ui.Show(func() bool { a.uiRev.Get(); return a.status != "" }, func() {
			ui.Text(func() string { a.uiRev.Get(); return a.status }).Style(style.FontSize(12), style.TextColor(func() style.Color {
				a.uiRev.Get()
				if a.settingsError {
					return style.Palette.Danger
				}
				return style.Palette.TextMuted
			})).Selectable()
		})
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Spacer()
			ui.Button("退出").Style(style.Radius(14), style.Height(32)).OnClick(mygo.App.Quit)
			ui.PrimaryButton("保存").Style(style.Radius(14), style.Height(32)).Tooltip("保存 · ⌘S").Disabled(func() bool {
				a.uiRev.Get()
				a.dirSig.Get()
				if a.audioSig != nil {
					a.audioSig.Get()
				}
				if a.shortcutRecorder.rec != nil {
					a.shortcutRecorder.rec.Get()
				}
				return !a.settingsDirty() || a.shortcutRecorder.recording || a.choosingDirectory
			}).OnClick(func() {
				a.applySettings()
			})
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
	a.refreshSettings()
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
				a.panel.Update(func() {
					if a.dirSig != nil && a.dirSig.Peek() != a.directory {
						a.dirSig.Set(a.directory)
					}
					a.refreshSettings()
				})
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
				a.panel.Update(func() { a.refreshSettings() })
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
	defer a.refreshSettings()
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
