# kSana

使用 **MyGo v0.7.1 原生 UI、Metal 和 ScreenCaptureKit** 的 macOS 截图与录屏程序。
编辑界面参考用户提供的 Shottr 截图：顶部图标工具栏、棋盘格画布、居中图像、颜色读数、尺寸与缩放。

## 打开应用

构建产物在 **dist/kSana.app**，可直接双击运行。启动时自动检测屏幕录制权限，未授权时自动向 macOS 申请；在系统提示或“隐私与安全性 → 屏幕与系统音频录制”中允许 kSana，系统要求时重新打开应用。演示和原生验证模式不自动申请权限。

- 默认快捷键：**⌘⇧2**。也可点击菜单栏截图图标。
- 拖动框选，松手后进入独立编辑窗口。
- 截图时按 **W**（或点底部“窗口”）进入窗口截图：移动鼠标高亮应用窗口，点击、**Enter** 或 **⌘C** 截取整个窗口；**W** 返回框选。
- 编辑器 **⌘C / Enter** 复制成功后关闭窗口、**⌘S** 保存、**Esc** 关闭窗口。文字工具中 Enter 留给文字输入。
- 图片默认保存到 **~/Pictures/kSana**；右键菜单栏图标 →“设置”可修改目录和快捷键。
- 快捷键点击后直接按组合键录入，再点“应用设置”保存；Esc 取消录入，录入期间暂停原快捷键。
- 截图时 **Esc** 取消、**⌘A** 选中全屏、**空格** 开关放大镜、**W** 切换窗口截图。菜单栏图标右键菜单和“文件”菜单也可直接“截取窗口”。
- 录屏需要 **macOS 15+**：右键菜单栏图标或“文件”菜单 →“录制全屏”（3 秒倒计时）或“录制区域…”（拖动后立即开始）；录制中左键点击菜单栏图标或选“停止录屏”结束。右上角 HUD 显示计时，保存时显示“正在保存”。
- 录屏为 H.264 MP4、30 fps、原生像素，包含光标和点击高亮；默认不录声音。设置 →“录制系统声音”可包含系统声音；麦克风暂不支持。HUD 和 kSana 的其他窗口不会出现在录像中。

## 已实现功能

| 工具 | 操作 |
|---|---|
| 选择 V | 点击选中标注，拖动移动；空白处拖动平移画布 |
| 裁切 C | 拖动裁切图像；支持撤销 |
| 箭头 A、矩形 R | 拖动添加；支持颜色和线宽 |
| 文字 T | 在选项栏输入内容，点击图像放置；支持中文 |
| 尺寸标注 M | 拖动测量两点距离，按截图实际像素标注 |
| 画笔 P | 自由绘制，包括闭合轨迹 |
| 高亮 H | 拖动添加半透明矩形高亮 |
| 更多 → 遮挡 | 添加不透明黑色遮挡，导出的像素会被实际覆盖 |
| 更多 → 橡皮 E | 删除点击处的标注对象 |
| 更多 → 取色 I | 从原始截图取色，并设为新标注颜色 |
| 复制颜色按钮 | 复制当前取样颜色的十六进制值；Tab 保留为焦点导航 |
| 置顶 | 切换编辑窗口置顶 |
| 缩放 | 放大、缩小、适应窗口；拖动空白区域平移 |
| 撤销 / 重做 | ⌘Z / ⇧⌘Z，含绘制、移动、删除和裁切 |
| 重新截图 | 重新框选，完成后替换当前编辑图像 |

窗口截图通过 ScreenCaptureKit 单独渲染目标窗口，不受其他窗口遮挡，按窗口实际像素保存（Retina 2× 窗口得到 2× 像素），圆角外透明。窗口列表只包含当前空间可共享的普通窗口；悬浮面板、菜单栏、Dock 和全屏无标题的虚拟显示窗口不进入列表。跨屏窗口会截取完整内容，各显示器上的可见部分会一起高亮。窗口截图暂不添加 macOS 原生截图那样的窗口阴影。

## 录屏

录屏使用 `SCStream` + `SCRecordingOutput`，由系统编码并封装 MP4；不需要 `AVAssetWriter`，也不在空闲时保留采集流。全屏录制固定 3 秒倒计时，区域录制在松开鼠标后立即开始；录制中可以停止，停止后先等待系统写完 MP4，再重命名并通知。

- 输出：H.264 MP4，30 fps，显示器原生像素；区域录制按选区在显示器上的点坐标换算 Retina 像素。
- 光标：显示光标和点击高亮。
- 声音：默认关闭；设置中勾选“录制系统声音”后写入系统声音轨，不采集麦克风。该设置对下一次录制生效。
- 保存：与截图相同目录，文件名 `kSana-<时间>.mp4`；录制中写隐藏的 `.part.mp4`，成功后原子重命名，启动失败删除临时文件。磁盘或写入失败会保留可回读的已录部分并提示。
- 排除：用 `SCContentFilter` 排除 kSana 应用及其窗口；HUD 额外设置 `NSWindowSharingNone`。`--verify-record` 会用一块 kSana 自有的品红面板做像素校验，确认它没有出现在 MP4 中。
- 限制：仅全屏或单显示器内的矩形区域；不做窗口录制、多显示器拼接、暂停/继续、剪辑、麦克风/摄像头、GIF/HEVC、自定义帧率/码率。

这是可运行的第一版，当前不包含 Shottr 的滚动长截图、OCR、对象缩放手柄或图像重采样。框选限制在单块显示器内；已接入多屏枚举和逐屏浮层，但本次只有单屏硬件验证。取色读取原始截图，不包含后加标注。macOS 14 仍可使用截图；录屏入口会禁用并提示需要 macOS 15。

## 构建

要求 macOS 14+、Xcode Command Line Tools 和 Go；录屏功能需要 macOS 15+。MyGo v0.7.1 要求 Go 1.27.3；GOTOOLCHAIN=auto 会自动获取匹配工具链。

    bash scripts/build.sh
    open dist/kSana.app

应用图标及菜单栏单色图标已内置。需要重新生成品牌资源时，安装 Python Pillow 后运行 `python3 scripts/brand.py`，再运行 `iconutil -c icns packaging/brand/kSana.iconset -o packaging/brand/kSana.icns`。菜单栏图标使用 macOS 模板图像，自动适配明暗外观。

应用本身无需安装 Go。截图模块使用一层小型 Objective-C/cgo 桥接，调用系统的 SCScreenshotManager；MyGo 本身仍为原生 UI，不启动 WebView。当前包是本地 ad-hoc 签名，面向外部分发还需开发者签名与公证。

## 性能设计

- **按需采集**：空闲时不创建截图或录屏流，也不轮询鼠标；录屏会话内才运行 30 fps 的 `SCStream`，停止或退出时结束。
- 录屏只保留一个控制条和一个采集流；HUD 仅在倒计时/录制时每秒刷新，保存和失败态停止计时。系统编码在 ScreenCaptureKit 管线中完成，应用进程主要负责生命周期和文件收尾。
- 每次框选复用一个位图和 GPU 纹理；鼠标移动不重新采集、编码或复制整屏图像。
- 采集、图像转换、裁切和 PNG 编码在后台工作；原生窗口操作回到主线程。
- 框选完成后只保留选区图像，释放逐屏截图引用。取消会话后，旧异步结果不能替换新会话。
- 标注保留为矢量操作，导出时才合成到选区像素；撤销记录不复制原始图像。
- 图像统一转换为 sRGB，PNG 使用 BestSpeed 压缩。当前存在一次原生像素到 Go 的复制，不宣称零拷贝。
- 总屏幕缓冲区预估超过 256 MiB 时拒绝采集，避免大量虚拟显示器导致无界内存占用。

## 测试

    go test ./...
    go test -race ./...
    go vet ./...
    go test ./internal/editor -run '^$' -bench . -benchmem -count 3

生成明暗模式界面测试图：

    KSANA_ARTIFACTS=../../artifacts go test ./internal/app -run TestShotEditorToolsZoomCropUndoRedo -count=1
    KSANA_ARTIFACTS=../../artifacts go test ./internal/app -run TestOverlayWindowMode -count=1

真实系统采集和原生编辑器验证，需在有图形桌面的终端中运行：

    mkdir -p artifacts
    KSANA_TRACE=1 dist/kSana.app/Contents/MacOS/kSana --smoke-test --smoke-count 5 --smoke-output artifacts/native-capture.png
    dist/kSana.app/Contents/MacOS/kSana --verify-editor --smoke-output artifacts/native-editor.png
    dist/kSana.app/Contents/MacOS/kSana --verify-window --smoke-output artifacts/native-window.png
    dist/kSana.app/Contents/MacOS/kSana --verify-record --smoke-output artifacts/native-recording-full.mp4
    dist/kSana.app/Contents/MacOS/kSana --verify-record-region --smoke-output artifacts/native-recording-region.mp4
    dist/kSana.app/Contents/MacOS/kSana --verify-record --record-audio --smoke-output artifacts/native-recording-audio.mp4
    dist/kSana.app/Contents/MacOS/kSana --window

前两条验证 ScreenCaptureKit 采集并输出阶段耗时；`--verify-editor` 使用隐藏的真实 AppKit 窗口渲染编辑器，写入系统剪贴板后回读 PNG，核对图像尺寸与遮挡像素，再保存并回读 PNG，会替换剪贴板内容。`--verify-window` 列出真实窗口，优先截取非整屏的最大窗口，核对图像与窗口点尺寸的比例后保存 PNG；需要截图权限和至少一个可见窗口。`--smoke-test`、`--verify-editor`、`--verify-window` 和录屏验证在完成后退出，失败返回非零状态。`--verify-record` 真实录制 2 秒并回读 MP4 的尺寸、时长和音轨，同时用一块 kSana 自有的品红面板验证本进程窗口排除；`--verify-record-region` 验证 800×600 点区域输出 1600×1200 像素。`--record --record-seconds 10 --record-output artifacts/manual-recording.mp4` 用于在实机上跑完整 HUD/保存流程，`--record` 不指定秒数时会一直录制直到手动停止。`--window` 启动后直接进入窗口截图模式，用于实机检查高亮、点击截取和编辑器衔接，需手动关闭。

无需截图权限的交互演示：

    dist/kSana.app/Contents/MacOS/kSana --demo
    dist/kSana.app/Contents/MacOS/kSana --editor-demo

本次实测数据和验证边界见 [TESTING.md](TESTING.md)，录屏性能数字见 [PERFORMANCE.md](PERFORMANCE.md)。

编辑器的路径缓存、棋盘格遮挡剔除和拖动分配优化记录见 [PERFORMANCE.md](PERFORMANCE.md)。

界面和键盘交互参考 Apple Human Interface Guidelines 调整，见 [INTERFACE.md](INTERFACE.md)。⌘, 打开设置，⌘+/⌘− 缩放，⌘0 恢复实际大小。

截图浮层使用真正的无边框、非激活 NSPanel，位于菜单栏上方，覆盖显示器完整边界，避免 AppKit 把冻结画面挤到菜单栏下方。原生回归验证无需截图权限：

    dist/kSana.app/Contents/MacOS/kSana --verify-overlay

工具栏使用内置的 Lucide Static 1.62.0 图标（ISC），统一 20 pt 图形、1.75 pt 描边与 36 pt 按钮。图标仅在初始化时解析，无运行时下载。第三方授权见 internal/app/assets/lucide/LICENSE，并随应用打包。
