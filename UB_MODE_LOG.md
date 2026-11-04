# ub-mode 优化记录

## 2026-10-29：基线与范围

- 读取工作区与 Git 状态：保留尚未提交的颜色圆形/选中态修复，先单独提交，避免混入重构。
- 运行现有完整测试与覆盖率：通过；app 覆盖率 49.2%，editor 84.3%。
- 运行 crapper：记录现有高复杂度函数；原生窗口初始化和验证函数缺少 Go 单测覆盖，不能把指标改善等同于实机验证。
- 运行 dryer（阈值 0.8）：两组候选，玻璃表面/边框处理与历史撤销/重做均为 1.00。
- 读取 mutator 用法并扫描 PNG 大小计算：发现 17 个可变异位置，后续聚焦本轮修改的纯逻辑。
- 本轮范围：统一 PNG 编码决策，集中后台大小计算状态，拆分标注选项栏，消除确认的重复；保持截图、导出和快捷键行为。

## 术语

- 文档快照：复制标注几何，共享只读截图像素，用于后台处理。
- 文档版本：每次有效编辑后递增；过期计算结果不能覆盖当前大小。
- 编码大小：与保存相同的 PNG 编码实际输出字节数。
- 历史转移：先保存当前状态，再从来源栈恢复并弹出一条记录。

## 第一步：PNG 编码与后台任务状态

- 先补充 KB/MB 边界、错误和空选区的行为测试；旧实现全部通过，固定重构前行为。
- 新状态模块测试先因缺少类型而编译失败；加入实现后通过，验证阻塞、单任务、过期结果、重试和错误显示。
- 用独立的状态结构替代编辑器中分散的版本/字节数/标志字段；所有状态只由 UI 线程写入，后台只接收文档快照。
- 抽取 writeDocumentPNG：导出、复制、大小计数共用压缩级别和渲染入口，避免未来配置漂移。
- 补充写入错误传播测试。mutator 首次报告 19/19 捕获；复核发现资源符号链接导致编译失败，废弃该结果。
- 修正隔离副本资源复制后重跑：18 捕获、1 存活。存活项仅改变失败启动时一个无人使用的版本返回值；删除这个多余返回值，不写依赖无效返回值的测试。
- 忽略 .metrics 与 target：分析/变异工具输出不进入源码提交；保留工具复跑命令。
- 简化后的状态模块重新执行全部 18 个变异：18 捕获，0 存活。scripts/test-mutations.sh 保留资源处理办法，方便后续真实复跑。

## 第二步：标注选项与重复逻辑

- 先补充历史为空、100 条上限、撤销后分支切换的行为测试；原实现通过，再重构。
- 标注选项栏按更多工具、样式、线宽、色板、选中态绘制拆分；保留相同控件 key、布局和输入处理。
- 用文档快照统一历史点数组复制，用一次历史转移实现 Undo/Redo，减少两处维护方向相反逻辑的风险。
- 玻璃表面和边框共用透明度决策，保留各自颜色与参数。
- 重构前后 9 张 PNG 逐字节相同；dryer 在 0.8 阈值下不再报告重复候选。
- crapper：选项栏由 CRAP 23.0 降至 5.0；本轮选项栏、PNG 状态、PNG 编码、玻璃和历史模块最高 5.1，全部低于 10。
- 历史变异首轮 9 捕获、3 存活。补测只有一条记录时的 CanUndo/CanRedo；另外一项是容量判断 >100 改成 >=100，在恰好 100 条时只复制同样的内容，属于等价变异，不以内部是否分配内存冒充用户行为测试。
- 补测后历史变异 11 捕获、仅剩上述 1 项等价变异；与 PNG 状态模块合计 29 个有效变异全部捕获。

## 可复跑命令

    crapper internal/app/editor_options.go internal/app/png_size_state.go internal/app/png.go internal/app/glass.go internal/editor/history.go --threshold 10
    dryer internal/app internal/editor --threshold 0.8
    mutator internal/app/png_size_state.go --mutate-all --no-coverage --test-command 'bash scripts/test-mutations.sh ./internal/app -run TestPNGSize' --max-workers 2
    mutator internal/editor/history.go --mutate-all --no-coverage --test-command 'bash scripts/test-mutations.sh ./internal/editor' --max-workers 2

历史测试的 mutator 会因一项已记录的等价变异返回 3；这不等于生产功能测试失败，不能报告为零存活。

## 最终验证与交付

- go test -race ./...：通过；检查快照、历史和后台计数改动有无数据竞争。
- go vet ./... 与 git diff --check：通过，检查静态问题和补丁格式。
- 构建并签名验证：通过。原生 --verify-editor：系统材质、窗口绘制、PNG 保存、剪贴板回读、遮挡像素、复制后关闭均通过。原生测试使用演示图片并替换剪贴板。
- 安装 /Applications/kSana.app 并再次验证签名，旧版备份保留，方便回滚。
- 清理检查：未创建额外 Git worktree；mutator 已自行删除隔离 worker，target 与 .metrics 合计不足 100 KB，保留本地分析记录且不提交。
- 分批提交颜色修复、PNG 编码/状态重构、选项栏与历史整理；交付最后一步执行 git push origin main，推送回执在会话中核对。

本轮是局部结构优化，不声称提升屏幕帧率。原生启动/权限/验证入口和编辑器输入分发仍有更高的 CRAP 分数，未为降低数字而改写未覆盖的系统交互。

## 2026-11-04：窗口截图

### 基线与范围

- 入口：窗口截图已先实现并实机验证；本轮按 ub-mode 把未提交改动收敛为可交付单位，先固定行为，再拆函数，最后分批提交。
- 基线：`go test ./...`、`go vet ./...` 通过。crapper 显示 `view` CC 42 / CRAP 43.4，`captureHint` 12 / 12.4，`paint` 10 / 10.2；`windowDocument`、`WindowAt` 有测试，但边界不足。
- 工具环境：crapper 的 tree-sitter 缓存默认写 `~/Library/Caches`，workspace-write 下不可写；本轮用 `HOME=/tmp/ksana-ub-home` 运行工具。Go 模块缓存和构建缓存放在 `/tmp`，不污染仓库。
- 保留边界：`verifyEditorOnce`、`ready`、`beginCapture`、`showOverlays` 等原生启动/验证入口，以及既有绘制函数 `toolbar`、`paintMarkAt`、`paintMagnifier`，不在本轮改写范围。它们需要真实 AppKit 窗口，或属于既有渲染代码，沿用 2026-10-29 的边界记录。

### 第一步：先钉行为，再拆结构

- 新增行为测试（先通过，用于钉住已有行为，再拆）：
  - 窗口模式 Enter / ⌘C 截取；busy 时键盘和点击都不能再次截取；窗口模式忽略 ⌘S / ⌘A / ⌘Z，空格不切放大镜。
  - 无窗口能力时隐藏“截取窗口”，W 不进入窗口模式，区域提示不带 W。
  - `hintText` 的 busy / error / hover / 无标题 / 无悬停 / 拖动 / 带窗口能力的区域提示全部精确文案。
  - `applyWindowMode` 进入、刷新、退出时清理 dragging / draft / busy / hover，并保留和恢复选区。
  - 实时 cursor 正例；窗口恰好贴显示器右、下、左、上边及 1 pt 重叠的接受/拒绝。
- 拆分（测试保持通过）：
  - `view` → `handleKeys` / `windowKeys` / `regionKeys` / `windowCanvas` / `regionCanvas` / `updateRegion` / `startRegionDrag` / `moveRegionDrag` / `finishRegionDrag`。
  - `paint` → `paintSelection` / `paintPointer`。
  - `captureHint` → `hintTextColumn` / `hintActions` / `windowHintActions` / `regionHintActions`。
- crapper 结果：`view` 42 → 3，`captureHint` 12 → 2，`paint` 10 → 3。窗口相关的 overlay 函数全部低于 10；新增键盘、画布、提示路径为 100% 覆盖。`regionKeys` 8.4、`hintText` 8.0、`updateHover` 8.0。既有 `toolbar` 14.4、`paintMarkAt` 12.0、`paintMagnifier` 12.0 未改；`captureWindow` 72、`setWindowMode` 42 需要真实窗口，属于上一段边界。
- 无头产物 `window-mode.png` 在拆分前后 sha256 相同（3b7a41…），说明拆分没有改变绘制。

### 第二步：dryer 与 mutator

- `dryer --changed --threshold 0.8`：无候选。
- mutator（`--test-command` 指向对应测试，2 workers）：
  - `windowDocument` 5/5 killed。首轮 5 个存活，原因是只测了 300×200 和 0×0；补“只有宽 / 只有高”、1×1 边界后全杀。
  - `WindowAt` 11/11 killed。首轮 2 个存活：左、上边界未被测到；补 (100,100) 边界点后全杀。
  - `hintText` 7/7 killed。
  - `applyWindowMode` 12/12 killed。补临时状态清理和退出断言后全杀。
  - `updateHover` 19/19 killed。补 busy 帧清高亮、显示器贴边和 1 pt 重叠后全杀。
  - `verificationWindow` 13/14 killed。唯一存活是 `bestArea > 0` → `> 1`：需要 0 < 面积 ≤ 1 的非整屏窗口，但上游 `ListWindows` 已过滤小于 40×40 的窗口，属于域外等价变异，不写假测试。
- 减法：删除只写不读的 `capture.Window.Layer` / `PID` 和原生 `MSWindowInfo` 对应字段；删除 `updateHover` 中不可达的 `!windowMode` 保护，唯一调用者 `windowCanvas` 已保证窗口模式。

### 验证

- `go test ./...`、`go test -race ./...`、`go vet ./...`、gofmt 全部通过。
- 原生：`--verify-overlay` PASS；`--verify-window` PASS（1920×956 pt → 3840×1912 px；单样本 metadata 32.19 ms / capture 157.40 ms / convert 33.90 ms）；`--smoke-test` PASS（3840×2160）；`--window` 实机点击后编辑器显示 3840×1912 px 截图。
- crapper 仍会在阈值外报告既有 `verifyEditorOnce` 等函数；这是基线边界，不是本轮新增。

### 提交

- `72e7463` 采集层：窗口枚举 + 独立窗口采集。
- `135e0a0` 应用层：窗口模式、快捷键/菜单、hover、编辑器衔接、测试与 `--verify-window`。
- `80d921e` 文档：README / INTERFACE / TESTING。
- 本文件随下一次提交，然后推送到 `origin/main`。

### 可复跑命令

    crapper internal/app/overlay.go internal/app/window_capture.go --threshold 10
    dryer --changed --threshold 0.8
    mutator internal/app/window_capture.go --lines 73 --test-command "bash scripts/test-mutations.sh ./internal/app -run TestWindowDocumentKeepsPointSpace" --max-workers 2
    mutator internal/capture/capture_darwin.go --lines 92,93,96 --test-command "bash scripts/test-mutations.sh ./internal/capture -run TestWindowAtUsesFrontToBackOrderAndEdges" --max-workers 2
    mutator internal/app/overlay.go --lines 276,279,280,284,285,290,291,294 --test-command "bash scripts/test-mutations.sh ./internal/app -run 'TestOverlayWindowModeKeyboardCaptureAndBusyGuard|TestOverlayWindowHoverAtDisplayBounds'" --max-workers 2
    mutator internal/app/verify.go --lines 118,119,122,124,125,129,133 --test-command "bash scripts/test-mutations.sh ./internal/app -run TestVerificationWindowSkipsDisplaySizedWindows" --max-workers 2

`verificationWindow` 会因 1 项已记录的域外等价变异返回存活；这不等于生产测试失败，不报告为零存活。
