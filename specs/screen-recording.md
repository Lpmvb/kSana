# 录屏支持

Status: Define | Size: L | Branch: feat/screen-recording | Updated: 2026-11-13
Run: autopilot — release scope: PR, UI trial: keep（首个可运行切片后试一次）
Next: Gate 1：确认 v1 范围与验收标准。

## Requirement
**Problem**: 目前 kSana 只能截取单帧图像。需要演示操作、复现问题或录教程的用户必须另装录屏工具，录完还要再导入其他工具；kSana 已有的框选、窗口枚举和保存目录帮不上忙。
**Users & context**: 已有 kSana 的 macOS 用户，在自己机器上临时录一段屏幕操作，通常 10 秒到 2 分钟；入口在菜单栏图标和“文件”菜单，和截图入口并列。
**Goal**: 用户不离开 kSana，就能录下整个显示器或框选区域，停止后得到一个可播放的 MP4，默认落在现有截图保存目录。

**Acceptance criteria**
- AC1 全屏录制：Given 已允许屏幕录制，When 选择“录制全屏”并等待 3 秒倒计时，Then 浮动 HUD 显示计时，停止后目录出现可播放 MP4；时长与录制时长误差 ≤1 秒；像素尺寸等于该显示器原生像素。
- AC2 区域录制：Given 选择“录制区域”，When 拖出 800×600 pt 区域，Then 输出 1600×1200 px（2× 屏），画面只包含该区域；Esc 取消不产生文件。
- AC3 系统声音：Given 设置中开启“录制系统声音”，When 录制并播放系统声音，Then MP4 含音频轨；关闭时 MP4 不含音频轨。
- AC4 权限与平台失败：Given 没有屏幕录制权限或系统低于 macOS 15，When 开始录制，Then 显示可执行下一步的中文错误，不留下半成品文件，截图功能仍可用。
- AC5 停止与保存：When 点击 HUD 的“停止”，Then HUD 显示“正在保存”，停止按钮禁用，重复停止不会产生第二个文件；保存完成后有通知或状态反馈。
- AC6 HUD 不进入录像：Given HUD 位于录制范围内，When 回放录像，Then HUD 和 kSana 的其他窗口不出现在画面中。
- AC7 录制中退出/显示器断开：When 录制中退出应用或目标显示器断开，Then 不崩溃，已录内容尽量完成写入，并给出明确结果。
- AC8 截图回归：现有截图、窗口截图、编辑器和保存流程的测试与实机冒烟全部继续通过。

**Non-goals**
- 窗口录制、跨显示器录制、多路同时录制。
- 麦克风、摄像头、画中画；只做可选的系统声音。
- 暂停/继续、剪辑、裁剪、变速、导出 GIF/HEVC、上传或分享。
- 录制过程中添加标注；录完不进入编辑器。
- 自定义帧率、码率、分辨率、光标开关；v1 固定 30 fps、原生像素、显示光标和点击高亮。
- 隐藏菜单栏、录制指定 Space、避免录制系统提示音。

**Constraints / risks**
- 录屏依赖 ScreenCaptureKit 的 `SCRecordingOutput`（macOS 15+）；应用仍支持 macOS 14，14 上截图可用、录屏给出明确提示。
- 系统声音使用屏幕录制权限，不新增麦克风权限；不申请麦克风，不修改 `NSMicrophoneUsageDescription`。
- 输出 H.264 MP4，30 fps，原生像素；4K 30 fps 约数 MB/秒，长时间录制要能感知磁盘错误并停止。
- 录制期间常驻一个 SCStream（与“空闲不常驻录屏”的现有性能设计不同）；只在录制会话内存在，停止即释放。
- HUD 必须被排除在录像之外；优先按 kSana 应用过滤，失败时退回按窗口过滤。
- 保存目录沿用现有设置；旧 `settings.json` 缺少新字段时按“关闭系统声音”处理。
- 当前机器为 Apple M2、macOS 27.0.1、单块 3840×2160（1920×1080 pt，2×）；多屏、Intel、macOS 14 未实测。

## Research
Current state:
- `internal/capture` 提供单帧 `Display`、`CaptureWindow`、`ListWindows`，基于 `SCScreenshotManager`；`capture_darwin.m` 已有 `SCShareableContent` 查询、sRGB 转换和本进程窗口排除的先例。
- 截图入口在 `internal/app/app.go`（`beginCapture`/`showOverlays`/`stop`）、`overlay.go`（冻结画面、框选、窗口模式、底部提示）、`menus.go`（应用菜单）和设置页 `settings.go`。
- 保存目录、旧目录迁移、`settings.json` 兼容逻辑已存在；`savePNG` 使用纳秒时间戳 + `O_EXCL` 避免覆盖。
- 菜单栏 `mygo.Tray` 支持动态菜单和 tooltip；`mygo.NewNotification` 可在打包应用里发通知；`mygo.Shell.ShowItemInFolder` 可定位文件。
- HUD 可用 MyGo 原生 `ui` 窗口：`Panel` 浮于全屏应用之上、`Transparent` + `CornerRadius` 做圆角、`ui.Context.Now/After` 驱动计时；已有编辑器/浮层的 headless `ui.Tester` 测试模式。
- 屏幕录制权限已由应用持有（`dist/kSana.app/Contents/MacOS/kSana --smoke-test` 实测 3840×2160，耗时约 1.0 s）。

Feasibility spike（2026-11-13，/tmp/ksana-rec-spike，未入库）:
- 用 `SCStream` + `SCRecordingOutputConfiguration`（MP4 + H.264）+ `SCContentFilter(display:excludingApplications:)` 实测 4 秒全屏：输出 3840×2160，时长 3.995 s，3.8 MB，无音频。
- 同一管线加 `sourceRect={100,100,800,600}`、`width/height=1600×1200`：输出 1600×1200，时长 1.982 s，200 KB。
- `capturesAudio=YES` + 播放系统声音：MP4 出现独立音频轨（`AVAssetTrack` mediaType=soun），时长 4.108 s。
- 结论：不需要自己接 AVAssetWriter；`SCRecordingOutput` 已处理编码、时长和音轨。`SCRecordingOutput` 需 macOS 15。

Unknowns:
- kSana 作为 LSUIElement 应用是否出现在 `SCShareableContent.applications`；不在时需用“按本进程窗口排除”，并要求 HUD 先显示再建 filter。→ 实现时记录日志，并在 `--verify-record` 中用高亮测试窗口验证像素不进入录像。
- `SCRecordingOutput` 在 4K 30 fps 下的 CPU/内存与长时录制稳定性 → 实现后记录 5 次短录制的 CPU 与文件大小，不做分位数声明。
- macOS 15/26 与 27 的行为差异 → 只在当前 27 实测，文档写明边界。
