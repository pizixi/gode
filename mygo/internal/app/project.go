package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"gode/internal/projects"
	"gode/internal/vcs"
	"gode/internal/workspace"
)

// demoProject 是演示模式下沙盒项目的名字(设计稿里的 router-demo)。
const demoProject = "router-demo"

// projLabel 是标题栏、侧栏等处显示的当前项目名:真实模式取目录名,演示模式是沙盒名。
func (a *App) projLabel() string {
	if a.ws != nil {
		return a.ws.Name
	}
	if a.proj != "" {
		if name := a.registry().ProjectName(a.proj); name != "" {
			return name
		}
		return filepath.Base(a.proj)
	}
	if a.runDemo {
		return demoProject
	}
	return "未打开文件夹"
}

// SetProject 切到真实项目目录:IDE 文件树 / 编辑器改读磁盘,仓库(分支、改动、图谱)改读该目录的
// Git;不是 Git 仓库时分支为空、源代码管理显示「还不是 Git 仓库」。目录没变时什么都不做。
// 打开仓库要跑 git,放后台;窗口还没建好(启动阶段、测试)时同步执行。
func (a *App) SetProject(dir string) {
	a.selectProject(dir, nil)
}

func (a *App) selectProject(dir string, onOpen func()) {
	dir = projects.Clean(dir)
	if dir == "" {
		return
	}
	if a.ws == nil && a.runtimeKey() == runtimeKey(dir, "") {
		if onOpen != nil {
			onOpen()
		}
		return
	}
	a.confirmProjectSwitch(func() {
		a.rememberLeavingProject()
		a.ws, a.repos, a.repoAct, a.solo = nil, nil, 0, nil
		if onOpen != nil {
			onOpen()
		}
		a.useProject(dir)
	})
}

func (a *App) useProject(dir string) {
	a.proj = dir
	a.syncWindowTitle()
	a.noteRecentProject(dir)
	log.Info("切换项目", "dir", dir)
	a.SetRepo(nil)
	a.sc = scmState{gen: a.sc.gen + 1}
	fs := a.wrapIDE(workspace.NewOS(dir))
	a.switchProjectFS(fs, nil, a.headOfRepo)
	a.restoreProjectSession()
	a.bg("open-repo", func() func() {
		cli, err := vcs.Open(dir)
		return func() {
			if a.ide.fs != fs {
				return // 期间又切走了
			}
			if err != nil {
				log.Info("项目不是 Git 仓库", "dir", dir)
				return
			}
			a.SetRepo(cli)
		}
	})
}

func (a *App) projectHasEdits() bool {
	if a.runDemo && a.proj == "" {
		return false
	}
	for _, tab := range a.allFileTabs() {
		if tab != nil && tab.hasEdits() {
			return true
		}
	}
	return false
}

func (a *App) confirmProjectSwitch(run func()) {
	if a.projectHasEdits() {
		a.askProjectSwitch(run)
		return
	}
	run()
}

func (a *App) askProjectSwitch(run func()) {
	a.confirmLeaving("切换项目", "切换", a.allFileTabs(), run)
}

func (a *App) showProjectWorkbench() { a.screen = ScreenWork }

func (a *App) switchProjectFS(fs workspace.FS, git map[string]string, head func(string) (string, bool)) {
	a.zenLayout = nil
	a.stopGoTask()
	a.goTask = nil
	a.breakpoints = nil
	delete(a.out.lines, outGo)
	if task := a.sr.replaceTask; task != nil {
		task.cancel()
	}
	if a.sr.cancel != nil {
		a.sr.cancel()
	}
	search := &a.sr
	*search = searchState{
		gen: search.gen + 1, query: search.query, repl: search.repl, inc: search.inc, exc: search.exc,
		showRepl: search.showRepl, showGlobs: search.showGlobs, cs: search.cs, word: search.word, re: search.re, pc: search.pc,
	}
	a.filesFocus, a.treeClip, a.fo = false, fileTreeClip{}, fileOp{}
	a.headC.reset()
	a.gi = nil
	a.closeTerm()
	a.termRen = termRen{}
	a.ide.termTabSt, a.ide.termTabIx, a.ide.termTabW = ui.ScrollState{}, -1, nil
	a.ide.useFS(fs, git, head)
	a.bindProjectOptions()
	a.ide.termLines = nil
	a.lspReset()
}

// headOfRepo 取 HEAD 里某文件的内容(没有仓库或文件不在 HEAD 里时 ok=false)。
func (a *App) headOfRepo(p string) (string, bool) {
	if workspace.IsExternalPath(p) {
		return "", false
	}
	r, rel := a.repoAt(p)
	if r == nil {
		return "", false
	}
	return a.headShow(p, func() (string, bool) {
		if cli, ok := r.(*vcs.CLI); ok {
			return cli.HeadText(rel, workspace.MaxRead)
		}
		return r.Show("HEAD", rel)
	})
}

// isCurProject 侧栏的某个项目是不是当前项目(演示按沙盒名,真实按目录)。
func (a *App) isCurProject(p projects.ProjectInfo) bool {
	if a.proj != "" {
		return p.Path == a.proj
	}
	return p.ID == demoProject
}

// tildePath 把家目录前缀缩写成 ~(设置页里显示项目路径用)。
func tildePath(p string) string {
	if h, err := os.UserHomeDir(); err == nil && h != "" && strings.HasPrefix(p, h) {
		return "~" + strings.TrimPrefix(p, h)
	}
	return p
}
