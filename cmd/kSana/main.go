package main

import (
	"flag"
	"log"
	"os"

	"kSana/internal/app"
)

func main() {
	var opts app.Options
	flag.BoolVar(&opts.Demo, "demo", false, "使用生成的演示图测试框选和标注，无需屏幕录制权限")
	flag.BoolVar(&opts.EditorDemo, "editor-demo", false, "直接打开独立截图编辑器演示")
	flag.BoolVar(&opts.VerifyEditor, "verify-editor", false, "隐藏窗口验证原生编辑器、PNG 保存和剪贴板回读，随后退出")
	flag.BoolVar(&opts.VerifyOverlay, "verify-overlay", false, "使用演示图验证截图浮层与屏幕边界，随后退出；无需截图权限")
	flag.BoolVar(&opts.VerifyWindow, "verify-window", false, "列出真实窗口并截取最大窗口，保存 PNG 后退出；需要截图权限")
	flag.BoolVar(&opts.Capture, "capture", false, "启动后立即截图")
	flag.BoolVar(&opts.Record, "record", false, "启动后立即录制鼠标所在显示器（3 秒倒计时）")
	flag.BoolVar(&opts.RecordRegionPrompt, "record-region", false, "启动后直接进入区域录制框选，用于实机检查")
	flag.BoolVar(&opts.RecordAudio, "record-audio", false, "录屏时包含系统声音")
	flag.BoolVar(&opts.VerifyRecord, "verify-record", false, "真实录制 2 秒并校验 MP4、尺寸、音轨和本进程窗口排除，随后退出")
	flag.BoolVar(&opts.VerifyRecordRegion, "verify-record-region", false, "录制 800×600 点区域并校验 Retina 输出尺寸，随后退出")
	flag.IntVar(&opts.RecordSeconds, "record-seconds", 0, "配合 --record 在指定秒数后自动停止，用于演示和验证")
	flag.StringVar(&opts.RecordOutput, "record-output", "", "配合 --record 指定本次录像路径，用于工作区内验证")
	flag.BoolVar(&opts.Window, "window", false, "启动后立即进入窗口截图模式")
	flag.BoolVar(&opts.Smoke, "smoke-test", false, "实际采集显示器，保存第一屏 PNG 后退出；失败时返回非零状态")
	flag.StringVar(&opts.SmokeOutput, "smoke-output", "native-capture.png", "冒烟测试输出文件")
	flag.IntVar(&opts.SmokeCount, "smoke-count", 1, "同一进程连续采集次数，用于区分首次和后续采集耗时")
	flag.Parse()

	if opts.SmokeCount < 1 {
		opts.SmokeCount = 1
	}
	if err := app.Run(opts); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
