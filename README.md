<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="mygo/internal/app/brandassets/app-style2-dark.png">
  <img src="mygo/internal/app/brandassets/app-style2.png" alt="gode 棋盘图标" width="104" height="104">
</picture>

<h1>gode</h1>

**面向日常开发的原生代码编辑器**

用 Go 和 [MyGo](https://mygo.run/zh) 构建，不使用 WebView。<br>
在同一个工作台里编辑代码、查看 Git 变更、运行终端。

[**下载最新版**](https://github.com/pizixi/gode/releases/latest) · [版本与更新记录](https://github.com/pizixi/gode/releases) · [界面设计](docs/design/index.html)

[![版本](https://img.shields.io/github/v/release/pizixi/gode?label=版本&color=2563eb)](https://github.com/pizixi/gode/releases/latest)
![平台：macOS、Windows 和 Linux 预览](https://img.shields.io/badge/平台-macOS%20%7C%20Windows%20%7C%20Linux%20预览-334155)
![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
[![MyGo 原生界面](https://img.shields.io/badge/UI-MyGo%20原生-EA580C)](https://mygo.run/zh)
[![Awesome MyGo 收录](https://img.shields.io/badge/收录-Awesome%20MyGo-EA580C)](https://awesomemygo.dev/apps/gode)
[![GPL-3.0 许可证](https://img.shields.io/badge/许可证-GPL--3.0-2563eb)](LICENSE)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshot-dark.png">
  <img src="docs/screenshot.png" alt="gode 工作台：文件树、Rust 编辑器与集成终端" width="900">
</picture>

[亮色 · 雾霭](docs/screenshot.png) · [暗色 · 极光](docs/screenshot-dark.png)

</div>

> 截图来自实际运行的 Windows 演示窗口，使用 18 px 壁纸模糊，未开启整窗透明。项目与终端输出为演示数据。

## 功能概览

| 功能 | 说明 |
| --- | --- |
| **工作区** | 直接打开文件或目录，或将多个根目录保存为 `.mcworkspace` 工作区。各项目独立恢复标签、分栏和面板布局。 |
| **代码编辑** | 支持语法高亮、折叠、分栏和项目搜索替换。Markdown 默认以「所见即所得」模式打开，保留段内换行并按分栏宽度排版。可点击章节链接跳转，直接编辑正文、代码块和表格，支持任务列表、提示块、脚注和本地图片。编辑区右上角可切换到「源码」或并排编辑，也可在「设置 → 编辑器 → Markdown 默认视图」改为默认打开源码。连接语言服务器后可使用语义补全、自动导入、跳转定义和诊断。 |
| **Git** | 在工作台查看提交图谱与差异，暂存、提交和处理合并冲突。 |
| **集成终端** | 底部和右侧可各自打开多个终端。两处支持跨页拖选与右键复制；TUI 开启鼠标上报时，按住 `Shift` 或 `Alt` 仍可选中文本。 |
| **外观与布局** | 调整主题、布局、壁纸与磨砂效果，也可自定义字号、快捷键和应用图标。 |

## 下载与安装

在 [GitHub Releases](https://github.com/pizixi/gode/releases/latest) 选择对应平台的包：

| 平台 | 下载与使用 |
| --- | --- |
| macOS 13 或更新版本 | 通用 `.dmg` 同时支持 Apple Silicon 和 Intel。打开后将 gode 拖入「应用程序」。 |
| Windows x64（AMD64） | 运行 `gode-setup-…-amd64.exe` 安装，或完整解压 `gode-…-windows-amd64.zip` 后运行 `gode.exe`。 |
| Windows ARM64 | 运行 `gode-setup-…-arm64.exe` 安装，或完整解压 `gode-…-windows-arm64.zip` 后运行 `gode.exe`。 |
| Linux x64（预览） | Debian / Ubuntu 下载 `.deb`，Fedora 等 RPM 系统下载 `.rpm`；也可解压 `gode-…-linux-amd64.tar.gz` 后运行 `gode`。需要 GTK 3。 |

macOS 支持应用内检查更新；Windows 和 Linux 请从发布页手动下载新版。Windows 包未签名，macOS 应用未公证，可用同页的 `SHA256SUMS.txt` 校验下载。Linux 预览版仅验证构建与 GTK 窗口启动，尚未完成桌面功能回归。

## 窗口外观

在「设置 → 外观 → 壁纸与窗口」选择图片或试用示例，调整壁纸模糊（0–24 px）和窗口不透明度（60–100%）。只调整壁纸模糊不会模糊代码文字；整窗半透明会影响整个窗口。支持 PNG、JPEG、WebP、GIF（首帧）、BMP、TIFF；包括常见 8K 壁纸，应用不会改写原图。

大图首次缩放后，在应用数据目录仅缓存当前壁纸的一张缩略纹理（最多约 14.1 MiB）；原图未改变时，重启不再解码整张大图。清除壁纸会清理该缓存，设置备份不包含原路径或图片。

macOS 的原生磨砂即时切换；Windows 11 22H2 或更新版本支持原生磨砂，但不能与整窗半透明同时使用，切换后须退出并重新打开。Linux 支持壁纸模糊，整窗半透明取决于桌面合成器，不提供原生磨砂。已设置壁纸时壁纸优先；系统要求降低透明度时会暂停整窗半透明和磨砂，高对比度模式下壁纸也会隐藏。

用标题栏的右侧面板图标显示面板，再点面板顶部的 `+` 新建终端；也可从「视图 → 在右侧打开终端」直接进入。拖动面板左缘可调整宽度，上限取决于当前工作区；缩窗只暂时收窄，双击分隔线可恢复默认。窄窗口下只覆盖编辑区，不挤占底部面板。面板右侧的 `×` 只隐藏面板，Shell 继续运行；关闭标签才结束对应会话。

选择「视图 → 在右侧显示文件树」，或点击右侧面板顶部的文件夹图标。右键文件夹可在其中新建文件或文件夹；右键文件则建在同级。要建在项目根目录，右键项目标题或树内空白处；多根工作区会让你选择目标文件夹。输入名称后按 `Enter` 创建，按 `Esc` 取消。切回终端或隐藏右侧面板，文件树就回到左侧文件导航。

右侧和底部终端调整宽度后都会重新排列已保留的普通终端输出。自动折行可展开，程序输出的明确换行和 ANSI 样式保留；全屏程序仍按新的字符格尺寸重绘。

在「设置 → 终端 → 回看行数」可为新终端设置 500–50,000 行历史，默认 10,000。按回车或点「应用」才生效；不会截断已打开会话的历史。长期同时开多个终端时，可以调低这个值。

在 Windows 的任一终端运行 Claude Code 或 Codex 后，可复制截图并按 `Ctrl+V` / `Ctrl+Shift+V`。剪贴板仅有图片时，gode 将粘贴交给 CLI 自己读取；有文本时仍按原方式粘贴文本。

## 工作区诊断

在「设置 → 语言服务 → 工作区扫描文件上限」设置 1–5,000 个候选文件，默认 2,000。回车或点「应用」保存，Esc 撤销输入。`lsp.workspaceDiagLimit` 支持旧版数字字符串和 JSON 整数。到「问题 → 工作区」点「重新检查」使用新上限。

检查从项目清单的前 5,000 个文件中筛选语言服务支持的候选，再应用扫描上限。即使包含 Git 忽略项，也跳过隐藏项和 `node_modules` 等产物目录。这个上限不限制语言服务器返回的全局诊断条数。

## 常用快捷键

按 `Ctrl+P`（macOS：`⌘P`）快速打开文件。输入 `router:18:5`，用方向键选中文件后回车，即可跳到第 18 行第 5 列；只输入 `:18:5` 则在当前文件跳转。

项目内批量替换先预览，再点「执行替换」。报告分别列出实际替换、主动忽略和跳过的数量；有未保存修改或与搜索时版本不一致的文件不会被强行写入。若仍有结果，先看报告里的文件名与原因，按需保存草稿、重新搜索，再预览下一次替换。「停止」不会回滚已经写入的文件。

| 操作 | Windows / Linux | macOS |
| --- | --- | --- |
| 当前分栏的下一个 / 上一个标签 | `Ctrl+Tab` / `Ctrl+Shift+Tab` | `Ctrl+Tab` / `Ctrl+Shift+Tab` |
| 向右 / 向下拆分 | `Ctrl+\` / `Ctrl+Alt+\` | `⌘\` / `⌥⌘\` |
| 项目内替换 / 问题面板 | `Ctrl+Shift+H` / `Ctrl+Shift+M` | `⇧⌘H` / `⇧⌘M` |
| 显隐 / 新建底部终端 | `` Ctrl+` `` / `` Ctrl+Shift+` `` | `` Ctrl+` `` / `` Ctrl+Shift+` `` |
| 移动行 / 复制行 | `Alt+↑/↓` / `Alt+Shift+↑/↓` | `⌥↑/↓` / `⇧⌥↑/↓` |
| 重复选区或当前行 | `Ctrl+Shift+D` | `⇧⌘D` |

在「设置 → 快捷键」可查看更多键位、点击键帽重新录制或恢复默认。编辑区和终端各自处理对应焦点中的命令；已有自定义键位和新增默认键冲突时，优先使用自定义键位。

编辑源码时，输入标识符或 `.` 会请求补全；也可按 `Ctrl+Space`，或从命令面板选择「触发代码补全」。单光标下，若语言服务器（如 Go 的 gopls）为候选提供导入编辑，点击候选或按回车、Tab 会同时补全并导入，一次撤销即可还原。没有语言服务时仍可补全项目符号和当前文件单词，但不会猜测导入路径。

## 从源码构建

需要 Go 1.27.4。使用 Git 的功能需要在系统中安装 Git；语言服务由对应的语言服务器提供。

**Windows（PowerShell）**

```powershell
Set-Location mygo
Remove-Item Env:GOROOT -ErrorAction SilentlyContinue
go build ./...
Set-Location ..
.\scripts\dev.ps1
```

**macOS**

```sh
cd mygo && unset GOROOT
"$(go env GOROOT)/bin/gofmt" -l .
go build ./...
cd ..
scripts/dev.sh
```

用 `scripts/dev.ps1 -Demo` 或 `scripts/dev.sh --demo` 打开沙盒项目；用 `-Real` 或 `--real` 回到真实模式。演示数据不写回真实设置。

本机打包使用 `scripts/package.sh --dmg`（macOS）或 `scripts/package.ps1 -Arch amd64`（Windows ARM64 使用 `-Arch arm64`）。Linux 可在 `mygo/` 下运行 `unset GOROOT; CGO_ENABLED=0 go tool mygo build -platform linux/amd64 -o ../dist`，运行需要 GTK 3。全平台发布在默认分支的 GitHub Actions 中手动运行「发布」工作流，所有包齐全后才创建 Release。

Windows 若只需要二进制，运行 `scripts\build.bat [amd64|arm64]`，省略架构时使用本机架构，产物在 `target/build/windows-<架构>/gode.exe`。此入口复用正式打包的 ConPTY 准备步骤，不生成安装器或 ZIP。

Windows 开发和打包脚本从 NuGet 自动获取已上架的最新[微软 ConPTY](https://www.nuget.org/packages/Microsoft.Windows.Console.ConPTY)（含预览版，同版本号优先稳定版），校验官方 SHA-512 后将对应架构的组件嵌入 `gode.exe`。首次打开终端时，组件释放到 `%LOCALAPPDATA%\gode\conpty` 下并按内容分目录复用；终端不需要联网、预装 Windows Terminal 或保留任何同级 DLL。直接运行 `go build ./...` 不下载此组件；未内嵌或内嵌组件不可用时，编辑器使用系统 ConPTY。

<details>
<summary>调试入口</summary>

- `GODE_PROJECT` 选择工作区，`GODE_HOME` 隔离数据目录，`GODE_THEME` / `GODE_SCHEME` 选择外观，`GODE_WIN_W` / `GODE_WIN_H` 设置窗口尺寸。
- Windows 普通窗口默认用 CPU 渲染以降低启动内存。需要 GPU 加速时，在 PowerShell 中先设置 `$env:MYGO_GPU = '1'` 再启动。Windows 原生磨砂的默认合成路径不变。
- `GODE_SCREEN=settings` 配合 `GODE_TAB=appearance` 直达外观设置。`GODE_ED` 或 `cmd/shot -ed` 可定位到编辑器状态，例如 `closeall`、`refs:demo`、`scope:hover`、`lightbox`。
- `rightpanel:live` 打开真实项目的右侧终端；演示模式可用 `rightpanel:panel`、`rightpanel:grid`、`rightpanel:find`、`rightpanel:empty`、`rightpanel:no-project`、`rightpanel:loading`、`rightpanel:error` 或 `rightpanel:confirm`。
- `rightpanel:reflow`、`termstate:reflow` 使用同一个终端内核演示长历史、中英文混排和宽度重排，不启动 Shell。
- `projectsession:restored` 预览独立项目布局；`projectsession:confirm`、`projectsession:loading`、`projectsession:missing` 和 `projectsession:save-error` 预览切换与恢复状态。
- `winmenu:文件` 预览 Windows 顶栏菜单；`pop:layout`、`pop:notice`、`pop:notice-empty` 预览布局和通知浮层。
- `wallpaper:sample`、`wallpaper:work`、`wallpaper:empty`、`wallpaper:loading`、`wallpaper:error`、`wallpaper:file-limit`、`wallpaper:pixel-limit`、`wallpaper:reduced`、`wallpaper:save-loading`、`wallpaper:save-error` 直达外观状态。`cmd/shot` 是无窗口截图工具，不能验证系统级窗口合成效果。

</details>

## 数据与项目文档

默认数据目录为 macOS、Linux 的 `~/.gode` 或 Windows 的 `%USERPROFILE%\.gode`，也可通过 `GODE_HOME` 覆盖。运行日志位于数据目录下的 `logs/gode.log`，崩溃记录位于 `crashes/`。

工作区文件使用 `.mcworkspace`，设置备份使用 `.mcsettings`。

`settings.json` 和设置备份均接受带或不带 UTF-8 BOM 的 JSON 对象。终端环境变量 `term.env` 只保存在本机，不从备份导入，也不写入新备份；通用设置修改日志只记键名，不记录输入值。已有备份和日志不会被改写。

「设置 → 通用 → 恢复上次的项目与布局」默认开启。编辑器标签、文件树和面板布局按目录或工作区记录在本机 `project-sessions.json`；不写入项目文件。终端只记住标签和名称，重新打开时启动新的 Shell，不恢复旧命令或输出。

开启恢复时，正常关闭主窗口或退出应用会在本机保留打开的未命名标签和正文，重开同一项目后可继续编辑。每个会话最多保留 64 个未命名标签、共 8 MiB 正文。手动关闭已修改的未命名标签仍会确认；关闭恢复、草稿超限或副窗口退出时，不会静默丢弃未保存内容。

- [开发与验证流程](AGENTS.md)
- [实现与性能笔记](docs/dev-notes.md)

许可证：[GPL-3.0](LICENSE)。另见[微软 ConPTY 的 MIT 许可](docs/third-party/conpty-license.txt)。
