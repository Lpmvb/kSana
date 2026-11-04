# kSana 界面与交互调整

2026-10-28，参考 Apple Human Interface Guidelines。保留 MyGo 的原生渲染方案；此轮不是将界面改写成 SwiftUI 或 NSToolbar。

## 依据

- [Toolbars](https://developer.apple.com/design/human-interface-guidelines/toolbars)：减少拥挤、按功能分组、主要操作置于右侧、提供菜单入口与明确标签。
- [Buttons](https://developer.apple.com/design/human-interface-guidelines/buttons)：区分主要与次要操作，提供悬停、按下和不可用状态，需要进一步输入的操作使用省略号。
- [Settings](https://developer.apple.com/design/human-interface-guidelines/settings)：集中低频设置、提供应用菜单与 Command-Comma 入口、使用合适的设置窗口标题与窗口按钮。
- [Keyboards](https://developer.apple.com/design/human-interface-guidelines/keyboards)：保留 Tab 焦点导航和标准编辑快捷键；支持键盘激活控件。
- [Accessibility](https://developer.apple.com/design/human-interface-guidelines/accessibility)：控件标签、清晰的选中状态、颜色以外的状态提示，以及适当的字体和点击区域。

## 本轮改动

- 编辑器工具栏按撤销/重做、标注、导出三组排列；复制为右侧主要操作。撤销、重做和删除根据状态启用，导出时显示进行中并防止重复操作。
- 颜色取样、实际像素尺寸和缩放移到底栏；980 pt 最小窗口宽度下主要操作仍可见，过长状态文字截断并可通过提示查看。
- 绘制工具显示上下文选项，线宽可直接选择，颜色使用文字名称和勾选标记区分选中状态。
- 设置按快捷键和保存位置分组，支持附属于设置窗口的系统文件夹选择器，保留明确的保存设置操作。设置窗口禁用最小化/最大化，内容仍可滚动。
- 应用菜单提供设置、文件、编辑、标注和显示命令。Command-Comma 打开设置；Command-Plus/Minus 缩放，Command-0 恢复实际大小，Command-Shift-C 显示标注颜色。
- 标准编辑菜单在画布复制图像，在标注文本框复制文字；Tab 仅用于焦点导航，复制颜色改用明确按钮。快捷键录入支持 Tab 到达和 Return/Space 激活。
- 保留复制成功关闭、Esc 关闭窗口、启动自动申请权限的既有约定。

## 验证

- 980/1240 pt 工具栏边界、明暗界面预览、设置页面溢出滚动。
- 线宽/颜色选择、标准缩放快捷键、快捷键录入的纯键盘操作。
- 文本复制与图像复制的区分、原生编辑菜单命令、Tab 导航、导出期间防重复提交。
- 设置未更改时不启用保存，非法保存路径保持原配置并显示错误。

无障碍标签与键盘行为已做自动回归；完整 VoiceOver 和系统高对比度体验仍需实机人工验收。

## Liquid Glass

编辑器和设置窗口使用 MyGo 的 VibrancyGlass，在 macOS 26+ 接入系统 NSGlassEffectView。工具栏和底栏透出原生材质；截图及棋盘格仍不透明。设置卡片使用半透明表面，主要按钮和图标选中态采用圆润轮廓。macOS 14/15 由 MyGo 回退到系统 NSVisualEffectView。

框选浮层必须显示冻结的屏幕，提示不能透出实时桌面，因此底部提示与尺寸胶囊使用 MyGo glass 材质，采样窗口内的冻结截图。这些小范围材质不使用持续动画。拖动期间提示变为非交互，避免吞掉鼠标松开事件；提示不进入导出图像。

启用系统“减少透明度”或“增强对比度”时，界面恢复不透明表面。减少透明度从 NSWorkspace 通知更新的原子缓存读取；绘制路径不重复调用 AppKit。

截图提示按框选状态变化；编辑器提示按选择、裁切、箭头、画笔、文字等工具变化。操作结果和错误优先于工具提示，切换工具后恢复该工具的说明。

## 窗口截图

截图浮层底部提示增加“截取窗口”按钮和 **W** 快捷键；菜单栏图标右键菜单与“文件”菜单也提供“截取窗口”入口，保持同一功能在鼠标和键盘上都能发现。

窗口模式沿用冻结画面，悬停窗口恢复原亮度并描边，其余区域遮暗，尺寸胶囊显示该窗口的实际像素。底部提示显示应用名和窗口标题，提供“返回框选”与“取消”；**Enter** / **⌘C** 与点击等效。窗口列表排除本进程浮层、菜单栏、Dock、过小窗口和不可共享窗口；列表或采集失败时提示标题使用错误色，仍可返回框选或取消。窗口模式不改变浮层的无边框、非激活面板和屏幕完整覆盖行为。

原生验证除图像和剪贴板外，还检查编辑器与设置窗口的 AppKit 视图层级，确认实际系统玻璃材质已安装。Headless PNG 无法包含窗口下方的 AppKit 合成玻璃，不能将透明 PNG 当作系统材质效果的实机截图。
