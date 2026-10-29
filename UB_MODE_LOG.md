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
