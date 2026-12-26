package app

import (
	"errors"
	"path"
	"slices"
	"strings"
	"time"
	"unsafe"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/demo"
	"gode/internal/diag"
	"gode/internal/workspace"
)

var ideLog = diag.L("ide")

// ideTab 是编辑区的一个文件、未命名缓冲区或专用视图标签。
type ideTab struct {
	id              string // 文件 = 相对路径;对比 = "diff:" + 相对路径
	path            string // 相对项目根的路径
	untitled        *untitledState
	diff            bool
	dvOld           string // 差异标签上次载入的旧侧 / 新侧(refreshDiffTabs 用来判断工作区一侧有没有被用户改过)
	dvNew           string
	diffWorkMissing bool
	diffBusy        bool
	diffIssue       string
	diffLoad        *diffLoadTask
	diffLoadMessage string
	diffLarge       bool
	diffHunks       []editor.DiffHunk
	diffAnnVersion  [2]uint64
	diffAnnReady    bool
	label           string // 对比标签的说明,如「HEAD ↔ 工作区」「a3f9c21 的改动」
	preview         bool   // 预览标签(斜体,下一次单击会被替换)
	pinned          bool   // 固定标签:缩成图标宽、排在最左、「关闭其他」不关
	buf             *editor.Buffer
	st              *editor.State
	dv              *editor.DiffState
	imgd            *imgDiffState // 图片 / 二进制文件的差异:不逐行对比,改成并排预览(ide_imgdiff.go)
	dirtyM          dirtyMemo     // dirty() 的比较结果缓存
	saved           string        // 最近一次落盘的内容(已把 \r\n 归一成 \n,与缓冲区同口径;判断是否有未保存修改)
	eol             string        // 保存时使用的行尾(空 = LF;状态栏可切换,ide_eol.go)
	eolDisk         string        // 磁盘上现在的行尾
	eolManual       bool
	err             string  // 读取失败 / 太大时的提示
	reveal          *[3]int // 待选中的范围:行、起止列(下一次渲染时应用)
	columnRequest   *[3]int // 快速打开传入的用户列，加载完成后按实际正文换算。
	positionLabel   cursorLabel
	pendingJump     *fileJump
	searchMark      uint64
	baseline        *gitBaseline
	virt            string // 虚拟标签种类，空值表示文件或对比
	ref             string // 虚拟标签关联的路径或标识

	restoring              bool
	textLoad               *textLoadTask
	draftRecovered         bool
	draftRev, draftVersion uint64
	draftEOL               string

	lay             int8   // 差异视图:0 跟随偏好 scm.diff,1 左右,2 统一(用户在标签上点过的选择,窄档只是临时强制统一、不改它)
	dk              string // 差异来源:head / work / staged / timeline(空 = 其它提交差异)
	revHash         string // 时间线预览对比对应的提交(完整哈希)
	hooked          bool   // 已接上悬停 / 转到定义 / 补全
	definitionHover bool
	diagSet         bool      // 演示诊断已装
	diagGen         int       // 已铺到编辑器的语言服务诊断代数(+1)
	fq              *string   // 编辑器查找条的查询词(迷你地图画命中刻度)
	fcs             *bool     // 查找是否区分大小写
	codeWidth       float32   // 当前分栏的代码区宽度，包含迷你地图
	mm              *mmInfo   // 迷你地图叠加数据缓存
	mmY             float64   // 上次看到的滚动位置(变了 = 正在滚动)
	mmAt            time.Time // 最近一次滚动的时刻，控制迷你地图的视口底色
	mmInit          bool      // mmY 已初始化(打开标签时恢复的滚动位置不算「滚动」)

	wordMarks   wordHighlights
	inline      *inlineDiff
	tabWidth    float32
	visit       uint64
	lens        *lensState
	lensVersion uint64
	hoverSeq    uint64

	asVer      uint64 // 自动保存:上次看到的缓冲区版本
	asEOL      string
	asAt       time.Time // 自动保存:版本变化的时间
	blameKey   string    // 行内追溯当前显示的内容(去重,避免每帧 SetInlays)
	blameShown bool
	inlayVer   uint64 // 内联提示已应用到哪一版缓冲区

	languageSession *lspSess

	viewer                      string // 非文本查看器的种类:image / table(空 = 文本标签),见 ide_viewer.go
	cellDetail                  *tableCellDetail
	vw                          *viewerState // 查看器状态(载入结果、缩放、当前工作表)
	large                       *largeText
	tooLarge                    bool
	encoding                    fileEncoding
	encodingIssue, encodingBusy bool
	rules                       fileRules
	rulesCache                  *projectRuleCache
	rulesLoading, rulesError    bool

	md     *mdState // Markdown 所见即所得的状态(edit_md.go)
	mdMode int8     // Markdown 视图:0 跟随偏好,mdWysiwyg / mdSource = 在标签上手动选的

	diskRO bool // 工作区外只读(语言服务器跳转开的标准库 / 依赖,不可保存)

	scopeHoverLn int    // 代码区悬停行(0 起),-1 = 无
	langPick     string // 手动语言(假文件名后缀,空 = 按路径)

	scopeDbgHover     bool   // -ed scope:hover 演示态
	scopeCacheVer     uint64 // 范围查询缓存(按缓冲区版本 + 光标行)
	scopeCacheLn      int
	scopeHoverLnCache int
	scopeCache        scopeSnap
}

// dirtyMemo 缓存「缓冲区文本与磁盘文本是否一致」的比较结果。
// 比较要把整篇缓冲区拼成字符串,大文件上每帧每个标签做一次会让主线程停滞数百毫秒(见 00:52 的栈),
// 所以按 (缓冲区版本, 磁盘文本指针与长度) 记忆:两者都没变就直接用上次结果。
type dirtyMemo struct {
	ok    bool
	ver   uint64
	saved *byte
	slen  int
	text  bool // 文本是否与磁盘不同
}

func (t *ideTab) dirty() bool {
	if t.diff || t.buf == nil {
		return false
	}
	return t.textDirty() || t.eolNow() != t.eolSaved()
}

func (t *ideTab) editBuffer() *editor.Buffer {
	if t.diff && t.dv != nil && t.dv.Editable {
		return t.dv.New
	}
	return t.buf
}

func (t *ideTab) hasEdits() bool {
	return t.dirty() || t.diff && t.dv != nil && t.dv.Editable && t.dv.New.Modified()
}

func (tab *ideTab) keepEditedPreview() {
	if !tab.preview {
		return
	}
	if tab.hasEdits() {
		tab.preview = false
	}
}

// textDirty 文本本身是否与磁盘版本不同(不含行尾)。
func (t *ideTab) textDirty() bool {
	// 长度不同必然不同:O(1) 的快路径,输入时每次击键都走这里。
	if t.buf.Len() != len(t.saved) {
		return true
	}
	ver := t.buf.Version()
	sp := unsafe.StringData(t.saved)
	m := &t.dirtyM
	if m.ok && m.ver == ver && m.saved == sp && m.slen == len(t.saved) {
		return m.text
	}
	diff := t.buf.String() != t.saved
	*m = dirtyMemo{ok: true, ver: ver, saved: sp, slen: len(t.saved), text: diff}
	return diff
}

// eolNow / eolSaved:当前选用的行尾 / 磁盘上的行尾(空 = LF)。改行尾本身也算未保存修改。
func (t *ideTab) eolNow() string {
	if t.eol == "" {
		return eolLF
	}
	return t.eol
}

func (t *ideTab) eolSaved() string {
	if t.eolDisk == "" {
		return eolLF
	}
	return t.eolDisk
}

func (t *ideTab) diffLabel() string {
	if t.label != "" {
		return t.label
	}
	return "HEAD ↔ 工作区"
}

func (t *ideTab) title() string {
	if t.isUntitled() {
		return t.untitled.name
	}
	name := baseName(t.path)
	if t.diff {
		return name + " (" + t.diffLabel() + ")"
	}
	return name
}

// ide 是编辑器与工作区的状态。
// 这里只放「只有 IDE 才有」的东西:编辑器标签、文件树展开状态、底部面板。
type ide struct {
	fs     workspace.FS
	git    map[string]string    // 相对路径 → M / A / U / …
	dirGit map[string]dirGitAgg // 目录 → 后代改动聚合(ide_tree_dir_git.go)
	headOf func(string) (string, bool)

	untitledSeq int
	renameSeq   uint64
	renameUndo  map[string]renamedBuffer

	tabs      []*ideTab
	linkMemo  linkMemo         // ⌘ 悬停可跳转的判定缓存(ide_link.go)
	linkProbe string           // 进行中的 LSP 跳转探测(路径:偏移)
	fileFolds map[string][]int // 文件折叠行号(关标签后再开恢复,ide_fold_logic.go)
	active    string
	tabs2     []*ideTab // 第二编辑器组(拆分)
	active2   string
	splitDir  int8      // 0 无 / 1 向右 / 2 向下(ide_split.go)
	splitFrac float32   // 主组占比 0.2–0.8,默认 0.5
	paneSel   int8      // 当前键盘焦点在哪个组
	cz        zoneTrack // 「你在哪」:⌘W 关标签还是关窗口(close_ctx.go)

	open map[string]bool // 文件树里展开的目录
	sel  string          // 文件树里选中的路径

	bottomOpen bool

	rightOpen          bool
	rightView          rightViewKind
	rightTerms         []*termPanel
	rightTerm          *termPanel
	rightTermSeq       int
	rightTermMenu      bool
	rightTermRename    *rightTermRename
	rightTermNoProject bool

	onSaved      func(path string) // 保存成功后(语言服务 didSave)
	onFileClosed func(string)
	beforeSave   func(*ideTab) // 保存前(设置:保存时格式化 / 去行尾空白)
	onDiskSnap   func(*ideTab) // 打开 / 保存后记录磁盘快照(外部修改检测)
	onReveal     func()        // 打开 / 激活标签时显示工作台
	closed       []string      // 最近关闭的文件标签(⇧⌘T 重新打开,最多 20 个)
	panelTop     float32       // 底部面板上缘(上一帧)
	bottomTab    string        // term / problems / output
	probScope    string        // 问题面板分段:open / ws
	probErr      bool          // 问题面板:仅显示错误
	termLines    []termLine
	termSt       ui.ScrollState
	tps          []*termPanel // 真实终端标签(真实模式),每个一个独立的 shell
	tpSel        int          // 当前终端标签
	lastActive   *ideTab      // 自动保存(失焦):上一帧的活动标签
	diffSave     *ideTab      // 正在后台写入的差异编辑。
	textSaves    map[string]*textSave
	termTabSt    ui.ScrollState
	termTabIx    int             // 标签条已滚入可见的终端下标
	termTabW     map[int]float32 // 各终端标签上一帧宽度
	panelW       float32         // 底部面板内容区宽度(上一帧)

	diffSelTab    *ideTab
	diffSelRange  editor.DiffLineRange
	restoreCancel func()
	replaceWrites map[string]bool

	sections      map[string]bool // 资源管理器区块折叠(大纲 / 时间线)
	rootShut      bool            // 「文件夹」区块(文件树本体)是否已折叠
	revealed      string          // 上次自动在文件树里定位的标签路径(ide_reveal.go)
	revealTo      string          // 待滚入可见的树行路径(自动定位后一次性消费)
	fltOpen       bool            // 文件树过滤条已展开(ide_tree_filter.go)
	fltInput      ui.Handle
	treeArea      ui.Handle
	treeMore      ui.Handle
	flt           string // 过滤关键字
	fltResult     treeFilterResult
	treeSt        ui.ScrollState // 文件树的滚动状态
	treeList      ui.ListState   // 文件树虚拟列表(只构建视口内行)
	treeLineBuf   []treeLine     // 拍平的树行(见 ide_tree_flat.go)
	treeLineKey   treeLineKey    // 拍平时的项目与文件操作状态
	treeOpRow     int
	treeOpenSet   map[string]bool // 拍平时展开的目录
	treeHit       int             // 目标行的行序号(-1 = 本帧没画到)
	treeH         float32         // 文件树视口高度(上一帧估算)
	tlMore        map[string]int  // 时间线:按文件多加载的条数上限
	tlIx          int             // 时间线键盘焦点行(-1 = 无)
	localTimeline bool
	historyList   *historyList

	strips         [2]editorStrip
	midDown        string     // 鼠标中键按下时所在的标签 id(抬起仍在同一标签才关闭)
	nav            []navPos   // 导航历史(位置栈)
	ni             int        // 历史里当前项的下标
	refs           *refsState // 底部「引用」分段的内容
	ov             ideOv      // 代码区浮层
	gotoLn         gotoLineUI // 转到行浮条(ide_goto.go)
	blameLine      int
	blameHoverAt   time.Time           // 悬停追溯文字的起始时刻(满 300ms 才出卡)
	edViewH        float32             // 上一帧编辑区的高度(浮层判断下方放不放得下)
	rvBarBelow     bool                // 本帧行内审查条贴在光标行下方(提交卡要让开)
	blameCardShow  bool                // 提交卡已显示
	blameCardPin   bool                // 调试 -ed blamecard 钉住提交卡(不随鼠标移开收起,便于截图)
	blameCardHover bool                // 鼠标在提交卡上
	blameLeaveAt   time.Time           // 鼠标离开追溯文字 / 提交卡的起始时刻(满 250ms 才收起)
	textCache      map[string]string   // 读盘缓存(引用 / 定义索引用)
	symCache       map[string]symEntry // 符号缓存
	textCacheBytes int
	symEpoch       uint64
	indexOpen      map[string]editor.Snapshot // 后台索引专用的只读快照。

	filesCache    []string // allFiles 的缓存
	recentFiles   []string
	visitSeq      uint64
	cycling       bool
	filesScan     *fileListScan
	filesEpoch    uint64
	pickerCatalog searchCatalog
	ruleCache     *projectRuleCache
	listCache     map[string][]workspace.Entry // 目录列表缓存
	listStamp     map[string]time.Time
	treeWatch     *treeWatchSession
	filterScan    *treeFilterScan
	filterLast    []string
	filterNext    time.Time
	// 目录列表的后台读取(见 ide_tree_async.go):缓存失效后不在界面线程同步读盘,否则磁盘慢 / 系统弹权限提示时整个界面冻住,
	listLast  map[string][]workspace.Entry // 每个目录最近一次读到的列表:重读期间继续显示它,树不闪空
	listPend  map[string]*treeDirRead      // 正在后台读的目录
	listAsync func(dir string)             // 由 App 接上;为 nil(测试 / 无窗口)时同步读
	hideDot   func() bool                  // 由 App 接上:true = 文件树不显示以 . 开头的文件 / 目录(偏好 explorer.showHidden 关);nil = 都显示

	diskSnaps    map[string]diskSnap // 已打开文件的磁盘快照(外部修改检测)
	extmodLast   time.Time
	extmodFocus  bool
	extmodBusy   bool
	extmodAlert  map[string]diskSnap // 已提示过的外部修改(同一快照不再弹)
	extmodStates map[string]extmodState
}

// termLine 是终端面板里的一行(带色段)。
type termLine struct {
	segs []termSeg
}
type termSeg struct {
	text string
	kind byte // 0 默认 / p 成功 / e 错误 / d 暗 / b 粗
}

// newIDE 建立 IDE 状态;demo 时用沙盒项目。
func newIDE() *ide {
	d := &ide{
		bottomOpen: true,
		bottomTab:  "term",
	}
	d.useFS(workspace.NewWithExternal(demo.Sandbox()), demo.GitStatus(), demo.HeadOf)
	d.open["src"], d.open["tests"] = true, true
	d.termLines = demoTermLinesFrom(demo.TermDemoLines())
	return d
}

// dropLists 清掉目录列表缓存、文件搜索缓存和拍平的文件树行(刷新 / 切换显示隐藏文件 / 文件变化后调用)。
// 树行缓存不会逐帧检查目录列表，必须一并清 treeLineBuf，下一帧才会重新读取并拍平。
func (d *ide) dropLists() {
	d.dropProjectRules()
	d.dropFileCatalog()
	d.listCache, d.listStamp, d.treeLineBuf = nil, nil, nil
	for _, read := range d.listPend {
		read.obsolete = true
	}
}

func (d *ide) dropFileCatalog() {
	if !d.fltActive() {
		d.filterLast = nil
	} else if d.filesCache != nil {
		d.filterLast = d.filesCache
	}
	if d.filterScan != nil {
		d.filterScan.stale = true
	}
	if d.filesScan != nil {
		d.filesScan.cancel()
		d.filesScan = nil
	}
	d.filesEpoch++
	d.pickerCatalog = searchCatalog{}
	d.filesCache, d.fltResult = nil, treeFilterResult{}
}

func (d *ide) useFS(fs workspace.FS, git map[string]string, head func(string) (string, bool)) {
	d.stopTreeWork()
	d.renameSeq++
	d.renameUndo = nil
	if d.restoreCancel != nil {
		d.restoreCancel()
		d.restoreCancel = nil
	}
	for _, tabs := range [][]*ideTab{d.tabs, d.tabs2} {
		for _, tab := range tabs {
			d.releaseTab(tab)
		}
	}
	d.fs, d.git, d.headOf = fs, git, head
	d.dirGit = nil
	d.tabs, d.tabs2, d.active, d.active2, d.sel = nil, nil, "", "", ""
	d.splitDir, d.splitFrac, d.paneSel = 0, 0, 0
	d.closed, d.fileFolds, d.lastActive = nil, nil, nil
	d.diffSave = nil
	d.textSaves = nil
	d.replaceWrites = nil
	d.open, d.sections, d.rootShut = map[string]bool{}, map[string]bool{}, false
	d.treeLineKey, d.treeOpenSet = treeLineKey{}, nil
	d.fltOpen, d.flt, d.fltResult = false, "", treeFilterResult{}
	d.revealed, d.revealTo = "", ""
	d.treeSt, d.treeList = ui.ScrollState{}, ui.ListState{}
	d.strips, d.midDown = [2]editorStrip{}, ""
	d.tlMore, d.diskSnaps, d.extmodLast = nil, nil, time.Time{}
	d.localTimeline, d.historyList = false, nil
	d.extmodBusy, d.extmodFocus, d.extmodAlert, d.extmodStates = false, false, nil, nil
	d.cz, d.gotoLn, d.linkMemo, d.linkProbe = zoneTrack{}, gotoLineUI{}, linkMemo{}, ""
	d.dropLists()
	d.listLast, d.listPend = nil, nil // 换了文件系统:上一个项目的目录列表不能当占位显示
	d.nav, d.ni, d.refs, d.ov = nil, 0, nil, ideOv{}
	d.recentFiles = nil
	d.visitSeq, d.cycling = 0, false
	d.invalidate()
}

// tab 返回 id 对应的标签(没有则 nil);两组编辑器都会找。
func (d *ide) tab(id string) *ideTab {
	for _, t := range d.tabs {
		if t.id == id {
			return t
		}
	}
	for _, t := range d.tabs2 {
		if t.id == id {
			return t
		}
	}
	return nil
}

func (d *ide) cur() *ideTab { return d.curOn(d.paneSel) }

func (d *ide) curOn(pane int8) *ideTab {
	if pane == 1 && d.splitDir != 0 {
		return d.tabOn(d.active2, d.tabs2)
	}
	return d.tabOn(d.active, d.tabs)
}

func (d *ide) tabOn(id string, tabs []*ideTab) *ideTab {
	for _, t := range tabs {
		if t.id == id {
			return t
		}
	}
	return nil
}

// tabByPath 按路径找首个非虚拟 / 非 diff 标签(恢复编辑器焦点用)。
func (d *ide) tabByPath(path string) *ideTab {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	for _, t := range d.tabs {
		if t != nil && t.virt == "" && !t.diff && t.path == path {
			return t
		}
	}
	for _, t := range d.tabs2 {
		if t != nil && t.virt == "" && !t.diff && t.path == path {
			return t
		}
	}
	return nil
}

func (d *ide) paneTabs(pane int8) []*ideTab {
	if pane == 1 && d.splitDir != 0 {
		return d.tabs2
	}
	return d.tabs
}

func (d *ide) paneActive(pane int8) *string {
	if pane == 1 && d.splitDir != 0 {
		return &d.active2
	}
	return &d.active
}

func (d *ide) focusFile(p string, pin bool) *ideTab {
	pane := d.paneSel
	tab := d.tabOn(p, d.paneTabs(pane))
	if tab == nil && d.splitDir != 0 {
		pane = 1 - pane
		tab = d.tabOn(p, d.paneTabs(pane))
	}
	if tab != nil {
		d.reveal()
		d.paneSel, *d.paneActive(pane), d.sel = pane, tab.id, p
		if pin {
			tab.preview = false
		}
	}
	return tab
}

// openFile 打开文件。pin=false 打开预览标签(替换已有的预览标签),pin=true 固定。
func (d *ide) openFile(p string, pin bool) {
	p = d.filePath(p)
	if d.focusFile(p, pin) != nil {
		return
	}
	t0 := time.Now()
	end := diag.SpanSlow("ide", "打开文件", 50*time.Millisecond, "path", p)
	defer func() {
		end()
		diag.PerfLog("ide", "打开文件", "path", p, "预览", !pin, "耗时", time.Since(t0))
	}()
	t := &ideTab{id: p, path: p, preview: !pin}
	if k := viewerKind(p); k != "" { // 图片 / 表格:不当文本读,交给查看器(ide_viewer.go)
		t.viewer, t.vw = k, &viewerState{}
	} else {
		d.loadText(t)
	}
	d.addTab(t)
	if t.buf != nil {
		d.extSetState(p, extUnchanged)
		if d.onDiskSnap != nil {
			d.onDiskSnap(t)
		}
	}
}

// loadText 把标签的内容当文本读进缓冲区;读不出 / 是二进制时写 t.err(由 errView 显示并给出口)。
func (d *ide) loadText(t *ideTab) {
	src, err := d.fs.Read(t.path)
	d.decodeTab(t, src, err)
	if t.err == "" {
		d.restoreFolds(t)
	}
}

func (d *ide) decodeTab(t *ideTab, src string, err error) {
	p := t.path
	t.tooLarge = errors.Is(err, workspace.ErrTooLarge)
	if err != nil {
		t.err = "无法打开:" + friendlyReadErr(err)
		ideLog.Warn("读取文件失败", "path", p, "err", err)
		return
	}
	text, format, err := decodeFileText(src, t.encoding.name)
	if err != nil {
		t.encodingIssue = true
		t.err = encodingHint
		if strings.IndexByte(src, 0) >= 0 {
			t.err = binaryHint(p)
		} else if t.encoding.name != "" {
			t.err = "无法按 " + t.encoding.label() + " 打开文件，请选择其他编码。"
		}
		ideLog.Warn("文件解码失败", "path", p, "encoding", t.encoding.name, "err", err)
		return
	}
	d.initFileText(t, text, format)
}

func (d *ide) initFileText(t *ideTab, text string, format fileEncoding) {
	t.err, t.encodingIssue, t.encoding = "", false, format
	t.buf = editor.NewBuffer(text)
	t.syncFileLanguage()
	t.saved = normEOL(text)
	t.dirtyM = dirtyMemo{ok: true, ver: t.buf.Version(), saved: unsafe.StringData(t.saved), slen: len(t.saved)}
	t.eol = detectEOL(text)
	t.eolDisk = t.eol
	t.eolManual = false
	t.st = &editor.State{Buffer: t.buf, ReadOnly: workspace.IsExternalPath(t.path) && t.diskRO}
}

// syncSavedFile 复用刚写入的内容更新同一文件中干净的标签，不重复读盘。
func (d *ide) syncSavedFile(p, src string) {
	var clean []*ideTab
	for _, tabs := range [][]*ideTab{d.tabs, d.tabs2} {
		if t := d.tabOn(p, tabs); t != nil && t.buf != nil && !t.diff && !t.dirty() {
			clean = append(clean, t)
		}
	}
	if len(clean) == 0 {
		return
	}
	text, format, err := decodeFileText(src, clean[0].encoding.name)
	if err != nil {
		return
	}
	eol := detectEOL(text)
	text = normEOL(text)
	for i, t := range clean {
		if (i == 0 || t.buf != clean[0].buf) && t.saved != text {
			setKeepCursor(t, text)
			t.buf.MarkSaved()
		}
		t.saved, t.eol, t.eolDisk = text, eol, eol
		t.eolManual = false
		t.encoding = format
	}
}

// openAt 打开文件并(在下一次渲染时)选中 line 行 [col,end) 列的范围。
func (d *ide) openAt(p string, line, col, end int, pin bool) {
	d.openFile(p, pin)
	if t := d.cur(); t != nil && (t.buf != nil || t.textLoad != nil || t.restoring) {
		t.reveal = &[3]int{line, col, end}
	}
}

// openRevDiff 打开某次提交里某个文件的对比标签(父提交 ↔ 该提交)。
func (d *ide) openRevDiff(short, p, old, nw string, pin bool) {
	id := "diff:rev-" + short + ":" + p
	d.reveal()
	if t := d.tab(id); t != nil {
		if pin {
			t.preview = false
		}
		d.active = id
		return
	}
	d.addDiffTab(id, p, short+" 的改动", old, nw, pin)
}

// openTimelineDiff 在预览对比标签里打开文件历史(单击替换、双击固定;同一文件复用 diff:tl: 标签)。
func (d *ide) openTimelineDiff(hash, short, p, old, nw, label string, pin bool) {
	id := timelineDiffID(p)
	if t := d.tab(id); t != nil {
		d.applyDiffSnapshot(t, old, nw, label, hash, pin)
		if d.tabOn(id, d.paneTabs(d.paneSel)) != t {
			d.paneSel = 1 - d.paneSel
		}
		*d.paneActive(d.paneSel), d.sel = id, p
		return
	}
	d.addDiffTab(id, p, label, old, nw, pin)
	if t := d.tab(id); t != nil {
		t.dk, t.revHash = dkTimeline, hash
		t.dv.Editable = false
	}
}

// applyDiffSnapshot 把已打开的差异标签换成新的两侧内容与说明。
func (d *ide) applyDiffSnapshot(t *ideTab, old, nw, label, hash string, pin bool) {
	if pin {
		t.preview = false
	}
	md := diffMediaState(t.path, old, nw)
	if md != nil && !md.textOK {
		t.imgd = md
		old, nw = "", ""
	} else {
		t.imgd = nil
	}
	if t.dv == nil {
		return
	}
	t.dv.Old.Reset(old)
	t.dv.New.Reset(nw)
	t.dvOld, t.dvNew, t.label, t.revHash = old, nw, label, hash
	t.dk = dkTimeline
}

func (d *ide) addDiffTab(id, p, label, oldSrc, newSrc string, pin bool) {
	t := &ideTab{id: id, path: p, diff: true, label: label, preview: !pin, dvOld: oldSrc, dvNew: newSrc}
	t.dv, t.imgd = makeDiffState(p, oldSrc, newSrc)
	d.addTab(t)
}

func makeDiffState(p, oldSrc, newSrc string) (*editor.DiffState, *imgDiffState) {
	lang := editor.LanguageFor(path.Base(p))
	md := diffMediaState(p, oldSrc, newSrc)
	if md != nil && !md.textOK { // 图片 / 二进制:缓冲区留空,免得把字节当文本逐行算差异
		oldSrc, newSrc = "", ""
	}
	old, nw := editor.NewBuffer(oldSrc), editor.NewBuffer(newSrc)
	old.SetLanguage(lang)
	nw.SetLanguage(lang)
	return &editor.DiffState{Old: old, New: nw, ContextLines: 4}, md
}

func (d *ide) addTab(t *ideTab) {
	d.addTabTo(d.paneSel, t)
}

// reveal 通知应用「有标签要显示」:工作区收着就展开,免得在不可见的地方悄悄开了标签。
func (d *ide) reveal() {
	if d.onReveal != nil {
		d.onReveal()
	}
}

func (d *ide) addTabTo(pane int8, t *ideTab) {
	d.reveal()
	tabs := &d.tabs
	active := &d.active
	if pane == 1 && d.splitDir != 0 {
		tabs, active = &d.tabs2, &d.active2
	}
	if t.preview {
		for index, previous := range *tabs { // 替换已有预览标签,原位
			previous.keepEditedPreview()
			if previous.preview {
				d.saveFolds(previous)
				d.releaseTab(previous)
				(*tabs)[index] = t
				*active, d.sel = t.id, t.path
				return
			}
		}
	}
	at := len(*tabs)
	for i, o := range *tabs {
		if o.id == *active {
			at = i + 1
		}
	}
	*tabs = append(*tabs, nil)
	copy((*tabs)[at+1:], (*tabs)[at:])
	(*tabs)[at] = t
	*tabs = reorderPinnedTabs(*tabs)
	*active, d.sel = t.id, t.path
}

// closeTab 在两组中关闭同一文件。先记住两组，关闭主组时次组可能移到主组。
func (d *ide) closeTab(id string) {
	for _, group := range [][]*ideTab{d.tabs, d.tabs2} {
		if tab := d.tabOn(id, group); tab != nil {
			d.closeEditorTab(tab)
		}
	}
}

func (model *ide) releaseTab(tab *ideTab) {
	tab.closeInline()
	tab.stopLens()
	tab.clearMarkdown()
	if model.gotoLn.tab == tab {
		model.gotoLn = gotoLineUI{}
	}
	if model.ov.renameTab == tab {
		model.ov = ideOv{}
	}
	if _, ok := model.renameUndo[tab.path]; ok {
		model.renameUndo = nil
	}
	model.detachTextLoad(tab)
	tab.cancelDiffLoad()
	tab.cancelLargeRead()
	if model.lastActive == tab {
		model.lastActive = nil
	}
	if model.diffSelTab == tab {
		model.diffSelTab = nil
	}
	if tab.buf != nil && !tab.diff {
		if model.onFileClosed != nil {
			left, right := model.tabOn(tab.id, model.tabs), model.tabOn(tab.id, model.tabs2)
			if (left == nil || left == tab) && (right == nil || right == tab) {
				model.onFileClosed(tab.path)
			}
		}
		delete(model.symCache, tab.path)
		model.symEpoch++
	}
}

// closeEditorTab 只关闭指定标签。组内优先选右邻，最后一个标签关闭后收起空组。
func (d *ide) closeEditorTab(t *ideTab) {
	for pane, group := range [][]*ideTab{d.tabs, d.tabs2} {
		i := slices.Index(group, t)
		if i < 0 {
			continue
		}
		tabs, active := d.paneTabSlice(int8(pane)), d.paneActive(int8(pane))
		d.saveFolds(t)
		d.releaseTab(t)
		*tabs = slices.Concat(group[:i], group[i+1:])
		if isFileTab(t) && !t.diff && !(workspace.IsExternalPath(t.path) && t.diskRO) {
			d.closed = append(d.closed, t.path)
			if len(d.closed) > 20 {
				d.closed = d.closed[len(d.closed)-20:]
			}
		}
		if len(*tabs) == 0 {
			*active = ""
			d.removePane(int8(pane))
		} else if *active == t.id {
			*active = (*tabs)[min(i, len(*tabs)-1)].id
		}
		d.syncTreeAfterTabClose(t.path)
		return
	}
}

// save 保存当前文件。
func (d *ide) save() error { return d.saveTab(d.cur()) }

func (a *App) saveCurrent() {
	tab := a.ide.cur()
	if tab.isUntitled() {
		a.saveUntitled(tab, nil)
		return
	}
	if a.extmodSaveIntercept() {
		return
	}
	if tab != nil && tab.diff {
		a.saveDiffEdits(tab)
		return
	}
	a.saveText(tab, false)
}

func (d *ide) saveTab(t *ideTab) error {
	if t == nil || t.diff || t.buf == nil {
		return nil
	}
	if err := d.checkTextSave(t); err != nil {
		return err
	}
	end := diag.SpanSlow("ide", "保存文件", 100*time.Millisecond, "path", t.path)
	defer end()
	if d.beforeSave != nil {
		d.beforeSave(t)
	}
	t.keepEditedPreview()
	s := t.buf.String()
	eol := t.targetEOL()
	written, err := t.encoding.encode(withEOL(s, eol))
	if err != nil {
		return err
	}
	if err := d.fs.Write(t.path, written); err != nil {
		ideLog.Error("保存失败", "path", t.path, "err", err)
		return err
	}
	d.finishTextSave(t, s, eol, t.buf.Version(), true)
	return nil
}

// finishTextSave 发布成功写入的版本，共享缓冲区的分栏使用同一份已保存内容。
func (d *ide) finishTextSave(t *ideTab, text, eol string, version uint64, recordSnap bool) {
	for _, tabs := range [][]*ideTab{d.tabs, d.tabs2} {
		for _, tab := range tabs {
			if tab.buf != t.buf {
				continue
			}
			tab.saved, tab.eolDisk = text, eol
			if !tab.eolManual {
				tab.eol = eol
			}
			tab.draftRecovered = false
		}
	}
	d.extSetState(t.path, extUnchanged)
	if t.buf.Version() == version {
		t.buf.MarkSaved()
	}
	if d.onSaved != nil {
		d.onSaved(t.path)
	}
	d.symEpoch++
	d.textCacheBytes -= len(d.textCache[t.path])
	delete(d.textCache, t.path)
	delete(d.symCache, t.path)
	if path.Base(t.path) == ".gitignore" || path.Base(t.path) == ".editorconfig" {
		d.dropLists()
	}
	if recordSnap && d.onDiskSnap != nil {
		d.onDiskSnap(t)
	}
	ideLog.Info("已保存", "path", t.path, "bytes", len(text))
}

// fileGit 返回文件在工作区的 Git 状态("" = 未改动)。
func (d *ide) fileGit(p string) string { return d.git[p] }

func demoTermLinesFrom(in []demo.TermLine) []termLine {
	out := make([]termLine, len(in))
	for i, ln := range in {
		segs := make([]termSeg, len(ln.Segs))
		for j, s := range ln.Segs {
			segs[j] = termSeg{text: s.Text, kind: s.Kind}
		}
		out[i] = termLine{segs: segs}
	}
	return out
}

// seedDemo 摆出设计稿里 IDE 的初始标签:router.rs(当前)、router_test.rs(有未保存修改)、
// Cargo.toml(预览)、router.rs 的对比标签。
func (d *ide) seedDemo() {
	d.openFile("src/router.rs", true)
	d.openFile("tests/router_test.rs", true)
	if t := d.tab("tests/router_test.rs"); t != nil {
		t.saved = "// 磁盘上的版本\n" // 与缓冲区不同 = 有未保存修改
	}
	d.openFile("Cargo.toml", false)
	d.active = "src/router.rs"
	d.sel = "src/router.rs"
	if t := d.tab("src/router.rs"); t != nil && t.st != nil {
		t.st.GoTo(editor.Pos{Line: 16, Col: 57})
	}
}

// tpc 返回当前终端标签(没有就建一个,真正的 shell 要等面板量出大小才启动)。
func (d *ide) tpc() *termPanel {
	if len(d.tps) == 0 {
		d.tps = []*termPanel{{}}
		d.tpSel = 0
	}
	if d.tpSel < 0 || d.tpSel >= len(d.tps) {
		d.tpSel = len(d.tps) - 1
	}
	return d.tps[d.tpSel]
}

func (d *ide) terminals(yield func(*termPanel) bool) {
	for _, tp := range d.tps {
		if !yield(tp) {
			return
		}
	}
	for _, tp := range d.rightTerms {
		if !yield(tp) {
			return
		}
	}
}
