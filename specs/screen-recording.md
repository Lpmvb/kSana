# 录屏支持

Status: Build | Size: L | Branch: feat/screen-recording | Updated: 2026-11-13
Run: autopilot — release scope: PR, UI trial: keep（首个可运行切片后试一次）
Next: ④ Build S1：全屏录制、HUD、菜单和原生验证。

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

## Design

### UX
**Flow**
1. 菜单栏图标右键或“文件”菜单 →“录制全屏” → HUD 显示 3 秒倒计时（可取消）→ 开始录制，HUD 显示计时 →“停止” → HUD 显示“正在保存” → 关闭并通知“录屏已保存”。
2. 菜单栏图标右键或“文件”菜单 →“录制区域…” → 冻结画面浮层 → 拖动选区（或 ⌘A 全屏）→ 松开 → 浮层关闭，HUD 显示“正在开始” → 录制 → 停止并保存。
3. 录制中左键点击菜单栏图标 → 停止并保存；再次左键点击才恢复截图行为。
4. 设置 →“录屏”卡片 → 勾选“录制系统声音” → 保存设置 → 之后录制带系统声音。

Alternate paths: 倒计时点击“取消” → 关闭 HUD，不产生文件；框选按 Esc → 关闭浮层，不产生文件；启动失败 → HUD 显示错误和“关闭”，不留下半成品；保存失败 → HUD 显示错误，通知失败原因。

**States**
| Screen / component | State | What the user sees | Covered by |
|---|---|---|---|
| 菜单栏 / 文件菜单 | Idle | “录制全屏”“录制区域…”“停止录屏”（停止禁用） | AC1, AC2 |
| 菜单栏 / 文件菜单 | macOS 14 | 录制项禁用，标签提示需要 macOS 15 | AC4 |
| 录制 HUD | Counting | 大号剩余秒数、“秒后开始录屏”、“取消” | AC1 |
| 录制 HUD | Starting | “正在开始录屏…”，无可用按钮 | AC1 |
| 录制 HUD | Recording | 红点、`00:12`、“正在录制 · 点击停止并保存”、“停止” | AC1, AC5 |
| 录制 HUD | Saving | “正在保存…”，“停止”禁用 | AC5 |
| 录制 HUD | Failed | “录屏未保存”、具体错误、“关闭” | AC4, AC7 |
| 框选浮层 | Default | 冻结画面、十字光标、底部“拖动选择录制区域” | AC2 |
| 框选浮层 | Dragging | 白色选区、尺寸胶囊、“松开鼠标开始录制” | AC2 |
| 框选浮层 | Empty/whole screen | 无选区内画面；“录制全屏”按钮可直接录整个显示器 | AC2 |
| 框选浮层 | Permission denied | 抓取阶段失败，回到设置/状态文字说明权限路径 | AC4 |
| 通知 | Saved | “录屏已保存”+ 文件名，点击在 Finder 中显示 | AC5 |
| 通知 | Failed | “录屏保存失败”+ 原因 | AC4, AC7 |

**Copy**: 菜单“录制全屏”“录制区域…”“停止录屏”；HUD“秒后开始录屏”“正在开始录屏…”“正在录制 · 点击停止并保存”“正在保存…”“录屏未保存”“关闭”；框选“拖动选择录制区域”“松开鼠标开始录制 · Esc 取消 · 只录制选区内画面”“录制全屏”“取消”；设置“录屏”“录制系统声音”“系统声音会写入 MP4；麦克风暂不支持。”
**Mock**: `specs/screen-recording.mock.html`（2026-11-13），状态截图 `specs/screen-recording/mock-*.png`。

### Technical
**Data shape**:
```go
type recordingPhase int // idle, counting, starting, recording, saving, failed
type recordingSession struct {
    phase       recordingPhase
    target      capture.RecordingTarget // display id + local point rect; zero rect = full display
    display     mygo.Display
    recorder    *capture.Recorder
    hud         *recordingHUD
    tempPath    string
    finalPath   string
    startedAt   time.Time
    countdownEnd time.Time
    message     string
    stopRequested bool
    token       uint64
    cancelMonitor context.CancelFunc
}
```
`capture.RecordingTarget{DisplayID uint32; X, Y, Width, Height float64}`; `RecordingTarget` zero width/height means full display. `capture.Recorder` wraps the native `MSRecorder*`; `RecordingInfo{Duration, FileSize, Width, Height, HasAudio}`. All UI transitions run on the main thread; only `StartRecording`/`Stop`/`Status` touch native from workers.

**Boundaries & interfaces**:
- `internal/capture/recording_darwin.{h,m,go}`: `RecordingSupported`, `StartRecording`, `(*Recorder).Stop/Status/Free`, `ProbeVideo`, `SampleVideoPixel`. `StartRecording` blocks while ScreenCaptureKit prepares; callers run it on a goroutine. `MSRecorder` is `__bridge_retained` and released by `Free` after `Stop`.
- `internal/app/recording.go`: session state machine, paths, menu/tray state, notifications, monitor goroutine.
- `internal/app/recording_hud.go`: HUD window and view; reads phase/started/countdown/message, calls `onStop`/`onClose`.
- `internal/app/overlay.go`: add record-selection mode (`onRecord`, `recording`), hide toolbar, reuse frozen canvas and size badge.
- `internal/app/app.go` / `menus.go` / `settings.go`: entry points, recording guard, menu items, settings field `RecordAudio`.
- `internal/session/gate.go`: add `Active()` so recording and screenshot sessions cannot overlap.

**Failure handling**:
- No permission / macOS 14 / display missing → native returns a Chinese error; HUD failed state; remove temp file; screenshots unaffected.
- `SCRecordingOutput`/stream fails mid-recording → monitor polls `Status` every 500 ms; stop/finalize; keep the partial file only if `ProbeVideo` succeeds; notify “录制已中断”。
- Stop/finish timeout → return error; keep temp path in the message; don't delete a potentially valid file.
- Disk full / writer error → error message, no final rename.
- App quits while recording → `OnBeforeQuit` stops and finalizes synchronously; HUD closed; no orphan stream.
- Display changes → stop/finalize before the screenshot session handles the change.
- Second start/stop → state machine ignores; stop while starting sets `stopRequested` and stops as soon as start returns.

**Options**
| Option | Benefit | Cost | Risk |
|---|---|---|---|
| A (chosen) `SCStream` + `SCRecordingOutput` | Apple encodes/muxes MP4, audio and duration; 150 lines of native code; spike passed | Requires macOS 15 | Newer API; 14 users can't record |
| B `SCStream` + `AVAssetWriter` | Works on macOS 14 | ~300 lines, manual timestamps/audio/sync; more failure modes | Higher risk, more tests |
| C `screencapture -v` shell | Tiny code | No HUD control, no app/window exclusion, no audio toggle, poor UX | Not a product feature |

Critique: <pending fresh-model review>.

**Decisions**
- 2026-11-13 v1 只做全屏 + 区域，不做窗口/麦克风（user decision，Gate 1“按推荐做”）。
- 2026-11-13 录屏用 `SCRecordingOutput`，macOS 15+；截图仍支持 14（agent decision，spike 证据）。
- 2026-11-13 系统声音默认关闭，设置页开关（agent decision，隐私保守）。
- 2026-11-13 HUD 固定右上角、不抢焦点；停止后才写最终文件名（agent decision，沿用截图保存习惯）。

## Plan
| Slice | Covers | Change locations | Check | Model | Group | Status |
|---|---|---|---|---|---|---|
| S0 | — | spec, mock, AGENTS | `git status` | main | 0 | ☑ |
| S1 全屏录制 + HUD + 菜单 + `--verify-record` | AC1, AC5, AC6, AC8 | `internal/capture/recording_darwin.*`, `internal/app/recording*.go`, `app.go`, `menus.go`, `main.go`, `verify.go` | `go test ./...`, `--verify-record` | main | 1 | ☐ |
| S2 区域录制复用框选浮层 | AC2 | `overlay.go`, `app.go`, `recording.go`, tests | `go test ./internal/app -run Recording`, native region verify | main | 2 | ☐ |
| S3 系统声音设置 + 音频轨校验 | AC3 | `settings.go`, `settings_test.go`, `recording.go`, verify flag | `go test ./internal/app`, `--verify-record --record-audio` | main | 3 | ☐ |
| S4 失败/退出/显示器变化 + 通知 | AC4, AC7 | `recording.go`, `app.go`, `menus.go`, `verify.go` | unit tests, manual quit/display test | main | 4 | ☐ |
| S5 文档、视觉对比、最终验证 | AC8, all | `README.md`, `TESTING.md`, `INTERFACE.md`, `PERFORMANCE.md`, `packaging/Info.plist` | full suite + native commands + screenshots | main | 5 | ☐ |

**Ship plan**: build `dist/kSana.app`; run `--smoke-test`, `--verify-window`, `--verify-editor`, `--verify-overlay`, `--verify-record` (video and audio); create a PR from `feat/screen-recording`; attach screenshots and the verification table. No deploy.
**Rollback plan**: `git revert` the merge commit, rebuild `dist/kSana.app`; recordings already on disk stay. If recording regresses screenshots, revert the recording commits and keep the screenshot baseline.
