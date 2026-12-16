// Package app 是 gode 原生编辑器的界面。
package app

import (
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"gode/internal/demo"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/lsp"
	"gode/internal/macos"
	"gode/internal/prefs"
	"gode/internal/projects"
	"gode/internal/theme"
	"gode/internal/update"
	"gode/internal/vcs"
	"gode/internal/workspace"
)

var log = diag.L("app")

type Screen string

const (
	ScreenWork     Screen = "work"
	ScreenSettings Screen = "settings"
)

// App 的界面状态只在主线程读写,后台结果经 win.Update 应用。
type App struct {
	win        *mygo.Window
	winMenus   titleMenuState
	secondary  bool
	runDemo    bool
	fakeLights bool
	devBadge   string
	clock      func() time.Time

	pal        theme.Palette
	defaultPal string
	sch        theme.Scheme
	accent     string
	tk         *theme.Tokens
	prefs      *prefs.Store
	look       windowAppearance
	density    int
	radius     int
	brand      brand

	ide                              *ide
	ux                               uxState
	edTheme, brTheme, csvTh          *editor.Theme
	edThemeKey, brThemeKey, csvThKey string
	refHlKey, mdCodeKey, mdCellKey   string
	refHlCache                       map[string][]ui.Span
	mdCodeHl                         map[string][][]ui.Span
	mdCell                           *markdown.Options
	projRealOf, projReal             string
	diffReadSlots                    chan struct{}
	textReadSlots                    chan struct{}
	codeActs                         []lsp.CodeAction
	lb                               *lightboxState
	mmCache                          map[string]*mmCached
	mmView                           mmViewer
	md                               *markdown.Options
	mdParsing                        bool
	mdPictures                       mdPictureCache
	mdThemeKey                       string
	folds                            map[string]bool
	foldAt                           map[string]time.Time
	foldSt                           map[string]*ui.ScrollState
	hlKey                            string
	hlCache                          map[string][]ui.Span

	proj                                                 string
	reg                                                  *projects.Store
	ws                                                   *projects.Workspace
	repos                                                []*repoEntry
	repoAct                                              int
	solo                                                 *soloState
	pd                                                   projDlg
	projOpen                                             map[string]bool
	repo                                                 vcs.Repo
	branch                                               string
	sc                                                   scmState
	cw                                                   *commitWizard
	cf                                                   map[string]*confState
	headC                                                headCache
	history                                              *fileHistory
	projectOptions                                       map[string]string
	goTask                                               *goTask
	breakpoints                                          map[string][]int
	graphTab                                             graphTabState
	gi                                                   map[string]*gitInfo
	lspH                                                 lspHub
	completion                                           *completionSession
	lspJobs                                              map[string]*lspJob
	lspJobOrder                                          []string
	wsDiagDemo                                           string
	demoExtra                                            bool
	sr                                                   searchState
	fo                                                   fileOp
	filesFocus                                           bool
	focusEditor                                          *ideTab
	quitApproved                                         bool
	editorBindings                                       []editor.Binding
	rightPanelBinding, termFindBinding, termClearBinding keyBinding
	shortcutBindings                                     map[string]keyBinding
	treeClip                                             fileTreeClip
	extHold                                              bool
	extQueue                                             []string

	screen                     Screen
	nav                        string
	sideOpen                   bool
	fit                        autoFit
	zenLayout                  *projectLayout
	ly                         layoutSizes
	winW, winH, wsW, stageW    float32
	splitBox                   ui.Rect
	navSwapKey                 string
	navSwapAt                  time.Time
	navDropKey                 string
	navDropAt                  time.Time
	navDropIdx                 int
	navDropRate                float64
	slotLife                   map[string]*slotLife
	sideOvlAt, flashAt         time.Time
	panelFlashAt               time.Time
	out                        outState
	termRen                    termRen
	termGlyphs                 termGridCache
	termFocus, termFocusWithin *termPanel
	termPasteReq               *termPanel
	blinkPending               bool
	diffPref                   int
	pq                         palState
	paletteOn                  bool
	qp                         *qpState
	set                        settingsState
	settingSave                settingSaveState
	setTab                     string
	popup                      string
	popSeen, popClosing        string
	popAt, popCloseAt          time.Time
	dlgSeen, dlgClosing        string
	dlgAt, dlgCloseAt          time.Time
	motionCatOpen              bool
	motionReplayKey            string
	motionReplayAt             time.Time
	sessions                   projectSessions
	drafts                     projectDrafts

	copyText, toast string
	delUndo         kit.UndoSlot
	nt              *noticeStore
	upd             *update.Runner
	updSt           updState
	update          string
	updSilent       bool
	updNoticed      string
	pmu             sync.Mutex
	pend            []func()
	faults          map[string]*viewFault
	guardAlways     bool
	perfLastView    time.Time
	svc             ui.Services
	driveFrames     bool
}

type Options struct {
	Palette, Scheme, Accent string
	Screen                  Screen
	FakeLights              bool
	Prefs                   *prefs.Store
	DevBadge                string
	Secondary, Demo         bool
	SessionHome             string
}

func New(o Options) *App {
	if o.Prefs == nil {
		o.Prefs = prefs.Memory()
	}
	if o.Screen != ScreenSettings {
		o.Screen = ScreenWork
	}
	model := &ide{}
	if o.Demo {
		model = newIDE()
	}
	a := &App{
		pal: theme.Find(o.Palette), defaultPal: o.Palette, sch: theme.FindScheme(o.Scheme), accent: o.Accent,
		screen: o.Screen, sideOpen: true, nav: "files", setTab: "appearance",
		ide: model, prefs: o.Prefs, density: 1, radius: 1,
		fakeLights: o.FakeLights, devBadge: o.DevBadge, secondary: o.Secondary, runDemo: o.Demo,
		folds: map[string]bool{}, foldAt: map[string]time.Time{}, projOpen: map[string]bool{},
	}
	if !o.Demo {
		a.ide.useFS(workspace.NewWithExternal(workspace.NewMem("", nil)), nil, nil)
		a.applyProjectLayout(projectLayout{})
	}
	a.validateSettingRanges()
	a.loadProjectSessions(o.SessionHome)
	if o.SessionHome != "" && !o.Demo && !o.Secondary {
		a.history = newFileHistory(o.SessionHome)
	}
	a.applyPrefs()
	a.ide.onSaved = a.lspSaved
	a.ide.onFileClosed = a.closeLanguageFile
	a.ide.beforeSave = a.beforeSave
	a.ide.onDiskSnap = a.recordDiskSnap
	a.ide.onReveal = a.ensureWorkspace
	a.ide.listAsync = a.listDirAsync
	a.ide.hideDot = func() bool { return !a.prefs.Bool(pTreeHidden, true) }
	return a
}

func (a *App) retheme() {
	sch := a.sch
	sch.RK *= [3]float32{.55, 1, 1.35}[a.radius]
	sch.RowH = theme.Px(sch.RowH) + float32(a.density-1)*2
	a.tk = theme.Resolve(a.tintedPal(a.pal), sch, a.accent)
	a.edTheme, a.brTheme, a.csvTh = nil, nil, nil
	a.hlKey, a.refHlKey, a.mdCodeKey = "", "", ""
	a.tk.ReduceTransp = macos.ReduceTransparency() || macos.IncreaseContrast()
	kit.Use(a.tk)
	a.syncTermColors()
	a.md, a.ux.rt = nil, nil
	log.Debug("主题", "palette", a.pal.ID, "scheme", a.sch.ID)
	if a.win != nil {
		a.syncNativeAppearance()
	}
	if !a.secondary {
		a.syncBrand()
	}
}

func (a *App) SetRepo(repo vcs.Repo) {
	a.headC.reset()
	a.gi = nil
	a.repo, a.branch = repo, ""
	if repo != nil {
		a.branch = repo.Current()
	}
}

func (a *App) BranchName() string { return a.branch }
func (a *App) NavID() string      { return a.nav }

func (a *App) SetWindow(win *mygo.Window) {
	a.win = win
	if win != nil {
		win.OnClosed(a.ide.stopTreeWork)
		a.syncWindowTitle()
		a.syncNativeAppearance()
		a.syncWallpaper(false)
		a.redraw()
	}
	a.ensureWindowCloseHook()
}

var viewFirstFrame sync.Once

func (a *App) View(c *ui.Context) {
	viewFirstFrame.Do(diag.MarkFirstFrame)
	started := time.Now()
	var gap time.Duration
	if !a.perfLastView.IsZero() {
		gap = started.Sub(a.perfLastView)
	}
	a.perfLastView = started
	defer func() { diag.RecordUIFrame(time.Since(started), gap) }()
	defer diag.SpanSlow("app", "构建界面", 33*time.Millisecond, "页面", string(a.screen), "弹层", a.popup)()
	defer func() {
		if value := recover(); value != nil {
			diag.Report("界面构建", value)
			panic(value)
		}
	}()
	kit.SetViewActive(a.win != nil && a.win.IsFocused())
	a.syncWindowAppearance(c)
	c.SetTheme(a.tk.UITheme())
	c.SetMenuPresentation(ui.PopoverMenus)
	a.winW, a.winH = c.Size()
	a.svc = c.Services()
	a.fitPanels()
	a.trackLayout()
	a.reposTick()
	a.shortcuts(c)
	if a.popup == "" {
		a.popSeen = ""
	}
	if a.qp == nil && a.dlgSeen == "quick" {
		a.dlgSeen = ""
	}
	a.extmodTick()
	if wait := a.releaseScanDocuments(); wait > 0 {
		c.After(wait)
	}
	focusBefore := a.focusEditor
	if a.projectBool("editor.codelens", false) {
		for _, group := range [][]*ideTab{a.ide.tabs, a.ide.tabs2} {
			for _, tab := range group {
				if tab.buf != nil && tab.lensVersion != tab.buf.Version()+1 {
					tab.lensVersion = tab.buf.Version() + 1
					a.ide.symEpoch++
				}
			}
		}
	}
	a.root(c)
	for tp := range a.ide.terminals {
		if tp.t != nil {
			tp.t.SetHidden(!a.visibleTerminal(tp))
		}
	}
	if wait := a.autosave(); wait > 0 {
		c.After(wait)
	}
	if session := a.completion; session != nil && (!a.currentCompletion(session) || a.win != nil && focusBefore != session.tab && !session.tab.st.Focused()) {
		a.closeCompletion()
	}
	if a.focusEditor == focusBefore {
		a.focusEditor = nil
	}
	a.autoPersist()
	a.settingSaveTick(c)
	a.draftTick(c)
}

func (a *App) SetClock(clock func() time.Time) { a.clock = clock }

func (a *App) now() time.Time {
	if a.clock != nil {
		return a.clock()
	}
	return time.Now()
}

func (a *App) SeedDemoExtras() {
	a.runDemo, a.demoExtra = true, true
	a.ide.useFS(workspace.NewWithExternal(demo.Sandbox()), demo.GitStatus(), demo.HeadOf)
	a.ide.open["src"], a.ide.open["tests"] = true, true
	a.ide.termLines = demoTermLinesFrom(demo.TermDemoLines())
	a.ide.seedDemo()
	a.SetRepo(demo.Repo())
	a.seedDemoRegistry()
	demo.SeedOutput(a.outAppend)
}

func (a *App) SetPopup(key string) { a.popup = key }

func (a *App) shortcuts(c *ui.Context) {
	if a.copyText != "" {
		c.WriteClipboard(a.copyText)
		a.copyText = ""
	}
	if panel := a.termPasteReq; panel != nil {
		a.termPasteReq = nil
		a.pasteTerminalClipboard(panel, c.Services())
	}
	if a.screen == ScreenSettings && a.set.recID != "" {
		return
	}
	if a.fo.active() && !a.fo.creating() {
		if a.fileTreeShown() && !a.ide.rootShut && !a.ide.fltOpen {
			return
		}
		a.fo = fileOp{}
	}
	if a.shortcutHit(c, "rightPanel") {
		if !c.ShortcutRepeated() {
			a.toggleRightPanel()
		}
		return
	}
	if a.termShortcuts(c) || a.editorShortcuts(c) || a.workbenchShortcuts(c) {
		return
	}
	if a.shortcutHit(c, "wrap") {
		a.toggleWrap()
		return
	}
	if a.fileTreeKeysActive(c) && !a.visibleTerminal(a.termFocusWithin) {
		selected := a.ide.sel
		switch {
		case selected != "" && c.Shortcut(ui.Cmd, ui.KeyBackspace):
			a.askDelete(selected, workspace.IsDir(a.ide.fs, selected))
			return
		case selected != "" && c.Shortcut(ui.Cmd, ui.KeyEnter):
			if !workspace.IsDir(a.ide.fs, selected) {
				a.openSide(selected, true)
			}
			return
		case selected != "" && c.Shortcut(ui.Cmd, ui.KeyC):
			if !workspace.IsDir(a.ide.fs, selected) {
				a.treeCopyFile(selected, false)
			}
			return
		case selected != "" && c.Shortcut(ui.Cmd, ui.KeyX):
			if !workspace.IsDir(a.ide.fs, selected) {
				a.treeCopyFile(selected, true)
			}
			return
		case c.Shortcut(ui.Cmd, ui.KeyV):
			if selected != "" && !workspace.IsDir(a.ide.fs, selected) {
				selected = parentDir(selected)
			}
			a.treePasteFile(selected)
			return
		}
	}
	switch {
	case a.shortcutHit(c, "nav"):
		a.sideOpen = !a.sideOpen
	case a.shortcutHit(c, "goFiles"):
		a.switchNav("files")
	case a.shortcutHit(c, "goSearch"):
		a.switchNav("search")
	case a.shortcutHit(c, "goScm"):
		a.switchNav("scm")
	case a.motionCatOpen && c.Shortcut(0, ui.KeyEscape):
		a.closeMotionCatalog()
	case a.paletteOn && !a.pq.composing && c.Shortcut(0, ui.KeyEscape):
		a.closePalette()
	case a.shortcutHit(c, "palette"):
		if a.paletteOn {
			a.closePalette()
		} else {
			a.openPalette()
		}
	case a.shortcutHit(c, "findFile"):
		a.openPaletteMode("files")
	case a.shortcutHit(c, "runCommand"):
		a.openPaletteMode("commands")
	case a.shortcutHit(c, "newWin"):
		if !a.secondary {
			a.SpawnNewWindow(a.proj)
		}
	case a.shortcutHit(c, "search"):
		a.OpenSearch()
	case a.shortcutHit(c, "scm"):
		a.OpenSCM()
	case a.shortcutHit(c, "symbols"):
		a.OpenQuick("symbols", "")
	case a.shortcutHit(c, "panel"):
		a.screen = ScreenWork
		a.ide.bottomOpen = !a.ide.bottomOpen
	case a.shortcutHit(c, "panelMax"):
		if !c.ShortcutRepeated() {
			a.togglePanelMax()
		}
	case c.Shortcut(ui.Ctrl, ui.KeyMinus):
		a.navGo(-1)
	case c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyMinus):
		a.navGo(1)
	case a.shortcutHit(c, "save"):
		a.saveCurrent()
	case a.shortcutHit(c, "settings"):
		a.openSettings(a.setTab)
	case a.screen == ScreenSettings && !a.paletteOn && a.set.query == "" && c.Shortcut(0, ui.KeyEscape):
		a.closeSettings()
	case a.sideOpen && a.useSideDrawer() && !a.sr.composing && c.Shortcut(0, ui.KeyEscape):
		a.sideOpen = false
	}
}
