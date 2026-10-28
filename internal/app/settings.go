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
	if !a.shortcutRecorder.recording && c.Shortcut(0, ui.KeyEscape) {
		if a.panel != nil {
			a.panel.Close()
		}
		return
	}
	t := c.Theme()
	ui.Scroll(c.Key("settings-scroll")).Fill().Padding(24).Gap(14).ScrollbarInsets(6, 4, 6, 0).Children(func() {
		ui.Text(c, "kSana").FontSize(30).Bold()
		ui.Text(c, "原生截图 · 按需采集 · 本地保存").FontSize(13).TextColor(t.TextMuted)
		ui.Divider(c)
		ui.Row(c).Gap(12).Children(func() {
			if ui.PrimaryButton(c, "开始截图").Clicked() {
				a.start()
			}
			if ui.Button(c, "检查截图权限").Disabled(a.permissionRequestPending).Clicked() {
				a.checkPermissionOnOpen()
			}
		})
		permission := "权限尚未确认，可点击“开始截图”由系统验证"
		if capture.HasPermission() {
			permission = "屏幕录制权限：已允许"
		}
		ui.Text(c, permission).FontSize(12).TextColor(t.TextMuted)
		ui.Text(c, "全局快捷键").Bold()
		a.shortcutRecorder.view(c, &a.shortcut)
		ui.Text(c, "保存目录").Bold()
		ui.TextInput(c.Key("directory"), &a.directory).WidthPercent(100)
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, "应用设置").Clicked() {
				a.applySettings()
			}
			ui.Text(c, "⌘C 复制并关闭 · ⌘S 保存 · Esc 关闭窗口").FontSize(11).TextColor(t.TextMuted)
		})
		if a.status != "" {
			ui.Text(c, a.status).FontSize(12)
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, "拖动框选后进入编辑器；右键菜单栏图标打开设置。").FontSize(11).TextColor(t.TextMuted).Grow(1)
			ui.Button(c, "退出").OnClick(mygo.App.Quit)
		})
	})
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
		})
	}()
}

func (a *App) applySettings() {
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
	next := settings{Shortcut: shortcut, Directory: directory}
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
	a.tray.SetToolTip("kSana · " + shortcut)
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
