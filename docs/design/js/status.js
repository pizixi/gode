(() => {
  const treeType = ['文件图标与中英混排', '参考 Bearded Icons 的扁平彩色风格，复用内置 Material Icon Theme。文件名优先，其次按最长复合扩展名；文件夹按名称和开合状态区分。树中使用 16 px 图标与 6 px 间距，标签使用 14 px。中性色跟随主题，关闭「彩色文件图标」后回到线条图标。文件名用系统比例字体，英文 13.5 px、全大写主名 13 px、中日韩文字 12.5 px，共用基线。过滤只变色并加下划线，选中不改字宽；保留省略、悬停全名与 Git 标记。预览：#page=work&amp;tree-type=1，可加 &amp;tree-filter=api 或 &amp;file-icons=mono。演示：GODE_DEMO_STRESS=1，GODE_ED=open:samples/names/apiClient.ts,expand:samples;samples/names。', '已实现 · 未实机测试'];
  const markdownMode = ['Markdown 所见即所得', '未设置偏好时，.md、.markdown 和 .mdc 默认以所见即所得模式打开。面包屑右侧「所见即所得／源码」和命令面板只切换当前标签，设置 → 编辑器和标签栏更多菜单可更改默认视图。正文、引用、列表续行按源码换行，空行分段，代码块和表格保留原格式。仅切换视图不改写缓冲区。设计稿 #page=work&amp;markdown=guide，可加 &amp;tab-menu=1。设置 #page=editor-settings&amp;md-default=source。演示 GODE_ED=open:docs/markdown-guide.md,md:wysiwyg，追加 md:src 查看源码。', '已实现 · 未测试'];
  const treeSync = ['文件树自动更新', '终端或其他程序新建、移动、重命名、删除文件后，左右共用的文件树自动更新。成批变更合并处理，保留展开、选中、过滤和正在输入的名称；手动刷新仍可用。系统监听不可用时，在显示文件树时低频核对。预览：#page=work&amp;tree-sync=created、renamed、deleted 或 scanning；演示版：GODE_ED=tree-sync:created、renamed 或 deleted。', '已实现 · 未实机测试'];
  const treeFilterNav = ['过滤结果导航', '过滤时按文件树顺序显示命中文件与祖先目录，只构建视口附近的行。↑↓ 跳过目录、循环选中文件并滚入视口，不自动打开。没有选中命中文件时，↓ 从首项开始，↑ 从末项开始。清空、关闭过滤或开始新建与重命名时释放过滤索引。预览：#page=work&amp;tree-filter=rs，演示版：GODE_ED=treefilter:rs。', '已实现 · Windows x64 过滤回归与微基准通过，未实机测试'];
  const sideScroll = ['左侧栏滚动条', '文件、搜索与源代码管理的滚动轨道贴侧栏右缘；可交互行在滚动区内仍可悬停高亮，高亮和按钮不伸入轨道，标题与拖拽行为不变。预览：#page=work&amp;side-scroll=1。', '已实现 · 未实机测试'];
  const treeContext = ['文件树右键新建', '参考 VS Code 资源管理器，将新建文件和文件夹置于菜单开头。右键文件夹在其中新建，右键文件在同级新建；右键项目标题或树内空白在根目录新建，不使用之前的选中项。多根工作区先选目标文件夹。右键不会打开文件或展开目录。Enter 创建，Esc 取消；只读或正在创建时禁用新建。行菜单保留重命名、删除、复制路径等原有操作。设计稿预览新建分组：#page=right-panel&amp;right=files&amp;tree-context=folder、file、root 或 workspace；可加 &amp;tree-readonly=1 或 &amp;tree-create=pending。辅助入口：cmd/shot -ed rightpanel:files -context ROUTER-DEMO。', '已实现 · 未实机测试'];
  const compactToolbar = ['精简工作台顶栏', '前进与后退沿用原有行为，不在按钮后重复显示项目目录；中间留空以便拖动窗口。在右侧工具组用同尺寸的放大镜打开命令面板，悬停显示用途和当前快捷键，窄窗保留该入口。目录仍可在文件树与系统窗口标题查看。预览：#page=title-menus&amp;menu=none，可加 &amp;narrow=1；演示版：GODE_ED=palette-mode:all。', '已实现 · 未实机测试'];
  const saveBefore = ['保存后关闭或切换', '关闭标签、编辑器组、窗口或切换项目时，列出需要确认的未保存文件，可取消、丢弃或保存后继续。正常退出时，可随会话恢复的未命名标签不列入确认。后台逐个保存，保存失败停在原处，显示路径和原因。预览：#page=work&amp;project-session=confirm、confirm-tab、confirm-group、confirm-saving 或 confirm-error。演示版：GODE_ED=projectsession:对应状态。', '已实现 · 未实机测试'];
  const work = [
    ['Markdown 链接图片灯箱', '打开本地图片链接时在后台读取原图。灯箱只保留当前图片，切换或关闭后释放旧图，重新打开会读取磁盘上的新内容。加载失败可打开所在文件夹。', '已实现 · 未实机测试'],
    ['Markdown 表格批量粘贴', '点击目标格后粘贴以制表符分列的数据，从当前格向右、向下填写，按需补齐行列。粘贴可取消，列数不一致或超出文档的 2048 格限制时不改原表。成功后定位到末格，可一步撤销。本来不含制表符的文字仍在当前格中编辑。设计稿 #page=work&amp;table-preview=md&amp;md-grid=pasted、pasting 或 paste-error。演示 GODE_ED=open:docs/api.md,md:table-pasted，可改用 md:table-pasting 或 md:table-paste-error。', '已实现 · 未测试'],
    ['Markdown 表格编辑', '点单元格输入，Tab 横向、Enter 纵向，按住 Shift 反向，末格或末行前进时追加一行，Esc 取消本格修改。列头和行尾菜单支持插入、移动、删除及设置列对齐。右键任意单元格可查看全文、复制并操作行列。右上角复制原表 Markdown。新增或移动后聚焦目标，结构修改可就地撤销。普通输入只替换本格内容。表格铺满正文宽度，行高随内容换行撑开。宽表单独横向滚动，添加行列的工具栏始终位于网格下方。设计稿 #page=work&amp;table-preview=md，可加 &amp;md-grid=edit、row、col、wide 或 empty。演示 GODE_ED=open:docs/api.md,md:table-edit，可改用 md:table-row、md:table-col、md:table-wide 或 md:table-empty。', '已实现 · Windows x64 开发版已实测普通表格、空表、长文本换行、宽表滚动、混排文档、分栏同步、输入换格、取消、增删行列和撤销。macOS 与 Linux 未测试'],
    ['代码块语言', '所见即所得模式下点击围栏语言或「纯文本」即可搜索语言、输入别名或自定义标记。↑↓ 选择，Enter 确认，Esc 或失焦取消。切换后更新高亮，可撤销最近一次切换。保留正文、围栏和附加参数。粘贴包含结束标记的示例时自动加长外层围栏。只读、HTML 代码和未闭合围栏只显示名称。设计稿 #page=work&amp;markdown=guide&amp;md-language=，也可传 py、custom-lang 或 bad%20name。演示 GODE_ED=open:docs/markdown-guide.md,md:language，可改用 md:language-custom、md:language-error 或 md:language-changed。', '已实现 · 未测试'],
    ['符号链接保存回归', 'Windows 可创建符号链接时也检查保存后保留链接并更新目标正文。', '已实现 · 未实机测试'],
    ['最近使用的标签', '可在标签栏更多菜单开启「按最近使用顺序切换标签」，只在焦点组内循环，按住 Ctrl 连续切换时保持初始顺序。默认按标签栏顺序。#page=work&amp;tab-menu=1，演示 GODE_ED=recent-tabs。', '已实现 · 未实机测试'],
    ['专注模式', '命令面板进入专注模式，临时收起导航、右侧和底部面板。状态栏「退出专注」或同一命令恢复原布局，保留终端会话。#page=work&amp;zen=1，演示 GODE_ED=zen。', '已实现 · 未实机测试'],
    ['Markdown 并排编辑', '从命令面板或面包屑打开并排编辑。源码和所见即所得视图共用同一个缓冲区，初始焦点在源码侧。#page=work&amp;markdown=split，演示 GODE_ED=open:README.md,md:split。', '已实现 · 未实机测试'],
    ['Markdown 格式提示', '预览时复用已排版的正文，跳过能原样写回的段落。仅对有差异的块检查标记能否还原，提示可能改变写法的段落数。', '已实现 · 未实机测试'],
    ['Markdown 段落编辑', '跨段引用等区块进入可见区域前再创建右侧「编辑此段」按钮，保留已聚焦的按钮和打开的段落编辑器。', '已实现 · 未实机测试'],
    ['Markdown 文档图片', '关闭标签或替换预览时释放该文档独有的图片缓存，忽略已失效的解码结果。另一分栏的预览保留自己的图片。', '已实现 · 未实机测试'],
    ['Markdown 源码切换', '只切换视图时复用排版，源码变化后释放本标签已过期的预览。并排编辑时另一侧继续按最新正文刷新。', '已实现 · 未实机测试'],
    ['Markdown 所见即所得编辑保留标记', '修改文字时，尽量保留自动链接、链接外层的强调、列表符和编号。提示按仍可能改变写法的段落计数，可切换到源码编辑或关闭提示，只读文档不提示。示例中列表和加粗链接可以保留，用等号下划线表示的标题仍会提示。#page=work&amp;markdown=markers，演示 GODE_ED=open:docs/markdown-markers.md,md:wysiwyg。', '已实现 · 链接写回已用实际文档比对，未实机测试'],
    ['调试器路径', '设置 → 语言服务 → Go 调试可指定本机 Delve 的绝对路径。版本不兼容时在输出面板给出下一步。#page=lsp-settings。', '已实现 · 未实机测试'],
    ['Go 调试', '在项目内的 Go 源文件用 F9 切换行断点，F5 调试当前包或继续执行。输出 → Go 任务提供暂停、继续、单步、进入、跳出和停止。使用本机 dlv dap，项目切换结束调试。#page=work&amp;go-debug=running、paused、error、done，演示 GODE_ED=go-debug:对应状态。', '已实现 · Windows x64 使用 Delve 1.27.2 的断点与单步集成测试通过，窗口未实测'],
    ['Go 构建与测试', '通过命令面板或输出 → Go 任务执行当前模块的构建和测试。在输出查看结果，可停止和重新执行。#page=work&amp;go-task=running、success、failure、canceled、empty。演示 GODE_ED=go-task:对应状态。', '已实现 · 未实机测试'],
    ['当前项目设置', '编辑器设置末尾为当前目录或多根工作区指定自动保存、保存时格式化、CodeLens、文件嵌套和本地历史的偏好。选择跟随全局可移除覆盖。#page=editor-settings&amp;project-options=1，演示 GODE_ED=project-options。', '已实现 · 未实机测试'],
    ['Git 行内差异', '点击 UTF-8 无 BOM 文本的行号槽改动标记，在编辑器中查看该块。按暂存区版本核对后暂存，恢复会修改当前缓冲区，可撤销。Esc 关闭。#page=work&amp;inline-diff=show、loading、error，演示 GODE_ED=inline-diff:对应状态。', '已实现 · 未实机测试'],
    ['嵌套关联文件', '文件树更多菜单可启用同目录关联文件分组，主文件右侧按钮展开子项，文件名照常打开。过滤和重命名显示原路径。#page=work&amp;tree-nesting=open 或 closed，演示 GODE_ED=tree-nesting:open 或 tree-nesting:closed。', '已实现 · 未实机测试'],
    ['时间线本地历史', '时间线筛选按钮切换 Git 和本地历史。打开旧版本可比较差异，恢复放入当前缓冲区并支持撤销。真实主窗口普通保存和项目替换成功时，在本机保留修改前的文本。每版至多 2 MiB，连续保存合并 30 秒，每文件 20 版，总预算 64 MiB。#page=work&amp;history=list、restore、empty、loading、error。演示 GODE_ED=timeline:local、local-restore、local-empty、local-loading、local-error。', '已实现 · 未实机测试'],
    ['平台与工作区回归', '按平台核对更新提示、字体安装提示和系统文件管理器名称。工作区列表从「添加项目或工作区」弹层操作，提交向导包含有改动的嵌套仓库。', '已实现 · 未实机测试'],
    ['工作台交互回归', '欢迎页可双击卡片外的空白处新建未命名文件，命令面板的多光标操作使用现有代码和编辑图标。', '已实现 · 未实机测试'],
    ['语言工具路径', 'Windows 按系统路径解析语言服务文件，识别 Node 版本目录。安装包检查绝对链接与越界路径。', '已实现 · 未实机测试'],
    ['文件名精确匹配', '快速打开以完整路径、完整文件名、模糊匹配的顺序优先定位。文件名附加 @符号 时沿用此顺序。', '已实现 · 未实机测试'],
    ['快速打开符号和命令', '空输入按最近访问排序，输入 @名称 定位当前文件符号、文件名@名称 定位命中文件的符号、#名称 查找工作区本地符号、>名称 执行命令。工作区最多索引 600 个源码文件、20,000 个声明。查看 #page=work&amp;palette=files&amp;palette-query=router@match，演示 GODE_ED=palette-mode:symbols 或 palette-mode:workspace-symbols。', '已实现 · 未实机测试'],
    ['分栏标签', '单栏和分栏复用同一标签条，每组独立横向滚动，溢出时显示组内全部标签。激活标签跟随滚动，非焦点组减弱强调。默认仅显示文件名，可在标签栏更多菜单开启「同名标签显示目录」。预览 #page=work&amp;split-tabs=1，演示 GODE_ED=split-tabs。', '已实现 · 未实机测试'],
    ['关闭分栏最后一个标签', '左右或上下拆分后，任一组的最后一个标签关闭时自动收起该组，另一组保留当前标签和编辑状态并填满编辑区。标签菜单批量关闭只作用于焦点组。取消关闭或保存失败时保留原布局。预览 #page=work&amp;split-tabs=close，点击任一栏标签的关闭按钮。演示 GODE_ED=closeall,open:src/router.rs,split-tabs:close。', '已实现 · 未实机测试'],
    ['Windows 子进程采样', '性能概览按需列出当前进程的子孙进程、工作集和两次采样之间的 CPU 用量，按工作集排序，首次采样的 CPU 显示横线。', '已实现 · 未实机测试'],
    ['CodeLens 与本地引用', '开启 CodeLens 后仅在视口附近统计声明的引用与测试，正文变化后后台更新。引用面板、悬停与定义跳转使用打开文件的快照。', '已实现 · 未实机测试'],
    ['Git 基线、追溯和时间线', '基线按访问顺序和总字节数淘汰。行内追溯优先读取作者和提交信息，打开时间线和历史查询时按需加载完整记录。切换项目清理缓存。', '已实现 · 未实机测试'],
    ['语言服务资源释放与定位', '编辑器、状态栏和大纲复用后台查找的项目根。最后一个分栏关闭文件时通知服务器，逐个打开扫描的临时文档留出诊断回传时间。大纲按当前文档版本定位符号名称和完整范围。', '已实现 · 未实机测试'],
    ['长行与大选区', '超过 64 KiB 的行前缀或选区在后台统计，等待时状态栏显示「列 …」。', '已实现 · 未实机测试'],
    ['行列与选区', '状态栏左侧为仓库与问题，右侧为光标、缩进、编码与语言。中文、组合字符和表情按字素计列，Tab 对齐到缩进宽度。转到行输入时预览，Esc 恢复。#page=work&amp;selection=1 或 goto=1。开发版 GODE_ED=gotoline:17:12 或 select:17:12-17:22。', '已实现 · 未实机测试'],
    ['符号重命名与预览', 'F2 输入名称，Ctrl/⌘+Enter 预览，跨文件自动预览。请求前同步同一语言服务已打开的草稿，核对返回的文档版本与重复路径。服务不可用或拒绝时，可转到项目搜索逐项核对。命令面板可撤销缓冲区与版本仍匹配的跨文件重命名。#page=work&amp;symbol-rename=input、preview、unavailable。演示 GODE_ED=open:src/router.rs,cursor:23:4,rename:preview 或 rename:unavailable。', '已实现 · 未实机测试'],
    ['编辑器右侧滚动', '迷你地图贴齐分栏右缘，整张地图可点击、拖动和滚动。视口直接在缩略代码上浅色标出，滚动后显示 3 秒，悬停、拖动或选择常驻时保持显示。Git 改动、查找、同词、诊断和光标按行标在地图内。关闭地图或分栏窄于 600 px 时正文铺满分栏。长行支持底部横向拖动。预览 #page=work&amp;editor-scroll=active 或 compact。演示版 GODE_ED=open:edge/big_source.go,scroll:3000，长行可用 open:edge/wrap_scroll.ts。', '已实现 · 未测试'],
    ['本地符号索引', '并列声明不反复回扫已结束的作用域。大文件中稀疏的符号仅保留名称、类型与签名等索引数据。未打开文件仍以 400 KiB 为单文件读取上限，正文缓存总预算 16 MiB，超过预算仍可查找。打开的文件优先使用当前缓冲区。', '已实现 · 未测试'],
    ['关闭标签后的资源释放', '关闭标签、替换预览或关闭分栏时移除旧标签的引用并取消不再使用的读取。其他分栏仍在使用的文本加载和共享缓冲区不受影响。最近关闭记录只保留路径。', '已实现 · 未测试'],
    ['性能概览与趋势', '帧耗时的三个分位数共用一次排序。采样和时间范围不变时复用曲线数据，悬停时按指针位置定位采样点，不逐点创建控件。保留十字线、数值浮卡与演示标识。', '已实现 · 未测试'],
    ['诊断日志查看与复制', '在后台从当前日志文件末尾读取最近 80 行，搜索、模块和级别筛选复用这些记录。复制最近 200 行时重新读取，不受筛选影响；文件末尾的换行不占一行。', '已实现 · 未测试'],
    ['工作台资源采样', '实时概览、五分钟曲线和一小时趋势共用后台采样，使用固定容量记录。子进程列表仅在查看真实项目的性能概览时按需刷新。保留堆内存增长复查、协程数量告警和卡死看门狗。', '已实现 · 未测试'],
    ['语言服务后台同步', '启动结果和索引进度由后台回传。编辑后沿用 250 毫秒的文档同步间隔，等待期间不连续重绘；补全和保存仍可立即同步。切换项目或重新检测服务后，旧发送队列处理完已接收的任务便退出。', '已实现 · 未测试'],
    ['滚动条自动隐藏', '滚动或移出轨道后保持显示 3 秒，到期再刷新；指针停在轨道上时保持显示，不为等待隐藏而连续重绘。各滚动区独立计时，关闭后释放计时状态。跟随系统与常驻模式不变。', '已实现 · 未测试'],
    ['工作台诊断日志', '等待输入或窗口空闲后的帧间隔不算慢帧。默认保留真实慢操作和慢帧告警；开启详细性能日志后可查看慢构建明细，调试级别可查看逐帧数据。启动摘要不记录环境变量值。标准错误的超长行只将前 64 KiB 和截断提示转入应用日志，原始文件不受影响。', '已实现 · 未测试'],
    ['嵌套范围竖条', '行号槽中每个符号只保留一条竖条与点击区域。光标在内层函数、悬停外层时，内层保持强调，外层显示悬停色，不再叠加普通外层竖条。演示版：GODE_ED=scope:hover。', '已实现 · 未实机测试'],
    ['新建文件遇到同名目录', '所选位置已有同名目录时也显示名称冲突，保留输入供修改，不改动已有目录。复用 #page=work&amp;tree-create=error 的行内错误态。', '已实现 · 未实机测试'],
    ['文件树与快速打开', '磁盘文本先出现标签，后台读取并解码，最多同时读取两份。可切换标签或取消打开。重选同一文件不重复加载，关闭、替换预览或切换项目后丢弃过期结果。快速打开指定的行列在读完后定位。读取失败可重试，编码错误可选择其他编码。预览 #page=work&amp;file-open=loading 或 error，演示版 GODE_ED=file-open:对应状态。', '已实现 · 未测试'],
    ['多根演示工作区', '「全栈工作区」在各平台均显示沙盒中的项目根目录，文件树新建与查找使用对应根目录。演示虚拟路径不依赖磁盘上是否存在同名项目。预览：#page=work&amp;tree-context=workspace。', '已实现 · Windows x64 自动回归通过，未实机测试'],
    ['工作区文件读取', '普通文本按完整内容打开，超过 8 MiB 也可编辑、保存、按编码重新打开和恢复标签。保存前核对完整磁盘版本。项目搜索、索引和 Git 差异各自按读取预算处理，读取过程中超限时跳过整份内容。', '已实现 · 未测试'],
    ['Markdown 与 HTML 混排', '按语法识别标题、对齐容器、链接图片、图片组与嵌套 details；离开容器恢复原对齐。围栏和 pre/code 共用代码卡。picture 随应用主题选图，适配分栏宽度；远程图片显示替代文字并保留原链接，不自动联网。折叠不改变引用定义或源码。预览：#page=work&amp;markdown=mixed、mixed-open、mixed-loading 或 mixed-missing。演示：GODE_ED=open:docs/ops/交接手册.md,md:preview，可追加 md:details-open、md:details-closed 或 md:image-loading；open:docs/ops/changes.markdown,md:preview 含缺图和重试。', '已实现 · 未实机测试'],
    ['Markdown 文档排版', '正文、列表序号、行内代码和代码块使用同一基准字号，随界面大小和 Markdown 正文字号一起缩放。序号按正文字号预留缩进，代码保留等宽字体，编辑和分段阅读的行高均为 1.55 倍。六级标题按比例分级。所见即所得模式下可直接编辑代码块，按围栏语言使用编辑器的语法高亮，输入时更新配色，未标注或无法识别语言时显示等宽纯文本。修改立即写回当前代码围栏，保留缩进、空行和横向滚动，不需要切换源码视图；大代码块仍可分段阅读。代码块头部右侧常驻「复制」，编辑时复制最新正文，分页时复制完整代码，保留缩进和空行，排除围栏及语言标记。表格单元格渲染态与编辑态共用字号、行高和缩放，编辑时按列宽自动换行。分隔线、提示块、本地图片、内嵌图片、公式和 Mermaid 使用文档渲染，图片按文档目录解析，任务复选框可在可编辑区直接回写，点击章节链接可在文档内定位。跨段引用和脚注按整篇解析，含引用的段落可按右侧编辑图标就地修改标记，失焦或按 Esc 返回排版。公式展示带样式的 TeX，不做专业数学排版。预览：#page=work&amp;markdown=guide、notes、notes-edit、large、empty、loading 或 error，可加 &amp;md-code-edit=1 查看代码编辑态。演示版：GODE_ED=open:docs/markdown-guide.md,md:preview；另有 docs/markdown-notes.md（追加 md:notes-edit 直达段落编辑）、docs/markdown-large.md、docs/markdown-empty.md，追加 md:loading 或 md:error 可查看加载与重试状态。', '已实现 · 未实机测试'],
    markdownMode,
    treeType,
    ['文档宽度与表格', '正文、代码和表格使用当前编辑分栏的宽度，两侧留白随分栏从 12 至 32 px 调节，不再限制在 900 px。不设「表格／全文」切换；CSV、TSV、XLSX 和 Markdown 所见即所得模式中的表格直接显示网格。长单元格仍可悬停及右键阅读复制；结构过大的 Markdown 表格保留有界降级。预览：#page=work&amp;table-preview=md 或 long，加 &amp;table-cell=1 可看弹窗。演示版：GODE_ED=open:data/long-fields.csv,table-mode:cell。', '已实现 · 未实机测试'],
    treeSync,
    treeFilterNav,
    ['文件标签名称与路径', '文件标签只显示文件名和扩展名，同名文件也不追加目录。悬停名称或仅有图标的固定标签时，提示完整路径：真实项目显示绝对路径，多根工作区按所属根解析，演示项目显示沙盒虚拟路径。提示框跟随当前主题的浮层底色、正文色和描边，流光浅色与夜色使用磨砂，降低透明度时使用实色，高对比度时加强描边。长路径在窗口内换行，不受标签条裁剪。Ctrl/⌘+单击跳转到项目外依赖时保留只读标记；预览、分栏、差异说明和无磁盘路径的未命名标签沿用原有行为。预览：#page=work&amp;tab-path=external&amp;theme=glow-night，可切换主题或加 &amp;platform=win、&amp;platform=opaque；悬停两个 router.rs 可分别查看来源。辅助入口：cmd/shot -ed open:src/router.rs -hover-tab /demo/router-demo/src/router.rs。', '已实现 · 未实机测试'],
    ['转到定义复用标签', 'Ctrl（macOS 为 ⌘）+ 单击或 F12 跳到同文件的定义时，留在当前分栏，仅选中目标标识符，保留预览、固定状态和未保存的内容。后退返回调用处。跨文件优先复用已有标签，不合并不同目录或不同工作区根中的同名文件。项目外依赖仍以只读方式打开。预览：#page=work&amp;definition-jump=1，第 18 行跳到第 23 行，只有一个 router.rs。演示：GODE_ED=open:src/router.rs,cursor:18:21,def。', '已实现 · 未实机测试'],
    ['转到定义的悬停提示', '按住 Ctrl（macOS 为 ⌘）悬停在可跳转的标识符上，显示手型和一条细下划线。只使用编辑器原生链接样式，线随文字排版、滚动和换行，不叠加浮层。例如 app.New() 只给 New 画线，不延伸到点号或括号。松键或移开即恢复；Ctrl/⌘+单击、F12、普通悬停说明和诊断波浪线不变。预览：#page=work&amp;definition-hover=1，第 18 行的 normalize；演示版：GODE_ED=open:src/router.rs；辅助工具：cmd/shot -definition-hover x,y（窗口逻辑坐标）。', '已实现 · 未实机测试'],
    ['补全与自动导入', '输入标识符、成员访问符、按 Ctrl+Space 或从命令面板选择「触发代码补全」。单光标下，按语言服务器提供的编辑替换正文并导入；支持在接受时解析附加编辑，不执行服务器命令。↑↓ 选择，点击、回车或 Tab 接受，一次撤销。Esc、移动光标或继续编辑会丢弃过期结果。无语言服务或多光标时退回本地符号和单词，不猜测导入。预览：#page=work&amp;completion=import、loading、resolving、empty 或 error；演示版：GODE_ED=completion:对应状态（模拟候选）。', '已实现 · 未实机测试'],
    ['改名后立即更新语法高亮', '以「跟随文件名」打开新建的无后缀文件 1，输入的代码先按纯文本显示。改名为 main.go 后，不必关闭标签或重读文件：同一缓冲区各分栏的路径、语言和语法着色一起切换到 Go，不丢失修改。手动指定的语言优先，未知扩展名仍是纯文本。预览：#page=work&amp;rename-syntax=before 或 after；演示版：GODE_ED=rename-syntax:before 或 rename-syntax:after。', '已实现 · 未实机测试'],
    ['项目 EditorConfig', '后台读取并缓存项目规则，支持缩进方式、缩进宽度、行尾和文件末尾换行。状态栏菜单显示规则来源并提供重新读取；行尾和末尾换行在保存时应用。预览：#page=work&amp;editorconfig=project、global、auto、loading 或 error；演示版：GODE_ED=editorconfig:对应状态。', '已实现 · 未实机测试'],
    ['自动识别文本编码', '普通文本先看字节顺序标记，再根据前 512 字节的零字节位置识别无标记的 UTF-16 LE/BE。合法 UTF-8 直接打开，其他文本最多取样 64 KiB 判断 GB18030（兼容 GBK、GB2312）、Big5、Shift JIS、EUC-JP、EUC-KR 和 Windows-1252，重新编码能还原整份文件时才打开。面包屑与状态栏显示所用编码，正常保存保留编码、字节顺序标记和行尾。识别失败可手动重开；状态栏可重新自动检测或指定编码，切换前确认未保存的修改。预览：#page=work&amp;encoding=gb18030、utf16le、utf16be、invalid 或 loading；演示版：GODE_ED=file-encoding:对应状态。invalid 示例可用 Windows-1252 重开。', '已实现 · 未测试'],
    ['大文本编辑与分页查看', '直接打开大文本进入普通编辑器。也可在文件树右键未打开的 UTF-8 文本，选择「分页只读查看」。每页最多 256 KiB 或 512 行，支持复制、按行跳转和跨页查找，识别 LF、CRLF 和 CR。恢复会话时沿用分页模式。预览 #page=work&amp;large-text=entry 为编辑，loading、ready 或 error 为分页状态。演示版 GODE_ED=large-text:对应状态。', '已实现 · 未测试'],
    ['快速打开和执行命令', '复用命令面板，Ctrl/⌘+P 只找文件，Ctrl/⌘+Shift+P 只列命令。同名文件显示根目录与相对路径。快速打开的输入框右侧可切换是否遵循忽略规则，作用于本次文件查找。设计稿用 #page=work&amp;palette=files 查看默认状态，加上 &amp;palette-ignored=1 查看包含忽略文件。演示版用 GODE_ED=palette-mode:files、palette-mode:files-ignored 或 palette-mode:commands 查看。', '已实现 · 未实机测试'],
    ['快速打开到行和列', '输入 router:18:5，只用路径部分查找文件，保留得分最高的 20 项；回车或点击都在所选文件定位。只输入 :18:5 时跳转当前文件，不查找项目。没有匹配时不打开错误标签。预览：#page=work&amp;palette=files&amp;palette-query=router:18:5；演示版：GODE_ED=palette-mode:files-line。', '已实现 · 未实机测试'],
    ['命令面板后台查找', '命令立即可用。最多缓存 5,000 个文件路径，预览只读取开头 32 KiB，结果更新时保留选中项。预览：#page=work&amp;palette=loading；演示版：GODE_ED=palette-loading。', '已实现 · 未实机测试'],
    ['编辑器工作台', '文件、搜索、源代码管理、编辑器标签与底部面板共用同一工作台。真实模式不初始化演示项目数据。', '已实现 · 更新 MyGo 后未实机测试'],
    compactToolbar,
    ['Windows 工作台启动内存', '未启用原生磨砂时，窗口默认使用 MyGo 的 CPU 渲染路径，避免首帧初始化 Direct3D 渲染设备。界面布局不变；启动前指定 MYGO_GPU=1 可沿用 GPU 渲染。macOS、Linux 和默认的 Windows 原生磨砂路径不变。', '已实现 · 未实机测试'],
    ['文件写入', '先在同一目录写临时文件，再替换目标。保留已有权限，符号链接保存到其指向的文件。Windows 允许写入但拒绝替换时，锁定原文件并重新核对版本，确认后原位写入。内容变化时保留编辑，提示比较差异。文件被占用、只读或缺少权限时，通知显示文件名、原因和「重试」。预览 #page=work&amp;file-save=busy、readonly 或 denied，演示版 GODE_ED=file-save:对应状态。', '已实现 · 未测试'],
    ['外部修改与删除', '检测到磁盘版本与未保存内容冲突，或检测到文件已删除时，各分栏共享提示并暂停自动保存。手动保存须确认覆盖或重新创建；关闭有修改的标签会询问是否保存。预览：#page=work&amp;external=changed、deleted、overwrite 或 recreate。演示版：GODE_ED=extmod:dirty、deleted、overwrite 或 recreate。', '已实现 · 未实机测试'],
    ['编辑时保留预览标签', '斜体的文件预览首次修改内容后变为普通标签，并显示未保存圆点。再单击其他文件不会替换该标签；保存或撤销也不恢复预览。可编辑差异的未保存修改也不会被预览替换。自动保留不等于「固定标签」菜单的缩窄置左。预览：#page=work&amp;preview-tab=clean 或 edited；演示版：GODE_ED=filepreview:clean 或 filepreview:edited。', '已实现 · 未实机测试'],
    ['双击编辑区空白处新建', '左键双击标签与右侧工具之间的空位，或没有标签的编辑器组正文空白，在对应组打开 Untitled-1、Untitled-2… 并聚焦正文。单击、右键、双击已有标签、按钮、正文或右侧面板不新建。编辑可撤销，首次保存通过系统对话框选择位置，成功才以真实路径替换标签；取消或失败保留内容，可重试。手动关闭空白标签无需确认，修改后仍可选择保存、放弃或取消。预览：双击 #page=empty 或 #page=welcome 的空白区域；演示版：GODE_ED=untitled:empty、edited、saving 或 error，保存只写沙盒。', '已实现 · 未实机测试'],
    sideScroll,
    treeContext,
    ['无后缀文件命名', '在树中输入 11 或其他合法的无扩展名名称，Enter 按原名创建，不补后缀。成功后在树中选中并打开文件，11 以纯文本打开。临时失焦不丢弃名称，Esc 或点别处可取消；正在定位时保留输入并提示再次确认，同名或写入失败时可直接改名重试。预览：#page=work&amp;tree-create=extensionless；演示版：GODE_ED=newfile::11。', '已实现 · 未实机测试'],
    ['项目目录行', '项目内的文件夹不单列展开箭头：单击整行展开或收起，文件夹图标随开合切换；文件与命名行不预留箭头空位。紧凑目录、多根文件夹与过滤结果共用此样式。保留项目标题、「打开的编辑器」「大纲」「时间线」的折叠箭头。预览：#page=work 或 #page=work&amp;tree-parent=compact；演示版：GODE_ED=openeditors,expand:src。', '已实现 · 未实机测试'],
    ['文件树选中项与所在目录', '整行选中底色只表示树中选中的条目。当前分栏打开项目文件时，仅直属目录的文件夹图标显示淡强调色底，不给祖先目录加选中底色。紧凑目录链也遵循此规则：点击链可以选中它，打开链下的文件不会同时选中链。展开、收起目录不切换活动文件；目录提示不改变新建位置或 Git 状态色。多根工作区按完整路径区分；单项目根目录文件、项目外文件、差异和无文件标签不标记目录行。预览：#page=work&amp;tree-parent=nested 或 compact；可切换文件、折叠目录或关闭标签。演示版：GODE_ED=open:src/handlers/users.rs 或 open:compact/only/a/b/chain.rs。', '已实现 · 未实机测试'],
    ['文件树新建文件与文件夹', '选中文件夹时建在其中，选中文件时建在同级，没有项目内选中项时建在项目根。目录仍在读取时不清除命名；原目录无法显示时保留输入，退到最近可见的父目录或项目根，多根工作区优先留在所属文件夹，并在命名行说明实际创建位置。Enter 创建，Esc 或点别处取消。后台写入期间显示进度，重名或写入失败可改正后重试。成功后只更新受影响的目录链；普通新文本不重复读盘，新文件夹选中并展开。预览：#page=work&amp;tree-create=file、folder、pending、error 或 fallback；演示版：GODE_ED=newfile:src:、newdir:src: 或 tree-create:pending、tree-create:error、tree-create:fallback。', '已实现 · 未实机测试'],
    ['文件树行缓存', '未启用过滤时只构建可见行，重绘时直接比较展开状态并复用现有树行。展开、收起及目录更新后按当前目录内容刷新。', '已实现 · 未实机测试'],
    ['文件树过滤入口', '项目标题不再单列漏斗；在「更多操作 → 过滤文件」切换过滤条，菜单用勾选表示当前状态。文件树内 Ctrl+F（macOS 为 ⌘F）仍可切换，Esc 关闭并清空；单独清空关键词保留过滤条。预览：#page=work&amp;tree-menu=1 或 #page=work&amp;tree-filter=router；演示版：GODE_ED=treefilter:router。', '已实现 · 未实机测试'],
    ['关闭标签时同步文件树', '关闭选中的文件标签后，文件树选中新显示的文件；当前组为空时可跟随另一组，没有可跟随的文件时清除高亮。文件夹不会被当成关闭的文件，活动标签变化时沿用自动定位设置。预览：#page=work&amp;tree-close=1，可关闭 router.rs 或从文件树重新打开。演示版：GODE_ED=closeall,tree-close 或 closeall,tree-close:closed。', '已实现 · 未实机测试'],
    ['无打开标签', '已有项目或工作区时只保留标签栏和空白编辑区，可从文件树打开文件；仅在未打开项目时显示「开始编辑」「打开」和「终端」入口。底部和右侧面板的显隐独立。预览：#page=empty、#page=welcome；演示版：GODE_ED=closeall 或 closeall:welcome。', '已实现 · 未实机测试'],
    ['按项目恢复', '文件夹按目录、工作区按 ID 独立记住打开与固定的文件标签、活动标签、分栏、光标和文件树，以及两侧与底部面板的首选尺寸和显隐。没有记录时使用默认布局。终端只恢复标签，下次显示时重新启动 Shell，不恢复进程和输出。原有记录仅迁移到它所属的项目。开发版：GODE_ED=projectsession:restored。', '已实现 · 未实机测试'],
    ['恢复未保存草稿', '随「恢复上次的项目与布局」启用。最近打开项目的普通文本缓冲区只在有变化时写入本机草稿，最多 64 个文件和 8 MiB 文本。重开时恢复成未保存内容；磁盘版本不同可比较差异。预览：#page=work&amp;project-session=draft 或 draft-conflict。演示版：GODE_ED=projectsession:对应状态。', '已实现 · 未实机测试'],
    ['退出后恢复未命名标签', '开启项目恢复时，正常关闭主窗口或退出应用自动保存未命名标签、内容、所在组和光标到本机会话，不写项目文件，也不要求选择保存位置。重开同一项目（或无项目窗口）即可继续编辑。每个会话最多保留 64 个未命名标签和 8 MiB 文本；超限的修改、关闭项目恢复、副窗口、手动关闭标签或切换项目仍按原规则确认。写入失败保留窗口，可取消或重试。预览：#page=work&amp;untitled=restored、exit-saving 或 exit-error；演示版：GODE_ED=untitled:对应状态。', '已实现 · 未实机测试'],
    saveBefore,
    ['切换与恢复异常', '窗口内切换时在后台恢复文件，读取失败沿用文件打开错误页；会话保存失败可从通知重试。预览：#page=work&amp;project-session=loading、missing 或 save-error；开发版演示：GODE_ED=projectsession:对应状态。', '已实现 · 未实机测试'],
    ['项目名称与数据目录', '窗口、关于、菜单和日志使用 gode。默认数据目录为用户目录下的 .gode，也可指定应用数据目录。替换日志目标和程序结束时释放文件句柄，取消退出不影响继续记录。', '已实现 · 未实机测试'],
    ['源码与更新源', '关于页打开 gode 的 GitHub 仓库；macOS 支持应用内更新，Windows 与 Linux 从发布页手动下载。Linux 在「设置 → 关于」提供「打开发布页」。', '已实现 · 未实机测试'],
    ['迷你地图与行号槽', '保留 Git、查找与同词高亮。首次显示文件不等待 Git 基线，基线读到后行号槽与迷你地图一起更新。正文与 HEAD 一致时复用缓冲区，修改后再分离。大文件先排除首尾相同的行，局部编辑不会把整份文件标成修改。', '已实现 · 未实机测试'],
    ['迷你地图长行', '只为地图当前可见行读取行首缩略内容及少量分词前瞻，不展开整行压缩代码。地图色带只画可见部分。', '已实现 · Windows x64 长行回归与微基准通过，未实机测试'],
    ['光标同词高亮', '正文与迷你地图复用同一份整词匹配结果。滚动或重绘时不重新扫描未变化的正文；正文最多高亮 300 处，迷你地图仍按前 5,000 行标记。光标位于标识符内部时高亮整词，移出标识符到分隔符或选中文字后清除前一个词的底色。变更文本、移动到其他词后更新。', '已实现 · Windows x64 高亮回归与微基准通过，未实机测试'],
    ['编辑器内查找', '粘性函数标题与右上角查找栏相交时，查找栏绘制在上方并优先接收输入；露出的标题仍能点击跳转。预览：#page=work&amp;find-sticky=1；开发版：GODE_ED=find:self.routes.get,scroll:18。', '已实现 · 未实机测试'],
  ];
  const search = [
    ['搜索草稿与已打开文件', '搜索优先读取已修改的缓冲区。仅已打开的文件按当前项目范围查找，两个分栏结果去重。首批结果可先打开，普通单击在后台加载。替换预览展开捕获组并匹配大小写，批量写入跳过草稿，结束后按磁盘复核。#page=search&amp;opened=1，演示 GODE_ED=search-opened。', '已实现 · 未实机测试'],
    ['范围校验与候选上限', '先校验查询与包含、排除模式。花括号不成对或分支为空时提示对应输入框，清空结果并禁用替换。范围过滤在 30,000 条候选路径和 8 MiB 路径预算之前生效，排除的目录不再递归。src/ 与 src/** 表示根下 src 的全部内容，src/**/ 只匹配其中子目录的内容；直接搜索与使用缓存清单的范围一致。预览：#page=search&amp;range=invalid，演示版：GODE_ED=search-range:invalid。', '已实现 · Windows x64 范围与替换自动回归通过，未实机测试'],
    ['写入期间继续编辑', '分批处理文件，停止后不再提交尚未开始写入的结果，已经写入的文件不回滚。中途打开的干净标签随写入结果更新；与正在写入的文件同时编辑时保留草稿，复用磁盘变更提示，暂停自动保存，可比较差异再决定。预览：#page=search&amp;replace=editing；演示版：GODE_ED=search-replace:editing。', '已实现 · Windows x64 自动回归通过，未实机测试'],
    ['文件查找与全文搜索范围', '通过搜索框下方的「…」展开文件范围，在「要排除的文件」输入框右侧切换忽略规则。包含与排除模式中的 **/ 匹配零层或多层完整目录。默认跳过 Git 忽略项、隐藏项及常见产物目录。包含忽略文件时也搜索 target、node_modules 等磁盘目录，「…」以强调色标记当前范围。一次全文搜索缓存最多 30,000 个候选路径和 16 MiB 命中文本，始终跳过 Git 元数据目录，到达上限时提示缩小范围。设计稿用 #page=search&amp;details=1 查看默认展开状态，用 #page=search&amp;ignored=1 查看包含忽略文件，追加 &amp;details=0 查看收起状态。演示版用 GODE_ED=search-ignored:rules、search-ignored 或 search-ignored:collapsed 查看。', '已实现 · 未实机测试'],
    ['跳转并高亮匹配', '点击搜索结果后，目标分栏滚动到该行并高亮实际命中的文字。搜索侧栏保留焦点时高亮仍可见；缓冲区改动或开始新搜索时清除。预览：#page=search&amp;match=1；演示版：GODE_ED=search-hit。', '已实现 · 未实机测试'],
    ['项目搜索与替换', '按 LF、CRLF 或 CR 逐行搜索，字符列与编辑器一致。单文件读取最多 2 MiB，最多显示 20,000 处命中，跳过空匹配。必定消耗字符的正则按剩余名额收集命中。列表每条预览最多显示 60 个字符，超长片段用省略号截断，同一行的命中复用缩进边界。全部替换仅处理列出且未被忽略的命中，保留 UTF-8 BOM 和已有行尾。', '已实现 · 未实机测试'],
    ['批量替换预览与反馈', '确认前不写入；预览只统计未忽略的命中，并单列主动忽略的数量。确认时保护未保存的文件，写入前核对搜索版本。报告分别列出实际替换处数、主动忽略处数、跳过文件及处数和原因。停止时保留已完成项。同一查询刷新后，只对内容未变且仍列出的命中保留忽略标记，不把旧行列套到新版本。忽略的结果也不能用回车单处替换。预览：#page=search&amp;replace=preview、writing、report 或 protected；演示版：GODE_ED=search-replace:对应状态。', '已实现 · Windows x64 临时目录写入和自动回归通过，未实机测试'],
    sideScroll,
  ];
  const general = [
    ['偏好设置保存', '普通文本框即时更新本次会话，停输 350 毫秒或离开设置页后合并写盘。标准开关和步进器立即安排后台保存，字号预设及关联比例一次更新；从标准档手动调到非预设组合时显示「自定义」。正常退出前补写，重启前等候偏好、快捷键及窗口外观保存成功。写入失败不重启，重试保存后仍需手动发起重启。预览：#page=general&amp;settings-save=error；演示版：GODE_ED=settings-save:error。', '已实现 · Windows x64 合并写入与失败拦截回归通过，未实机测试'],
    ['数值设置兼容', '分段选项与步进器沿用设置页声明的整数范围。本机越界值按默认值显示和使用，避免圆角下标越界或异常行高；备份中的无效项计入忽略数量，不覆盖本机有效设置。合法选项、未知键和有独立兼容规则的控件不受影响。', '已实现 · Windows x64 数值校验与备份回归通过，未实机测试'],
    ['本机设置与备份', '本机 settings.json 与设置备份可带 UTF-8 字节顺序标记，顶层必须是 JSON 对象。本机文件损坏时尝试留档，非法备份不会合并。通用偏好修改日志不记录输入值；备份排除终端环境变量、密钥类键和本机壁纸路径。确认导入后先应用到本次会话，保存失败可重试。预览：#page=general&amp;backup=invalid 或 save-error；演示版：GODE_ED=settings-backup:对应状态。', '已实现 · 未实机测试'],
    ['恢复上次的项目与布局', '开启时启动自动打开上次的项目，并在重新打开项目时恢复它自己的会话、布局与未命名草稿。关闭时不再自动打开或写入恢复记录；不清除既有记录。副窗口和演示不读写主窗口的记录。预览：#page=general 或 #page=general&amp;restore=0；开发版：GODE_SCREEN=settings GODE_TAB=general。', '已实现 · 未实机测试'],
  ];
  const shortcuts = [
    ['快捷键作用域', '编辑区和终端可在各自焦点内使用同一键位，有共同作用范围的命令冲突时显示命令名和类别。预览：#page=shortcuts 或 #page=shortcuts&amp;conflict=1；演示版：GODE_ED=shortcut-scope:conflict。', '已实现 · 未实机测试'],
    ['VS Code / Zed 常用键位', '新增按当前分栏顺序循环切换标签、向下拆分、项目内替换、问题面板、底部终端显隐及新建终端。项目内替换只打开搜索面板，不直接改文件；显隐终端不结束 Shell。设置中列出当前文件替换、查找、行编辑、缩进、折叠及多光标的默认键位，可录制和恢复默认。预览：#page=shortcuts 或 #page=shortcuts&amp;platform=win。', '已实现 · 未实机测试'],
    ['录制与保留键', '支持功能键、方向键、标点和数字。普通打字、系统菜单和复制粘贴等保留键不覆盖；已有自定义键位优先于有冲突的新增默认键位。Esc 或「取消」结束录制。预览：#page=shortcuts&amp;record=1；演示版：GODE_ED=shortcut-scope:record。', '已实现 · 未实机测试'],
    ['快捷键保存失败', '新键位在本次会话中仍可使用。保存失败时可以检查设置目录权限，从通知重试保存。预览：#page=shortcuts&amp;save-shortcut=error；演示版：GODE_ED=shortcut-scope:save-error。', '已实现 · 未实机测试'],
    ['查找焦点和组字', '查找输入框组字时回车和 Esc 交给输入法；查找结束后返回原编辑分栏或终端。终端无选区时 Ctrl+C 发给前台进程。', '已实现 · 未实机测试'],
  ];
  const editorSettings = [
    markdownMode,
    ['缩进与项目规则', '设置与状态栏共用自动检测、2 / 4 / 8 空格和 Tab。自动时按文件正文判断，无依据时跟随语言；切换偏好不重排已有内容。项目规则按属性优先，旧数字偏好保留原义。状态栏不把未知宽度写成 4。内置 JSON 格式化遵循显式缩进或已有缩进，自动且无样本时保留原格式化默认值。保存偏好失败可重试。预览：#page=editor-settings&amp;indent=auto、2、4、8、tab 或 error；演示版：GODE_ED=indent:对应状态。', '已实现 · 未实机测试'],
    ['按文件类型保存时格式化', '同屏勾选多个语言或扩展名。「全不选」后可只勾选 Go 和 JSON，新类型不会自动加入；「全选」恢复默认包含新类型。总开关默认关闭，关闭不丢选择。兼容旧的类型偏好；不改变手动格式化、去尾空白及 EditorConfig。保存失败可重试。预览：#page=editor-settings&amp;format-save=selected、none、on、python-off 或 error；演示版：GODE_ED=format-save:对应状态。', '已实现 · 未实机测试'],
    ['自动保存', '默认在最后一次编辑 1.5 秒后后台保存，切换文件时仍按原定时间保存。分栏共享一次写入，手动保存期间再次保存会排队。选用「失焦」后，切换文件或分栏时保存离开的文件。检测到外部版本冲突或删除时暂停自动保存，可重试或比较差异。#page=editor-settings&amp;autosave=focus。', '已实现 · 未实机测试'],
    ['单击打开预览标签', '设置 → 编辑器 → 文件树。默认开启：单击未打开的文件复用预览位，双击保留；关闭时单击直接打开为普通标签。设置立即生效并自动保存，不改变其他入口。预览：#page=editor-settings；关闭态：#page=editor-settings&amp;file-preview=0。开发版：GODE_SCREEN=settings GODE_TAB=editor；演示关闭态：GODE_ED=filepreview:off。', '已实现 · 未实机测试'],
  ];
  const diff = [
    ['差异字号跟随编辑器', '源代码管理的左右、统一、行内差异共用编辑器字号与行高。调整字号后已打开的差异同步更新，聚焦文本差异时可从命令面板或用 Ctrl/⌘ 加 +、− 或 0 放大、缩小或恢复默认 13 px。预览 #page=diff&amp;editor-size=18，可加 &amp;diff-layout=unified。行内预览 #page=work&amp;inline-diff=show&amp;editor-size=18。演示版 GODE_ED=scm,diff:src/router.rs。', '已实现 · 未测试'],
    ['关闭差异', '关闭或替换差异标签时清除它的行选择引用，未完成的差异读取可取消，不影响已经开始的写入。', '已实现 · 未测试'],
    ['后台加载差异', '先打开标签，最多并行读取两个差异；只定期刷新可见差异，复用未变化的差异注解。两侧各最多读取 8 MiB，项目切换可取消 Git 读取。设置中的大小上限提供继续入口，加载失败提供重试。预览：#page=diff&amp;operation=loading、large 或 load-error；演示版：GODE_ED=diff-load:loading、large 或 error。', '已实现 · 未实机测试'],
    ['按块与按行操作', '在后台校验暂存区和工作区，再写入选中的差异。显示进行中、版本过期或写入失败，失败时保留选区。预览：#page=diff&amp;operation=busy、stale 或 error；演示版：GODE_ED=diff-operation:对应状态。', '已实现 · 未实机测试'],
    ['直接编辑差异', '开启「忽略空白」时仍可编辑右侧的工作区文本。保存时在后台核对编辑前的磁盘版本，并沿用文件检测到的行尾类型。磁盘已变化时保留编辑，可打开文件对照。预览：#page=diff&amp;operation=save-stale；演示版：GODE_ED=diff-operation:save-stale。', '已实现 · 未实机测试'],
  ];
  const appearance = [
    ['选择 / 清除壁纸', '设置 → 外观 → 壁纸与窗口。本地图片居中覆盖窗口，主题颜色遮罩保持编辑器和控件可读。取消选择不修改；首次默认无壁纸。', '已实现 · 未实机测试'],
    ['高分辨率壁纸', '支持常见 8K 壁纸，后台缩放至长边不超过 1,920 像素，不改写原图。文件与分辨率分别校验：192 MiB、6,400 万像素、单边 32,768 像素；高色深图片另受解码内存预算约束。', '已实现 · 未实机测试'],
    ['大图壁纸启动开销', '本机最多缓存当前大图的一张缩略纹理。重启时检查原图仍可读且未变，命中后不解码整张原图；缓存失效或损坏时照常读取原图。重新选择同一张图会刷新缓存，清除壁纸时清理缓存。加载中与错误均沿用现有提示。', 'Windows x64 启动采样及损坏缓存回退已验证 · 未实机交互测试'],
    ['壁纸加载中与失败', '后台读取与解码，加载期间使用窗口背景；路径失效和解码失败提示重新选择或清除。', '已实现 · 未实机测试'],
    ['壁纸模糊', '0–24 px，仅模糊壁纸，保留原始纹理供反复调节。处理时按行或列复用临时缓冲，模糊效果不变。', '已实现 · 未实机测试'],
    ['窗口不透明度', '60–100%，默认 100%。降低时整个窗口变透明；系统要求降低透明度或使用高对比度时保持不透明。', '已实现 · 未实机测试'],
    ['系统背景模糊', 'macOS 即时切换；Windows 11 22H2+ 可用，和整窗半透明互斥，切换后须退出并重新打开。Linux 与旧版 Windows 不提供此选项，已设置壁纸时壁纸优先。', '已实现 · 未实机测试'],
    ['恢复默认与持久化', '自动保存本机偏好，写入失败可重试；「恢复默认」一键清除壁纸、归零模糊、恢复不透明。Windows 合成模式重新打开后切换。', '已实现 · 未实机测试'],
  ];
  const titleMenus = [
    compactToolbar,
    ['Windows 顶栏菜单', '左侧应用菜单显示 Gode，文件、编辑、视图、窗口、帮助保持原样；各菜单共用窗口内圆角面板。图标、主文案、次级路径和快捷键分列，悬停与按键高亮统一，禁用项不能触发。开发版：GODE_ED=winmenu:Gode。', '已实现 · 未实机测试'],
    ['系统窗口标题', '任务栏和系统切换器显示当前打开的目录名；多根工作区显示工作区名称，无项目显示 gode。打开或切换时更新，不改变菜单里的应用名称和任务栏图标。预览：#page=title-menus&amp;title=empty 或 workspace；真实开发版用 GODE_PROJECT 指定目录。', '已实现 · 未实机测试'],
    ['窄窗、子菜单与键盘', '窄窗合并为「应用菜单」；子菜单尽量开到可用的一侧，不挤出窗口。方向键、确认键、Esc 和外部点击沿用菜单行为。Windows 的 Alt / F10 系统入口与 macOS 全局菜单保留原生样式。', '已实现 · 未实机测试'],
    ['布局与通知', '两处采用同款圆角、边线、阴影与面板标题。布局保留微缩预览与当前对勾，通知支持清空、消息列表和空态。', '已实现 · 未实机测试'],
    ['关闭窗口', 'Windows 与 Linux 关闭最后一个窗口时退出，不隐藏到后台；要留住会话请使用最小化。macOS 主窗口可按偏好隐藏，从 Dock 重新打开。预览：#page=title-menus&amp;close=confirm；开发版：演示模式 GODE_ED=windowclose:confirm。', '已实现 · 未实机测试'],
    saveBefore,
  ];
  const brand = [
    ['Windows 应用图标', '固定深色棋盘放大到约 87% 底板宽度。安装包、任务栏、设置及关于共用素材。', '已实现 · 未实机测试'],
    ['macOS 棋盘样式', '应用图标的四种外观与各主题配色同步放大；其它样式不变。', '已实现 · 未实机测试'],
    ['应用图标设置', '不再注册系统托盘或 macOS 菜单栏状态图标，也不显示相关设置。保留应用图标预览、Windows 任务栏图标和 macOS Dock 图标。开发版：GODE_SCREEN=settings GODE_TAB=brand。', '已实现 · 未实机测试'],
  ];
  const terminalReflow = ['终端历史重排', '调整窗体或面板尺寸，稳定后按新列数重排普通屏幕与回看。拉窄显示续行，拉宽合并自动折行，保留显式换行、格宽和 ANSI 样式；选区复制不加入软换行。可滚动查看全部已保留的历史，缩放时尽量停在正在读的行，停在底部时跟随输出。备用屏幕不重排，仍由全屏程序重绘。预览：#page=right-panel&amp;right=reflow 或 #page=terminal&amp;term=reflow；开发版：GODE_ED=rightpanel:reflow 或 termstate:reflow。', '已实现 · 更新 VT 后未实机测试'];
  const terminalImagePaste = ['Windows 终端粘贴图片', 'Ctrl+V、Ctrl+Shift+V 和终端的「粘贴」菜单优先处理文本，多行确认不变。仅有图片时转发 Alt+V，由 Claude Code、Codex 等兼容程序读取系统剪贴板。空剪贴板不发键，gode 不解码、不写临时图片。真实开发版：GODE_ED=termstate:live 或 rightpanel:live，启动 CLI 后复制截图并粘贴。', '已实现 · 未实机测试'];
  const terminalFind = ['终端内查找', '查找覆盖可见画面及回看历史，按字符格定位高亮。查找时各行复用临时缓冲。', '已实现 · 未实机测试'];
  const terminalCommand = ['终端命令导航', '通过命令面板或终端菜单跳到上一个命令、下一个命令或最近一次失败。Ctrl/⌘+↑ 和 Ctrl/⌘+↓ 用于当前终端。操作依赖 Shell 集成的 OSC 133 命令边界。每个会话最多留 2,048 个边界，绘制时仅读取可见范围。预览：#page=terminal&amp;term=commands 或 #page=right-panel&amp;right=commands；演示版：GODE_ED=termstate:commands 或 rightpanel:commands。', '已实现 · 未实机测试'];
  const rightPanel = [
    treeType,
    treeSync,
    treeFilterNav,
    ['右侧面板快捷键', 'macOS 用 ⌥⌘B，Windows 和 Linux 用 Ctrl+Alt+B。可在快捷键设置改键，标题栏提示与命令面板显示现用键位。此键只显隐面板；底部最大化时沿用原有提示。演示版：GODE_ED=rightpanel:panel。', '已实现 · 未实机测试'],
    ['右侧面板容器', '标题栏右侧图标、视图菜单与命令面板负责显隐；未打开视图时显示空态，不会启动 Shell。预览：#page=right-panel；开发版：GODE_ED=rightpanel:panel。', '已实现 · 未实机测试'],
    ['在右侧显示文件树', '从「视图 → 在右侧显示文件树」、命令面板或右侧面板的文件夹按钮进入。左右复用一棵项目树，左栏的大纲、时间线、搜索不移动。隐藏右侧或切回终端后，文件导航恢复显示树；切换视图不结束已有 Shell。无项目时提供「打开文件夹…」。预览：#page=right-panel&amp;right=files 或 #page=welcome&amp;right=files；演示版：GODE_ED=rightpanel:files。', '已实现 · 未实机测试'],
    treeContext,
    ['自适应分隔线', '拖左边缘时不设固定上限，并排时最多占用工作区宽度扣除编辑区的 300 px。空间不足以并排时成为贴右浮层，最多铺满编辑区。缩窗只限制显示宽度，放大时恢复首选宽度；双击恢复默认 360 px。底部面板的宽度、位置、样式和标签不变；底部最大化时右侧暂不显示。', '已实现 · 未实机测试'],
    ['顶部工具栏与会话标签', '沿用底部面板的 28 px 顶部栏、会话胶囊与图标按钮。右上角「+」打开或新建终端；新建后自动选中。标签显示自定义名称、程序标题或默认名称，同名追加序号。窄宽优先保留当前标签，长标题省略、悬停看全文，其他会话可从「更多操作」切换，按钮始终可用。菜单也可重命名和关闭当前会话。预览：#page=right-panel&amp;right=tabs、menu 或 rename；开发版：GODE_ED=rightpanel:tabs、menu 或 rename。', '已实现 · 未实机测试'],
    ['独立终端', '通过顶部「+」可打开多个独立 Shell；视图菜单、命令面板的「在右侧打开终端」优先回到当前会话。右侧共用底部终端的字体、配色、输入、查找与滚动，不共享会话。切换或隐藏保留各会话的输出和回看位置，标签旁的关闭按钮只结束当前会话，按终端设置确认；切换项目或退出时清理。开发版：真实模式 GODE_ED=rightpanel:live，演示模式 GODE_ED=rightpanel:grid；查找：rightpanel:find。', '已实现 · 未实机测试'],
    ['空态、启动和错误', '隐藏面板不关闭终端；关闭最后一个会话只留下空态和顶部入口。无项目时提示打开文件夹。启动中可取消，失败可在原标签重试。预览：#page=right-panel&amp;right=no-project、empty、loading、error 或 confirm；开发版：GODE_ED=rightpanel:no-project、empty、loading、error 或 confirm。', '已实现 · 未实机测试'],
    terminalReflow,
    terminalImagePaste,
    terminalFind,
    terminalCommand,
  ];
  const scrollbackSetting = ['终端回看容量', '新建底部与右侧终端时只使用校验过的回看值，默认 10,000，范围 500–50,000。兼容旧的数字字符串和 JSON 整数。设置中输入后点「应用」或按回车才保存；不合法的草稿不影响会话，可用 Esc 撤销输入。已运行的终端不变。预览：#page=terminal-settings，可加 &amp;scrollback=edited、invalid、saved 或 error；演示版：GODE_ED=scrollback:对应状态。', '已实现 · 未实机测试'];
  const terminal = [
    ['收起时按需启动', '切换项目时，正在收起的面板仅完成退场动画。新项目在用户显示终端后启动 Shell。', '已实现 · 未实机测试'],
    ['命令末行', '命令结束标记先于换行到达时，复制输出和固定命令范围都包含有文字的最后一行。', '已实现 · 未实机测试'],
    ['终端跨平台回归', '以系统 Shell 验证进程输入输出、字符属性、缩放和中断。Windows 使用 PowerShell 和 ConPTY，分别检查首次启动与命令执行。', '已实现 · 未实机测试'],
    ['回看时固定命令', '有 OSC 133 边界且回看进入输出时，顶部显示命令、完成状态和耗时。点击命令返回起点，可复制当前命令输出。全屏程序、拖选和查找时让出位置。预览 #page=terminal&amp;term=sticky，演示 GODE_ED=termstate:sticky 或 rightpanel:sticky。', '已实现 · 未实机测试'],
    ['终端回看与后台输出', '底部与右侧终端采用分页回看，滚动、查找和复制覆盖全部保留内容。隐藏会话继续接收输出，停止请求重绘，重新显示时直接取最新画面。', '已实现 · 未实机测试'],
    ['结束会话后的资源释放', '结束会话后，标签列表、焦点、粘贴请求和菜单不再保留已结束的终端。隐藏面板和切换标签依然保留会话。', '已实现 · 未测试'],
    scrollbackSetting,
    terminalReflow,
    terminalImagePaste,
    terminalFind,
    terminalCommand,
    ['滚轮回看', '向上滚动查看较早的输出，向下回到最新输出。滚轮一次只移动设定的行数，触控板按实际位移滚动。终端程序的鼠标上报不变。', 'Windows x64 滚轮实测；触控板仅自动测试；macOS / Linux 仅编译'],
    ['跨页拖选', '按住左键拖到正文上下缘，视口继续滚动，选区从原起点延伸；拖选中也可用滚轮。松手立即停止，失去捕获则取消本次选择且不写剪贴板。预览：终端页的多屏输出；开发版：GODE_ED=termstate:grid。', 'Windows x64 双向拖选与复制实测；滚轮拖选、取消有自动测试；macOS / Linux 仅编译'],
    ['TUI 拖选与右键复制', '有选区时右键复制并取消高亮，不发送鼠标事件或粘贴；无选区时按原设置弹出菜单或粘贴。开启鼠标上报的 TUI 中，按住 Shift 或 Alt 可拖选；回看历史时鼠标也保留给终端。普通点击、拖动和滚轮仍发送给程序。开发版：GODE_ED=termstate:grid 可预览选择与复制。', '已实现 · 未实机测试'],
    ['TUI 同步刷新与缩放', '程序请求同步刷新时，保留上一幅完整画面，收到结束标记后一次更新；缺少结束标记时最多等待 200 毫秒。文字、光标和回看来自同一帧。拖动面板或窗口时，先更新字符格，再通知伪终端重绘。开发版：真实模式 GODE_ED=termstate:live，打开 Claude Code 等程序。', '已实现 · 未实机测试'],
    ['TUI 全屏滚轮', '在备用屏幕，程序启用鼠标上报时优先发送滚轮事件；未启用时，按备用屏幕滚动模式转成方向键。退出全屏后恢复普通历史回看。按住 Shift 或 Alt、或正在拖选时不向程序发送滚轮。开发版：真实模式 GODE_ED=termstate:live。', '已实现 · 未实机测试'],
    ['终端格宽', '以终端内核的字素边界和占格数为准。中英文、组合字符和 emoji 后面的文字不偏列；绘制、查找、链接和复制按同一列范围定位。预览：终端页的中英文混排。', '已实现 · 未实机测试'],
    ['终端标签标题', '完整显示程序设置的 UTF-8 标题，例如「✳ Claude Code」；控制序列不进入终端正文。自定义名称优先，同名仍按标签序号区分；同一标签栏一次生成各标题。开发版：GODE_ED=termstate:grid。', '已实现 · 未实机测试'],
    ['单终端标题宽度', '横向只有一个标签时，标题按内容使用剩余空间，不受多标签的宽度上限；窄窗只省略标题文字，不挤压右侧按钮，悬停仍显示全文。多标签压缩与手动竖排不变。预览：终端页；开发版：演示模式 GODE_ED=termtabs:1。', '已实现 · 未实机测试'],
    ['Windows 字符格与高亮', 'ANSI 底色、选区、查找命中按字符格绘制，不越过正文网格。中文、组合字符和 emoji 不会只着色半格。选区用主题强调色，普通命中用暖色，当前命中加底线；仅在这些高亮上校正低对比度文字。开发版：GODE_ED=termstate:highlights。', 'Windows x64 亮暗主题窗口核对通过'],
    ['Windows 字形和装饰', '同一行的中文、组合字符和回退字形使用统一基线，超宽字形收进所属格。ANSI 下划线和删除线接到格边，隐藏属性不画字符和装饰但保留底色。块状和下划线光标覆盖整个宽字符，竖线及输入法使用内核的光标列。开发版：GODE_ED=termstate:grid。', '已实现 · 未实机测试'],
    ['Windows 框线和提示符', '细线、粗线、双线、圆角、块字符与 Powerline 分隔符按设备像素画到格边，与相邻格的线条及 ANSI 底色衔接。分隔符不依赖 Nerd Font；其他图标仍走原字体回退。预览：终端页的框线、进度和 Git 提示符；开发版：GODE_ED=termstate:grid。', '已实现 · 未实机测试'],
    ['Windows 彩色状态栏', '彩色分段按字素占格，分隔符接到相邻色块，保留程序主动输出的空格。开发版、发布包及 build.bat 生成的二进制均内嵌微软已上架的最新 ConPTY（含预览版）。打开终端时离线释放；不可用时回退到系统版本。开发版：GODE_ED=termstate:grid。', '已实现 · Claude Code 未实机复测'],
    ['Windows 状态栏图标', '表盘、时钟等 Nerd Font 图标按实际可见轮廓优先平移，放不下时保持长宽比等比缩小，不切掉边缘，也不改变状态栏底色或下一格的位置。没有覆盖的字形仍沿用字体回退。开发版：GODE_ED=termstate:grid。', '已实现 · 未实机测试'],
  ];
  window.STATUS_BLOCK = (page) => {
    const rows = page === 'appearance' ? appearance : page === 'general' ? general : page === 'editor-settings' ? editorSettings : page === 'terminal-settings' ? [scrollbackSetting] : page === 'shortcuts' ? shortcuts : page === 'title-menus' ? titleMenus : page === 'brand' ? brand : page === 'terminal' ? terminal : page === 'right-panel' ? rightPanel : page === 'search' ? search : page === 'diff' ? diff : ['work', 'empty', 'welcome'].includes(page) ? work : [['编辑器能力', '沿用原有编辑器实现；此页只展示界面参考。', '未实机测试'], ...(page === 'scm' ? [sideScroll] : [])];
    if (page === 'lsp-settings' || page === 'problems') rows.unshift(['工作区扫描文件上限', '接受数字字符串和 JSON 整数，范围 1–5,000，默认 2,000。回车或应用后影响下次检查；无效输入不覆盖已应用值，Esc 撤销草稿。后台从项目清单的前 5,000 个文件中筛选候选，仅在限额内解析服务根目录，启动完成后继续本轮检查。取消、重新检查和切换项目丢弃旧准备结果。确实截断时按本轮上限提示，不限制服务器全局返回条数。预览：#page=lsp-settings&amp;scan-limit=edited、invalid、saved 或 error，#page=problems&amp;wsdiag=trunc；演示版：GODE_ED=scan-limit:对应状态或 wsdiag:trunc。', '已实现 · Windows x64 上限和续扫自动回归通过，未实机测试']);
    if (page === 'problems') rows.push(['工作区诊断取消与回传', '取消时只停止本轮诊断，不打断补全或悬停。逐个打开扫描时，语言服务稍后推送的问题仍显示在对应文件下，收到空结果时移除；重新检查或切换项目后丢弃旧任务的回调。服务器提供文档版本时忽略过期推送。', '已实现 · Windows x64 模拟会话和请求取消竞态检查通过，未实机测试']);
    if (page === 'scm') rows.push(['后台刷新改动行数', '暂存区和工作区只在有对应改动时统计差异。未跟踪文件单独计行，超过 1 MiB 时跳过正文读取，仍列出文件。', '已实现 · 未实机测试']);
    if (page === 'scm') rows.push(['提交按钮', '构建按钮前绑定稳定的控件标识，切换暂存、储藏或提交状态时不因标题变化而中断绘制；沿用原有禁用和进行中状态。', '已实现 · 未实机测试']);
    return `<section class="ds"><h2>实现状态</h2><table><thead><tr><th>功能</th><th>行为</th><th>状态</th></tr></thead><tbody>${rows.map(row => `<tr>${row.map(text => `<td>${text}</td>`).join('')}</tr>`).join('')}</tbody></table></section>`;
  };
})();
