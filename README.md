# gode

**gode 是面向 macOS、Windows 和 Linux 的原生代码编辑器。** 使用 Go 和 [MyGo](https://mygo.run/zh) 构建，不依赖 WebView。文件、Git、语言服务与终端集中在同一个工作台。Linux x64 目前为预览版。

[下载最新版](https://github.com/pizixi/gode/releases/latest) · [浏览所有版本](https://github.com/pizixi/gode/releases) · [查看界面设计](docs/design/index.html)

**亮色 · 雾霭**

![gode 亮色主题：文件树、Rust 源码和终端](docs/screenshot.png)

**暗色 · 极光**

![gode 暗色主题：文件树、Rust 源码和终端](docs/screenshot-dark.png)

*从运行中的 Windows 演示窗口捕获，外侧以渐变衬底呈现。两张图均使用 18 px 壁纸模糊，不叠加整窗透明；项目和终端输出为演示数据。*

## 下载与安装

在 [GitHub Releases](https://github.com/pizixi/gode/releases/latest) 选择对应平台的包：

| 平台 | 下载与使用 |
| --- | --- |
| macOS 13 或更新版本 | 通用 `.dmg` 同时支持 Apple Silicon 和 Intel。打开后将 gode 拖入「应用程序」。 |
| Windows x64（AMD64） | 运行 `gode-setup-…-amd64.exe` 安装，或完整解压 `gode-…-windows-amd64.zip` 后运行 `gode.exe`。 |
| Windows ARM64 | 运行 `gode-setup-…-arm64.exe` 安装，或完整解压 `gode-…-windows-arm64.zip` 后运行 `gode.exe`。 |
| Linux x64（预览） | Debian / Ubuntu 下载 `.deb`，Fedora 等 RPM 系统下载 `.rpm`；也可解压 `gode-…-linux-amd64.tar.gz` 后运行 `gode`。需要 GTK 3。 |

Windows 和 Linux 请从发布页手动下载新版。Windows 包未签名，macOS 应用未公证；可用同页的 `SHA256SUMS.txt` 校验下载内容。Linux 预览版仅验证构建与 GTK 窗口启动，尚未完成桌面功能回归。

## 主要功能

- **工作区**：直接打开文件或目录；多根工作区可保存为 `.mcworkspace`。
- **代码编辑**：语法高亮、折叠、分栏、项目搜索与替换、Markdown 预览。连接语言服务器后可使用补全、跳转定义和诊断。
- **Git 与终端**：查看提交图谱和差异，暂存、提交或处理合并冲突；底部集成终端、问题和输出。终端可跨页拖选，选中后右键复制；在启用鼠标上报的 TUI 里，按住 `Shift` 或 `Alt` 可选择终端文字。
- **个性化**：可调整主题、布局、字号、快捷键和应用图标。

## 窗口外观

在「设置 → 外观 → 壁纸与窗口」选择图片或试用示例，调整壁纸模糊（0–24 px）和窗口不透明度（60–100%）。只调整壁纸模糊不会模糊代码文字；整窗半透明会影响整个窗口。支持 PNG、JPEG、WebP、GIF（首帧）、BMP、TIFF；包括常见 8K 壁纸，应用不会改写原图。

macOS 的原生磨砂即时切换；Windows 11 22H2 或更新版本支持原生磨砂，但不能与整窗半透明同时使用，切换后须退出并重新打开。Linux 支持壁纸模糊，整窗半透明取决于桌面合成器，不提供原生磨砂。已设置壁纸时壁纸优先；系统要求降低透明度时会暂停整窗半透明和磨砂，高对比度模式下壁纸也会隐藏。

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
- `GODE_SCREEN=settings` 配合 `GODE_TAB=appearance` 直达外观设置。`GODE_ED` 或 `cmd/shot -ed` 可定位到编辑器状态，例如 `closeall`、`refs:demo`、`scope:hover`、`lightbox`。
- `winmenu:文件` 预览 Windows 顶栏菜单；`pop:layout`、`pop:notice`、`pop:notice-empty` 预览布局和通知浮层。
- `wallpaper:sample`、`wallpaper:work`、`wallpaper:empty`、`wallpaper:loading`、`wallpaper:error`、`wallpaper:file-limit`、`wallpaper:pixel-limit`、`wallpaper:reduced`、`wallpaper:save-loading`、`wallpaper:save-error` 直达外观状态。`cmd/shot` 是无窗口截图工具，不能验证系统级窗口合成效果。

</details>

## 数据与项目文档

默认数据目录为 macOS、Linux 的 `~/.gode` 或 Windows 的 `%USERPROFILE%\.gode`，也可通过 `GODE_HOME` 覆盖。运行日志位于数据目录下的 `logs/gode.log`，崩溃记录位于 `crashes/`。

工作区文件使用 `.mcworkspace`，设置备份使用 `.mcsettings`。

- [开发与验证流程](AGENTS.md)
- [实现与性能笔记](docs/dev-notes.md)

许可证：[GPL-3.0](LICENSE)。另见[微软 ConPTY 的 MIT 许可](docs/third-party/conpty-license.txt)。
