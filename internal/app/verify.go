package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"kSana/internal/capture"
	"kSana/internal/editor"
)

func (a *App) verifyOverlay() {
	displays := mygo.Screen.Displays()
	images := make([]*image.RGBA, len(displays))
	for i, display := range displays {
		images[i] = demoImage(display.Bounds.Width, display.Bounds.Height)
	}
	a.showOverlays(displays, images, time.Now())
	check := func() {
		if len(displays) == 0 {
			a.smokeErr = fmt.Errorf("没有可验证的显示器")
		}
		for i, o := range a.overlays {
			if !capture.VerifyOverlay(o.win.NativeHandle(), uint32(displays[i].ID)) {
				a.smokeErr = fmt.Errorf("截图浮层与显示器 %d 边界或层级不匹配：%+v", displays[i].ID, o.win.Bounds())
			}
		}
	}
	check()
	// Check again after AppKit has processed ordering and focus events.
	go func() {
		time.Sleep(200 * time.Millisecond)
		mygo.RunOnMain(func() {
			check()
			if a.smokeErr == nil {
				log.Printf("OVERLAY VERIFY PASS: %d display(s), exact frame/content bounds, borderless nonactivating panel above menu bar", len(displays))
			} else {
				log.Print("OVERLAY VERIFY FAILED: ", a.smokeErr)
			}
			a.stop()
			mygo.App.Quit()
		})
	}()
}

// verifyEditor exercises real AppKit windows and the system clipboard.
// It is an explicit CLI test, never a task run by normal app startup.
func (a *App) verifyEditor() {
	err := a.verifyEditorOnce()
	mygo.RunOnMain(func() {
		a.smokeErr = err
		if err != nil {
			log.Print("EDITOR VERIFY FAILED: ", err)
		}
		mygo.App.Quit()
	})
}

func (a *App) verifyEditorOnce() error {
	var e *shotEditor
	var doc editor.Document
	mygo.RunOnMain(func() {
		e = a.editor
		e.doc.Marks = []editor.Mark{
			{Tool: editor.Arrow, A: editor.Point{X: 70, Y: 250}, B: editor.Point{X: 340, Y: 200}},
			{Tool: editor.Redact, A: editor.Point{X: 420, Y: 220}, B: editor.Point{X: 540, Y: 280}},
			{Tool: editor.Text, A: editor.Point{X: 80, Y: 320}, Text: "原生剪贴板与保存验证", Color: color.RGBA{45, 119, 237, 255}},
		}
		doc = *e.doc
	})
	data, err := e.win.CapturePage()
	if err != nil {
		return fmt.Errorf("原生窗口渲染：%w", err)
	}
	path := a.opts.SmokeOutput
	if path == "" || path == "native-capture.png" {
		path = "artifacts/native-editor.png"
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if err = os.WriteFile(path, data, 0644); err != nil {
		return err
	}
	img, err := doc.Render(capture.DrawTextColor)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	if err = png.Encode(&b, img); err != nil {
		return err
	}
	if err = mygo.Clipboard.WriteImage(b.Bytes()); err != nil {
		return fmt.Errorf("写剪贴板：%w", err)
	}
	pasted, err := png.Decode(bytes.NewReader(mygo.Clipboard.ReadImage()))
	if err != nil {
		return fmt.Errorf("回读剪贴板：%w", err)
	}
	if pasted.Bounds() != img.Bounds() {
		return fmt.Errorf("剪贴板尺寸错误：%v", pasted.Bounds())
	}
	if pixel := color.RGBAModel.Convert(pasted.At(480, 250)); pixel != (color.RGBA{0, 0, 0, 255}) {
		return fmt.Errorf("剪贴板遮挡像素错误：%v", pixel)
	}
	saved, err := savePNG(filepath.Dir(path), b.Bytes())
	if err != nil {
		return err
	}
	f, err := os.Open(saved)
	if err != nil {
		return err
	}
	defer f.Close()
	roundtrip, err := png.Decode(f)
	if err != nil {
		return err
	}
	if roundtrip.Bounds() != img.Bounds() {
		return fmt.Errorf("保存尺寸错误")
	}
	closed := make(chan struct{})
	mygo.RunOnMain(func() {
		e.win.OnClosed(func() { close(closed) })
		a.exportEditor(e, false)
	})
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		return fmt.Errorf("复制成功后编辑窗口未关闭")
	}
	copied, err := png.Decode(bytes.NewReader(mygo.Clipboard.ReadImage()))
	if err != nil || copied.Bounds() != img.Bounds() {
		return fmt.Errorf("关闭窗口后的剪贴板图像验证失败：%v", err)
	}
	log.Printf("EDITOR VERIFY PASS: native window render, PNG save, clipboard roundtrip, redaction pixels, copy closes editor; %s", path)
	return nil
}
