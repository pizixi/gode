package app

import (
	"github.com/egoist/mygo/ui"
	"gode/internal/theme"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gode/internal/demo"
	"gode/internal/diag"
	"gode/internal/projects"
	"gode/internal/vcs"
	"gode/internal/workspace"
)

// 工作区与多仓库(设计稿「项目与工作区」「多仓库 Git」两页)。
//
//	单项目:a.ide.fs 是一个文件夹,a.repo / a.sc 就是它的仓库与状态(原有行为不变)。
//	工作区:a.ide.fs 是 workspace.Multi(顶层 = 各文件夹),a.repos 每个文件夹一项;
//	        a.repo / a.sc 始终是「活动仓库」的,切换活动仓库 = 换掉它们并重读。

// repoEntry 是工作区里一个文件夹的仓库信息。
type repoEntry struct {
	name    string // 顶层节点名(= Multi 根名,也是路径第一段);嵌套仓库是「父文件夹内相对路径」
	prefix  string // 文件树路径前缀(根 = name;嵌套 = 父文件夹名/相对路径)
	kind    string // 嵌套仓库的类别:"子模块"(.gitmodules 里有)/"嵌套",根为空
	parent  int    // 嵌套仓库所属根的序号(根为 0,无意义)
	dir     string // 绝对目录(演示是虚拟路径)
	repo    vcs.Repo
	checked bool // 已经探测过是不是仓库(真实模式异步探测)

	branch        string
	ahead, behind int
	changes       []vcs.Change // 非活动仓库的最近一次状态(树上的状态色、总览行的改动数)
	loaded        bool
	loading       bool
	last          time.Time
	msg           string // 该仓库未提交的说明草稿(切换活动仓库时保留)
	busy          string // 正在对这个仓库执行的操作(拉取 / 推送 / 同步 / 储藏),空 = 空闲
	opErr         string // 最近一次操作失败的原因(总览行显示「重试」)
	retry         string // 失败操作的名字,点「重试」再做一遍
}

// soloState 是进入工作区前的单项目现场,退出工作区时还原。
type soloState struct {
	fs   workspace.FS
	git  map[string]string
	head func(string) (string, bool)
	repo vcs.Repo
	proj string
	sc   scmState
}

// SetRegistry 注入项目与工作区存储(真实:磁盘;演示:内存)。
func (a *App) SetRegistry(r *projects.Store) { a.reg = r }

// demoWs 工作区数据是不是演示的(内存存储 = 演示或测试,成员取自 demo 数据而不是磁盘)。
func (a *App) demoWs() bool { return a.runDemo }

// SeedDemoRegistry 演示模式启动时调用:内存存储里放演示工作区。
func (a *App) SeedDemoRegistry() { a.seedDemoRegistry() }

// registry 保证有存储(测试里没注入时用内存的)。
func (a *App) registry() *projects.Store {
	if a.reg == nil {
		a.reg = projects.NewMem()
	}
	return a.reg
}

// multiRoot 当前是不是多根工作区。
func (a *App) multiRoot() bool { return a.ws != nil && len(a.repos) > 0 }

// activeWsID 当前工作区的 id("" = 没有)。
func (a *App) activeWsID() string {
	if a.ws == nil {
		return ""
	}
	return a.ws.ID
}

// ───────── 演示数据 ─────────

// seedDemoRegistry 演示 / 截图:内存存储里放「全栈工作区」(3 个文件夹)与一个手动添加的非仓库项目。
func (a *App) seedDemoRegistry() {
	r := projects.NewMem()
	known := map[string]bool{}
	for _, f := range demo.Discovered() {
		known[projects.Clean(f.Path)] = true
	}
	demoPrefix := projects.Clean("/demo") + string(filepath.Separator)
	r.Exists = func(p string) bool { return known[p] || strings.HasPrefix(p, demoPrefix) }
	_, _ = r.AddProject("/demo/design-assets")
	_, _ = r.AddProject("/demo/empty-lab")
	_, _ = r.SaveWorkspace(projects.Workspace{ID: "ws-fullstack", Name: "全栈工作区", Folders: []projects.Folder{
		{Path: "/demo/router-demo"}, {Path: "/demo/web-dashboard"}, {Path: "/demo/docs-site"},
	}})
	_, _ = r.SaveWorkspace(projects.Workspace{ID: "ws-content", Name: "文档与素材", Folders: []projects.Folder{ // 第二个工作区:演示工作区之间的拖拽换序
		{Path: "/demo/docs-site"}, {Path: "/demo/design-assets"},
	}})
	a.reg = r
	a.projOpen["ws-fullstack"] = true
}

// ───────── 侧栏数据 ─────────

// sideProjects 返回已保存的项目文件夹。
func (a *App) sideProjects() []projects.ProjectInfo {
	var out []projects.ProjectInfo
	for _, p := range a.registry().Projects() {
		name := a.registry().ProjectName(p)
		if name == "" {
			name = filepath.Base(p)
		}
		out = append(out, projects.ProjectInfo{ID: "path:" + p, Name: name, Path: p})
	}
	return out
}

// memberOfWorkspace 某个文件夹属于哪些工作区的成员(侧栏里成员文件夹折进工作区,不再单独列)。
func (a *App) memberOfWorkspace(path string) bool {
	return len(a.registry().WorkspacesOf(path)) > 0
}

// projectByPath 按目录找侧栏项目(没有会话的文件夹也能找到)。
func (a *App) projectByPath(path string) (projects.ProjectInfo, bool) {
	c := projects.Clean(path)
	for _, p := range a.sideProjects() {
		if projects.Clean(p.Path) == c {
			return p, true
		}
	}
	return projects.ProjectInfo{}, false
}

// isRepoDir 这个文件夹是不是仓库(侧栏的「非仓库」标签)。演示按沙盒数据,真实看 .git。
func (a *App) isRepoDir(path string) bool {
	if a.demoWs() {
		folder := projects.Clean(path)
		return folder != projects.Clean("/demo/empty-lab") && folder != projects.Clean("/demo/design-assets")
	}
	return dirHasGit(path)
}

// ───────── 激活与退出 ─────────

// folderSrc 是构建多根文件系统时每个文件夹的来源。
type folderSrc struct {
	name, path string
	fs         workspace.FS
	repo       vcs.Repo
	git        map[string]string
	head       func(string) (string, bool)
	nested     []demo.WsNested
}

// ActivateWorkspace 切到某个工作区:文件树 / 搜索变成多根,源代码管理按仓库分开。
func (a *App) ActivateWorkspace(id string) {
	a.selectWorkspace(id, nil)
}

func (a *App) selectWorkspace(id string, onOpen func()) {
	w, ok := a.registry().Workspace(id)
	if !ok {
		a.toast = "工作区不存在"
		return
	}
	if a.ws != nil && a.ws.ID == id {
		if onOpen != nil {
			onOpen()
		}
		return
	}
	a.confirmProjectSwitch(func() {
		if a.activateWorkspace(w) && onOpen != nil {
			onOpen()
		}
	})
}

func (a *App) activateWorkspace(w projects.Workspace) bool {
	defer diag.SpanSlow("app", "切换工作区", 300*time.Millisecond)()
	var src []folderSrc
	if a.demoWs() { // 演示:成员从演示数据里按路径取
		all := demo.WorkspaceFolders()
		for _, f := range w.Folders {
			for _, d := range all {
				if projects.Clean(d.Path) == f.Path {
					src = append(src, folderSrc{name: f.Label(), path: f.Path, fs: d.FS, repo: d.Repo, git: d.Git, head: d.Head, nested: d.Nested})
					break
				}
			}
		}
	} else {
		for _, f := range w.Folders {
			src = append(src, folderSrc{name: f.Label(), path: f.Path, fs: workspace.NewOS(f.Path)})
		}
	}
	if len(src) == 0 {
		a.toast = "这个工作区里的文件夹都找不到"
		return false
	}
	a.rememberLeavingProject()
	log.Info("进入工作区", "id", w.ID, "name", w.Name, "folders", len(w.Folders))
	if a.ws == nil {
		a.solo = &soloState{fs: a.ide.fs, git: a.ide.git, head: a.ide.headOf, repo: a.repo, proj: a.proj, sc: a.sc}
	}
	roots := make([]workspace.Root, len(src))
	for i, s := range src {
		roots[i] = workspace.Root{Name: s.name, FS: s.fs}
	}
	multi := workspace.NewMulti(w.Name, roots)
	a.ws = &w
	a.repos = nil
	for i, s := range src {
		nm := multi.Roots()[i].Name
		e := &repoEntry{name: nm, prefix: nm, dir: s.path, repo: s.repo, checked: s.repo != nil || a.demoWs()}
		if s.repo != nil {
			e.branch = s.repo.Current()
		}
		a.repos = append(a.repos, e)
	}
	if !a.demoWs() {
		a.proj = w.Primary()
	}
	a.switchProjectFS(a.wrapIDE(multi), nil, a.headOfRepo)
	a.repoAct = 0
	a.sc = scmState{gen: a.sc.gen + 1}
	a.SetRepo(a.repos[0].repo)
	if a.demoWs() { // 演示:树上的状态色一开始就齐
		for i, s := range src {
			a.repos[i].changes = demoChanges(s.repo)
			for _, n := range s.nested {
				ne := a.addNested(i, n.Rel, n.Repo, n.Kind)
				ne.checked, ne.changes = true, demoChanges(n.Repo)
			}
		}
	}
	a.syncTreeGit()
	a.openRepoProbes()
	a.discoverNested()
	a.projOpen[w.ID] = true
	a.ide.open[a.repos[0].name] = true
	if len(a.repos) > 1 {
		a.ide.open[a.repos[1].name] = true
	}
	a.restoreProjectSession()
	a.syncWindowTitle()
	return true
}

func demoChanges(r vcs.Repo) []vcs.Change {
	if r == nil {
		return nil
	}
	cs, _ := r.Status()
	return cs
}

// openRepoProbes 真实模式:后台探测每个文件夹是不是仓库。
func (a *App) openRepoProbes() {
	if a.demoWs() {
		return
	}
	ws := a.ws
	for i, e := range a.repos {
		i, e := i, e
		a.bg("probe-repo", func() func() {
			cli, err := vcs.Open(e.dir)
			return func() {
				if a.ws != ws || i >= len(a.repos) || a.repos[i] != e {
					return
				}
				e.checked = true
				if err != nil {
					return
				}
				e.repo = cli
				e.branch = cli.Current()
				if i == a.repoAct {
					a.SetRepo(cli)
					a.sc = scmState{gen: a.sc.gen + 1, msg: a.sc.msg}
				}
			}
		})
	}
}

// leaveWorkspace 退出工作区,还原进入前的单项目现场。
func (a *App) leaveWorkspace() {
	if a.ws == nil {
		return
	}
	a.rememberLeavingProject()
	log.Info("退出工作区", "id", a.ws.ID)
	a.ws, a.repos, a.repoAct = nil, nil, 0
	s := a.solo
	a.solo = nil
	a.proj = ""
	defer a.syncWindowTitle()
	if s != nil && s.proj != "" {
		a.useProject(s.proj)
		return
	}
	if s == nil {
		a.switchProjectFS(a.wrapIDE(workspace.NewMem("", nil)), nil, nil)
		a.SetRepo(nil)
		a.sc = scmState{gen: a.sc.gen + 1}
	} else {
		a.switchProjectFS(s.fs, s.git, s.head)
		a.SetRepo(s.repo)
		s.sc.gen = a.sc.gen + 1
		a.sc = s.sc
		if a.runDemo {
			a.ide.open["src"], a.ide.open["tests"] = true, true
		}
	}
	a.restoreProjectSession()
}

// ───────── 活动仓库 ─────────

// setActiveRepo 切换源代码管理操作的仓库。
func (a *App) setActiveRepo(i int) {
	if !a.multiRoot() || i < 0 || i >= len(a.repos) || i == a.repoAct {
		return
	}
	cur := a.repos[a.repoAct]
	cur.msg = a.sc.msg
	if a.sc.loaded { // 没读完的状态不覆盖旧快照
		cur.changes, cur.ahead, cur.behind, cur.branch, cur.loaded = a.sc.changes, a.sc.ahead, a.sc.behind, a.branch, true
	}
	a.repoAct = i
	e := a.repos[i]
	log.Info("切换活动仓库", "repo", e.name)
	a.sc = scmState{gen: a.sc.gen + 1, msg: e.msg}
	a.SetRepo(e.repo)
	a.syncTreeGit()
}

// activeRepo 活动仓库项(单项目时 nil)。
func (a *App) activeRepo() *repoEntry {
	if !a.multiRoot() || a.repoAct >= len(a.repos) {
		return nil
	}
	return a.repos[a.repoAct]
}

// repoSummary 总览行用:分支、领先 / 落后、改动数(活动仓库取实时状态)。
func (a *App) repoSummary(i int) (branch string, ahead, behind, n int) {
	e := a.repos[i]
	cs, ah, bh, br := e.changes, e.ahead, e.behind, e.branch
	if i == a.repoAct && a.sc.loaded { // 活动仓库读完后取实时状态,之前用激活时的快照
		cs, ah, bh, br = a.sc.changes, a.sc.ahead, a.sc.behind, a.branch
	} else if i == a.repoAct {
		br = a.branch
	}
	seen := map[string]bool{}
	for _, c := range cs {
		seen[c.Path] = true
	}
	return br, ah, bh, len(seen)
}

// treePath 活动仓库内的相对路径 → 文件树路径(多根时加文件夹名前缀)。
func (a *App) treePath(rel string) string {
	if e := a.activeRepo(); e != nil {
		return e.pre() + "/" + rel
	}
	return rel
}

// repoAt 文件树路径 → 它所在的仓库与仓库内相对路径(单项目时就是 a.repo)。
func (a *App) repoAt(p string) (vcs.Repo, string) {
	if workspace.IsExternalPath(p) {
		return nil, ""
	}
	if a.multiRoot() {
		if i, rest, ok := a.repoIndexOf(p); ok {
			return a.repos[i].repo, rest
		}
		return nil, p
	}
	return a.repo, p
}

// reposTick 每帧调用(多根时):隔一段时间在后台轻量刷新非活动仓库的状态。
func (a *App) reposTick() {
	if !a.multiRoot() {
		return
	}
	for i, e := range a.repos {
		if i == a.repoAct || e.repo == nil || e.loading || time.Since(e.last) < 8*time.Second {
			continue
		}
		a.loadRepoEntryAsync(i, e)
	}
}

// loadRepoEntryAsync 在后台读一个仓库条目的状态 / 领先落后 / 分支,算完回主线程写进缓存。
// 界面构建里需要子仓库状态时只读缓存并调它,不能在界面线程同步起 git。
func (a *App) loadRepoEntryAsync(i int, e *repoEntry) {
	if e == nil || e.repo == nil || e.loading {
		return
	}
	ws := a.ws
	e.loading, e.last = true, time.Now()
	a.bg("repo-light", func() func() {
		cs, _ := e.repo.Status()
		ah, bh := e.repo.AheadBehind()
		br := e.repo.Current()
		return func() {
			e.loading = false
			if a.ws != ws || i >= len(a.repos) || a.repos[i] != e {
				return
			}
			e.changes, e.ahead, e.behind, e.branch, e.loaded = cs, ah, bh, br, true
			a.syncTreeGit()
		}
	})
}

// initRepo 给非仓库文件夹 `git init`(演示:换成内存空仓库)。
func (a *App) initRepo(i int) {
	if !a.multiRoot() || i >= len(a.repos) {
		return
	}
	e := a.repos[i]
	if a.demoWs() {
		m := vcs.NewMem()
		m.SetBranch("main", 0)
		e.repo, e.branch = m, "main"
	} else {
		dir := e.dir
		a.bg("git-init", func() func() {
			cli, err := vcs.Init(dir)
			return func() {
				if err != nil {
					a.toast = "初始化失败:" + err.Error()
					return
				}
				e.repo, e.branch = cli, cli.Current()
				a.outAppend(outGit, "git init "+e.name+" 完成")
				a.toast = "已在 " + e.name + " 初始化 Git 仓库"
				if i == a.repoAct {
					a.SetRepo(cli)
					a.sc = scmState{gen: a.sc.gen + 1, msg: a.sc.msg}
				}
			}
		})
		return
	}
	if i == a.repoAct {
		a.SetRepo(e.repo)
		a.sc = scmState{gen: a.sc.gen + 1, msg: a.sc.msg}
	}
	a.outAppend(outGit, "git init "+e.name+" 完成(演示)")
	a.toast = "已在 " + e.name + " 初始化 Git 仓库"
}

// wsRelMulti 工具调用里的绝对路径 → 文件树路径(多根):找到包含它的文件夹。
func (a *App) wsRelMulti(p string) (string, bool) {
	target := p
	if a.demoWs() && strings.HasPrefix(filepath.ToSlash(p), "/demo/") {
		target = projects.Clean(p)
	}
	for _, e := range a.repos {
		if e.kind != "" { // 嵌套仓库的目录在父文件夹里,由父文件夹那一项换算
			continue
		}
		if rel, ok := relUnder(e.dir, target); ok {
			if rel == "" {
				return e.name, true
			}
			return e.name + "/" + rel, true
		}
	}
	return p, false
}

// focusRepoOf 返回文件树路径在其仓库里的相对路径;多根且这个文件不属于活动仓库时先切过去,
// 这样随后的 scmAct(作用在活动仓库上)落在正确的仓库。
func (a *App) focusRepoOf(p string) string {
	if !a.multiRoot() {
		return p
	}
	i, rest, ok := a.repoIndexOf(p)
	if !ok {
		return p
	}
	a.setActiveRepo(i)
	return rest
}

// dirHasGit 文件夹里有没有 .git(目录或 worktree 的文件都算)。
func dirHasGit(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// OpenProjDialog 直接打开某个对话框(截图 / 调试用):add / ws / wsedit / confirm。
func (a *App) OpenProjDialog(kind string) {
	switch kind {
	case "add":
		a.openAddProject()
	case "ws":
		a.openWsDialog("", "")
	case "wsedit":
		a.openWsDialog("ws-fullstack", "")
	case "confirm":
		a.confirmDlg("移除工作区「全栈工作区」?", "只从列表中移除此工作区，不会删除磁盘上的文件夹。", "移除", true, nil)
	}
}

// SetAddProjectPath 截图用:给添加项目对话框预填路径并提交(演示校验错误)。
func (a *App) SetAddProjectPath(p string) {
	a.pd.path = p
	a.submitAddProject()
}

// SetActiveRepoIndex 截图 / 调试用:切换活动仓库。
func (a *App) SetActiveRepoIndex(i int) { a.setActiveRepo(i) }

// rootBadges 多根文件树里顶层文件夹行右侧的徽标:该仓库的改动数、非仓库(文件夹平级,没有「主」)。
func (a *App) rootBadges(c *ui.Context, name string) {
	t := a.tk
	for i, e := range a.repos {
		if e.name != name {
			continue
		}
		if e.repo == nil && e.checked {
			nonRepoMark(c, t)
			return
		}
		if _, _, _, n := a.repoSummary(i); n > 0 {
			ui.Text(c, itoa(n)).FontSize(theme.FsMicro).FontWeight(600).TextColor(t.Warn).FontFeatures("tnum").Shrink(0)
		}
		return
	}
}

// repoBranchLabel 状态栏的分支文字:多仓库时带上仓库名("web-dashboard · feat/charts"),让人知道切的是哪个。
func (a *App) repoBranchLabel() string {
	if e := a.activeRepo(); e != nil {
		return e.name + " · " + a.branch
	}
	return a.branch
}

// isTempProjectPath 判断目录是不是系统临时目录里的(/var/folders/…、/private/tmp、/tmp 与 os.TempDir)。
func isTempProjectPath(p string) bool {
	p = projects.Clean(p)
	if p == "" {
		return false
	}
	roots := []string{"/var/folders/", "/private/var/folders/", "/tmp/", "/private/tmp/"}
	if t := projects.Clean(os.TempDir()); t != "" && t != "/" {
		roots = append(roots, t+"/")
	}
	for _, r := range roots {
		if strings.HasPrefix(p+"/", r) {
			return true
		}
	}
	return false
}

// projParentHint 同名项目(如多个「001」)之间的区分:返回上一级目录名,不同名时返回空。
func (a *App) projParentHint(p projects.ProjectInfo) string {
	n := 0
	for _, o := range a.sideProjects() {
		if o.Name == p.Name {
			n++
		}
	}
	if n < 2 {
		return ""
	}
	return filepath.Base(filepath.Dir(p.Path))
}

// nonRepoMark 是「非仓库」的轻量标记:一行微型灰字(不用实心胶囊,整排文件夹里不抢眼),悬停说明含义。
func nonRepoMark(c *ui.Context, t *theme.Tokens) {
	ui.Text(c, "非仓库").FontSize(theme.FsMicro).FontWeight(400).TextColor(t.Tx4).Shrink(0).SingleLine().Tooltip("这个文件夹不是 Git 仓库")
}

// rootFolderColor 多根文件树顶层文件夹图标的颜色:当前活动仓库(源代码管理正在操作的那个)用强调色,
// 非仓库文件夹最淡,其余仓库用次级色。
func (a *App) rootFolderColor(name string) ui.Color {
	t := a.tk
	for i, e := range a.repos {
		if e.name != name {
			continue
		}
		switch {
		case e.repo == nil && e.checked:
			return t.Tx4
		case i == a.repoAct:
			return t.Ac
		}
		return t.Tx2
	}
	return t.Tx3
}
