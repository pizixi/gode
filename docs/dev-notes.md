# gode 开发笔记

[AGENTS.md](../AGENTS.md) 定义开发和验证流程。[界面设计稿](design/index.html) 是界面的依据；本页记录仍适用于 gode 的实现要点，不把自动构建或演示数据当作实机测试。

## 工作区和编辑器

- 真实工作区从磁盘读取，Git 操作由 `internal/vcs` 提供；`internal/demo` 的沙盒和内存仓库复用同一套界面。演示和副窗口不能覆盖真实的编辑器恢复状态。
- 批量替换的写入数不同于重搜的剩余数。默认演示中 `src/router.rs` 有 1 处 `match_path`，`tests/router_test.rs` 有 3 处且标签带未保存修改。忽略前者后执行替换，正确结果是写入 0 处、主动忽略 1 处、因草稿跳过 3 处，重搜仍有 4 处。不要为使旧用例通过而写入脏文件。`TestSearchReplaceWritesOnlyConfirmedHitsOnDisk` 另用临时磁盘文件验证确实写入 3 处、剩余 1 处，并核对 BOM、混合行尾和两个分栏的缓冲区。
- 替换串行写盘，每批最多 32 个文件；本批返回的文本累计达到 1 MiB 后先交回界面，因此仍可能多出最后一个文件的体积。每批重新核对打开的标签，用实际写入的内容同步干净缓冲区；重叠编辑走现有磁盘冲突流程，不用过期草稿自动覆盖磁盘。停止在文件读取后和提交写入前检查，不撤销已经进入文件系统的写入。
- 文件树与快速打开的普通磁盘文本先挂标签，再经 `a.bg` 限并发读盘、解码、建缓冲区。分栏共用读取结果，各自保留定位；关闭最后一个使用者会取消尚未开始或后续分块的读取。已经进入系统的单次 IO 不保证立即中断，晚到的结果也不得写回。系统打开文件、会话恢复、LSP 跳转和非文本查看器各自的加载流程不在此变更内。
- 工作区注册表由 `internal/projects` 管理。`project-sessions.json` 按规范化的文件夹路径或工作区 ID 保存布局、已打开的标签、固定状态、光标位置和文件树。旧 `last-editor.json` 及旧布局只迁移给原来的项目。窗口内切换时在后台恢复文件，并取消上个项目未完成的读盘。终端只恢复标签，并按需启动新进程，不恢复旧进程或输出。
- 差异视图区分工作区、暂存区和 HEAD。合并冲突在所有冲突项处理完后写盘并暂存；可以用 `GODE_ED=conflict` 打开演示场景。
- 语言服务器按工作区根目录与服务器组合维护连接。请求先等待已排队的同步完成，结果经主线程应用；未就绪时，本地符号索引仍用于常见导航。
- 快速打开参考 [VS Code 的文件与位置筛选](https://github.com/microsoft/vscode/blob/main/src/vs/workbench/contrib/search/browser/anythingQuickAccess.ts)：分离文件名和行列，只对路径打分。gode 的项目候选上限仍为 5,000，打分时只留前 20 项，同分沿用目录顺序；只改行列时复用排序。显式磁盘路径单独在后台检查，不为它扫描整个项目。
- 参考 [VS Code 设置编辑器的延迟更新](https://github.com/microsoft/vscode/blob/main/src/vs/workbench/contrib/preferences/browser/settingsEditor2.ts)，普通设置文本框只更新内存，用 MyGo 的 `After` 在最后一次输入 350 毫秒后唤醒并提交后台保存。离开设置页提前提交，正常退出补写；其他设置可以把等候中的文本一起写入。回看行数等有独立校验的控件仍须明确应用。
- 缩进参考 [VS Code 的正文采样](https://github.com/microsoft/vscode/blob/main/src/vs/editor/common/model/indentationGuesser.ts)。未设置 `editor.indent` 时使用 MyGo 的 `IndentDetect`，由控件缓存缓冲区样本，不在状态栏逐帧扫描正文。旧值 `0/1/2/3` 仍分别代表两空格、四空格、Tab、八空格；`.editorconfig` 仅覆盖它声明的属性。
- 补全参考 [VS Code 接受候选的实现](https://github.com/microsoft/vscode/blob/main/src/vs/editor/contrib/suggest/browser/suggestController.ts) 和 [LSP 补全协议](https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#textDocument_completion)。有些服务器直接给 `additionalTextEdits`，有些要把原始候选送回 `completionItem/resolve` 才给。只在接受时提交当前文档的文本编辑，不执行候选附带的命令；本地词表不推测导入。
- Windows 终端优先使用内嵌的微软 ConPTY，未内嵌或不可用时使用系统版本；macOS、Linux 使用系统 PTY。按窗口大小同步行列；项目切换时清理旧终端。OSC 133 标记命令边界，便于终端识别命令块。
- Windows 10 的旧版 ConPTY 会用两格存放部分补充平面图标，重绘时在色段末尾补默认底色的空格。用含 `U+F035B`、`U+F04C5` 和 `U+E0B0` 的合成状态栏可对照输出。内嵌 ConPTY 采用字素模式，不在绘制层删空格或拉伸分隔符。`gon-mygo` 使用的 `1.26.261109003-preview` 晚于原先只选择稳定版时取得的 `1.25.261109001`。`scripts/conpty.ps1` 在构建时选已上架的最新版（含预览版），校验 NuGet 目录提供的 SHA-512 后复用下载包。运行时按架构与内容哈希缓存，只在首次启动终端时校验组件，MIT 许可随组件释放。

## 原生界面

- 输入回调从 `c.Services()` 访问剪贴板；构建期的 `*ui.Context` 不能在回调中使用。`Element.Bounds()` 是上一帧数据，当前帧叠层应在 `Draw` 内读取编辑器自己的可见范围。
- 构造输入控件前标识 `c.Key(...)`。`ButtonBase` 与 `kit.RowEl` 默认固定行高且居中，复用时要检查对齐。
- `a.bg` 的工作函数在后台计算，返回的闭包通过 `a.win.Update` 应用到 UI；无窗口测试路径按对应实现同步执行。需要在未来某一时刻重绘而不是播放动画时，用 `c.After` 安排一次唤醒。
- 启动时先 `SetLanguages("zh-Hans")` 再 `SetLocale("zh-Hans")`。只设置语言环境时，缺少翻译目录的应用会保留默认语言。
- Windows 安装器、可执行文件和任务栏使用同一份棋盘图标资源，不再注册托盘。macOS 保留 Dock 和访达图标，运行时从内嵌素材读取。
- Windows 原生磨砂和整窗透明用不同的合成路径，切换后需重新打开窗口程序；已选壁纸优先绘制。壁纸解码和模糊在后台处理，检测到高对比度时不显示壁纸。

## 性能排查

- 工作区有界读取：Windows x64、Go 1.27.4，用 `go test -run '^$' -bench '^BenchmarkReadWorkspaceText$' -benchmem -benchtime=350ms -count=5 ./internal/workspace` 对比 `ceecef1` 的读取方法与按长度预分配的方法。同一临时文件重复读取，8 MiB 的五轮中位数从 6.32 ms、24.28 MiB 分配降到 3.35 ms、8.03 MiB 分配；1 MiB 从 0.62 ms、3.13 MiB 降到 0.33 ms、1.03 MiB。这是热文件读取微基准，不是峰值工作集、冷启动或点击到首帧时间。文件在检查大小后变长仍校验实际字节数。
- 构建替换范围：Windows x64、Go 1.27.4，在已有的 200 个文件、20,000 处命中上运行 `go test -run '^$' -bench '^BenchmarkSearchReplacePlan$' -benchmem -benchtime=250ms -count=3 ./internal/app`。无忽略项时直接复用只读结果，三轮均为 0 B、0 次分配；忽略一处时只复制文件清单和受影响文件的命中切片，三轮均为 24 KiB、2 次分配。此基准不计搜索、绘制预览或磁盘写入。

- 先看 `logs/gode.log` 的 `构建界面` 慢帧、慢操作与卡死看门狗；崩溃记录在 `crashes/`。要区分磁盘、Git / LSP 子进程和绘制成本，不把耗时工作移回界面线程。
- 大文件曾因括号深度只缓存定稿行而重复分词。`ide_brackets.go` 暂存未定稿行，编辑或词法定稿时截断对应后缀，避免同一段落反复扫描。
- Windows 终端按当前绘制裁剪区遍历可见行，合并同色 ANSI 背景。各终端标签共用有上限的字形缓存，字体变更时重建；选择、高亮和主题切换不重新整形。普通 ASCII 快照不另外存每格的宽度。
- 私用区图标的排版宽度不等于可见轮廓。Windows 网格复用小幅离屏画布，在后台按批测量已回退的实际字形；缓存后优先平移，放不下时按宽高限制中较小的倍率等比缩小，避免把圆形图标压扁。格宽、ANSI 底色和复制内容不变。
- TUI 同步刷新（DEC 2026）保留标记前的完整网格与历史；协议应答和输入模式仍走实时仿真器。快照与输出批次共用一把锁，VT 回调不能再获取这把锁。历史样式段转换后复用，冻结帧只取标记前的快照。没有结束标记时界面在 200 毫秒后重取快照。缩放先改网格，释放画面锁后再调用 PTY。用真实模式 `GODE_ED=termstate:live` 打开终端可复现。
- 普通终端历史重排由 `mygo/third_party/charmbracelet-vt` 提供：软换行标记随格移动，宽字符按占格整体换行，重排时不按新物理行数淘汰旧输出。回看容量按显式换行与格数计量，新输出才触发淘汰。画面用重排行号映射保持浏览位置；备用屏幕不参与文本重排。用 `GODE_ED=rightpanel:reflow` 或 `termstate:reflow` 可加载同一内核生成的演示历史。
- `ide_minimap.go` 分别复用 Git、同词和查找结果；缓存以缓冲区版本、光标词、查询词与大小写选项为依据。静止时只在滑块到期后唤醒，保留三秒自动隐藏和常驻选项。界面回归与性能数值尚未实测。
- `project_sessions.go` 在视图刷新时按间隔检查项目会话，未改变不写盘。布局和标签合为一次后台原子保存，退出时同步补写最新快照；较旧的后台任务不能覆盖它。
- 真实启动跳过演示文件系统、Git 状态与终端示例行的构造。判断内嵌图标是否存在只读元数据，不复制整张 PNG。底部多终端标题按标签顺序计算一次，保留原有命名顺序，不递归重读前面的会话。耗时和内存变化未量化。
- Windows 启动内存排查：独立数据目录、1280×800 的空工作台对照中，MyGo 的 Direct3D 路径使工作集峰值约为 110 MiB，空闲后约为 59 MiB；用 CPU 渲染时峰值约为 40 MiB。同期 Go 堆只有数 MiB。普通窗口因此默认走 CPU 渲染，框架在首帧选定路径后恢复进程环境。不强制清空工作集或触发垃圾回收；原生磨砂与外部指定的 `MYGO_GPU` 保持原路径。
- 8K 壁纸对照：Windows x64、1280×800、普通窗口、不打开项目或标签，选用 7680×3523 JPEG 并启用模糊。源码原路径两次启动的工作集峰值为 136.5–136.8 MiB；复用本机缩略纹理的两次启动均为 58.9 MiB，首 7 秒进程 CPU 时间从 1.14–1.27 秒降到 0.47–0.53 秒。首次缩放峰值仍约 137 MiB；损坏缓存会重新解码并重建。以上为隔离配置下的进程采样，不是窗口交互测试。

## Markdown 与维护

- 只读视图使用 MyGo 的 `ui/markdown`；所见即所得使用 `richtext`，不会与只读解析共享 AST。复杂 HTML、脚注等不宜往返编辑时保留只读入口。
- 混排先由 CommonMark 区分正文、HTML、代码，再将支持的顶层 HTML 结构映射到只读展示文本，不改文件缓冲区。`details` 的正文始终参与整篇解析；只在绘制时隐藏引用容器的子块，因此跨折叠段的引用定义仍有效。这里不是浏览器：不执行脚本或加载样式表，无法识别的结构保留文本或源码。
- 普通图片、链接包图与 `picture` 共用文档图片加载器。只接受所属工作区内的相对路径；窗口按可见区前后 160 DIP 预取，最多同时解码 2 张，缓存最多 64 项、按 64 MiB 预览尺寸预算回收。该预算不是进程内存上限。可对照演示项目中的 `docs/ops/交接手册.md` 与 `docs/ops/changes.markdown`，不依赖 README 的排版或徽章域名。
- `internal/mdcompat` 归一处理换行、零宽字符、常见 emoji 短码及表格前的空行，不改动围栏代码正文。升级解析器时同时看预览与源文件的保存结果。
- macOS 打包使用 `git apply` 校验并应用 `mygo/_patches/` 的 MyGo 补丁，避免平台自带 `patch` 的解析差异。严格模式遇到上下文不匹配时输出补丁日志并停在打包阶段。更新 MyGo 后重新核对补丁，不能静默覆盖与当前上游不匹配的文件。
- macOS 更新源保持 `appcast.json` 的平铺字段和 `stable` 条目。`update.Runner.Run` 在 `a.bg` 内同步运行；不要用异步 `Start` 紧接着取消同一个上下文。Windows 当前不自动更新，从发布页手动下载。
- 全平台发布优先读取 `docs/releases/v<版本>.md` 的更新条目；未提供时汇总上一版本标签之后的提交。GitHub Release 与 macOS 更新源使用同一份说明。
- `scripts/mygo-dragtrace.patch` 仅用于调查 macOS 原生拖动与框架回退的窗口坐标，不随正式版应用。排查时使用独立的 MyGo 副本和本机 `go.work`，不修改模块缓存。

## 编辑器与文件树微基准（`ac925d9`）

Windows x64、Go 1.27.4、Xeon E3-1240 V2。`go test -run '^$' -bench '^Benchmark(EditorWordHighlights|MinimapLongLine|TreeFilter)$' -benchmem -benchtime=350ms -count=5 -cpu=1 ./internal/app`。对照 `437420f` 时用 `go test -overlay` 挂入同一份 `editor_optimization_bench_test.go`。以下为各五轮中位数，分配量为每次操作的堆分配字节数，不是进程常驻内存。

| 场景 | 耗时：优化前 → 本轮 | 分配：优化前 → 本轮（B/op） |
| --- | ---: | ---: |
| 10,000 行、100 处同词，光标不动，重复构建正文装饰 | 40.245 ms → 1.000 µs | 248,177 → 0 |
| 同一正文，交替切换两个光标词 | 40.318 ms → 0.591 ms | 248,324 → 3,348 |
| 256 KiB 单行，迷你地图重绘 | 5.624 ms → 17.802 µs | 14,340,216 → 272 |
| 5,000 条项目路径，交替过滤 .go 与 .rs | 1.553 ms → 0.551 ms | 458,260 → 244,432 |
| 过滤后 500 项，重绘文件树 | 3.290 ms → 0.219 ms | 32,432 → 1,616 |

前三项不计文件打开和语言服务。迷你地图关闭作用域并选中一个字节，隔离同词扫描；过滤用预先枚举的内存清单。重绘由 MyGo `ui.Tester` 在无窗口环境预热后执行，不能推算整机帧率或真实输入延迟。仅虚拟化后，交替过滤曾增加到 586,520 B/op，随后按命中数预分配，复测得到表中结果。

## Windows 集中验证（2026-12-12）

- Windows x64、Go 1.27.4。工具链 `gofmt -l .` 无输出，`go build ./...`、`go vet ./...` 通过。`node --check` 逐个检查设计稿 `app.js`、`ide.js`、`status.js` 通过。
- 首次按系统默认 Git 配置运行时，`internal/vcs` 另有三项失败，涉及提交身份和换行。复跑仅在测试进程里设置 Git 测试身份、`core.autocrlf=false` 和独立的 `GODE_HOME`，不修改用户配置。相同条件下，对照 `437420f` 与本轮的 `go test -count=1 ./...`：均为 15 个包通过、7 个包无用例、3 个包失败；失败的顶层用例由 35 项变为 32 项。余下 32 项在基线均有同名失败，不能据此断言每项根因相同。
- 余下失败分布：`internal/app` 24 项（包括临时目录占用、平台相关界面断言、终端和工作台交互），`internal/lsp` 3 项（路径 URI、Node 版本排序、归档路径校验），`internal/term` 5 项（依赖 `/bin/sh`）。本轮修正了外观设置回归用例过时的滚动位置，工作区诊断的两项忽略规则测试也不再启动真实语言服务器。
- 设置 `CGO_ENABLED=1`，用 `go test -race -ldflags=-linkmode=external -count=1` 对 `internal/app`、`internal/lsp`、`internal/search`、`internal/prefs` 和 `internal/workspace` 的相关用例做聚焦检查：81 个顶层用例通过，无跳过。覆盖设置保存与重启失败、过滤导航、目录搜索和替换、长行与同词高亮、扫描上限、取消请求和迟到回传。语言服务取消测试使用本地模拟连接。未对全仓执行竞态检查。
- 全量测试未通过，未启动开发版、未使用 computer use 点击或截图。真实窗口交互未测试。

## Windows 集中验证（`2ba5cec`）

- Windows x64、Go 1.27.4：工具链的 `gofmt -l .` 无输出，`go vet ./...`、`go build ./...` 通过。以隔离的 `GODE_HOME` 及测试专用 Git 配置（身份和 `core.autocrlf=false`）运行 `go test -count=1 ./...`：15 个包通过，7 个包无用例，3 个包失败；没有跳过应用包。
- 文件打开的排队取消、迟到结果、跨分栏共享、失败重试、编码和超限分流，以及 Windows 多根演示工作区已有自动回归。日志包连续两轮通过。竞态检查在 PowerShell 中设置 `$env:CGO_ENABLED='1'` 后运行 `go test -race -ldflags=-linkmode=external -count=1 -run 'Test(TextOpen|CancelableFileRead|ReadSizedText|ScopeHoverOverCursorAncestor|ChangingLogReleasesPreviousFile|LogLineFormat|Rotation|PaletteFilePosition|TermStartUsesBounded|ImportPatchReportsFailures)' ./internal/app ./internal/workspace ./internal/diag ./internal/prefs`，四个包的选定用例均通过。本机默认链接的竞态测试程序未能启动，显式外部链接可运行。
- 尚未通过的包：`internal/app`（包括项目替换、外部文件临时目录占用、设置及终端交互），`internal/lsp`（文件 URI、Node 版本目录排序、归档路径校验），`internal/term`（五项集成测试硬编码 `/bin/sh`）。旧提交 `1ed5c7b` 上也复现了项目替换、外部文件清理、命令面板说明搜索、URI 往返和 Shell 启动等失败；未逐个归因全部失败。全量未绿，本轮未启动开发版做 computer use 实测，也没有窗口截图。
- 后续项目替换复测：原 `TestSearchReplaceAll` 及新增的真实临时目录写入、停止、跳过草稿、版本变化、中途打开与编辑、切换项目用例已通过。相关用例在 `internal/app`、`internal/search`、`internal/workspace` 三包通过外部链接 `-race` 检查。再次全量运行仍是 15 个包通过、7 个包无用例、上述 3 个包失败，失败列表中已不再有 `TestSearchReplaceAll`。未做 computer use 窗口验证。
