package app

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"gode/internal/lsp"
	"gode/internal/workspace"
)

var extOpenLog = diag.L("ide.extopen")

const externalOpenWarn = 2 << 20

type fileJump struct {
	line, start, end int
	utf16, history   bool
}

func (a *App) jumpToLSP(filename string, span lsp.Range) {
	end := span.Start.Character
	if span.End.Line == span.Start.Line && span.End.Character > end {
		end = span.End.Character
	}
	a.jumpFile(filename, fileJump{line: span.Start.Line, start: span.Start.Character, end: end, utf16: true})
}

func (jump fileJump) selection(buffer *editor.Buffer) *[3]int {
	if jump.utf16 {
		text := ""
		if jump.line >= 0 && jump.line < buffer.LineCount() {
			text = buffer.Line(jump.line)
		}
		jump.start = lsp.ColFromUTF16(text, jump.start)
		jump.end = lsp.ColFromUTF16(text, jump.end)
	}
	return &[3]int{jump.line, jump.start, jump.end}
}

func (tab *ideTab) resolvePendingJump() {
	if tab.pendingJump != nil && tab.reveal == nil && tab.buf != nil {
		tab.reveal = tab.pendingJump.selection(tab.buf)
	}
	tab.pendingJump = nil
}

func (a *App) jumpFile(filename string, jump fileJump) {
	model := a.ide
	if model == nil {
		return
	}
	if workspace.IsExternalPath(filename) {
		filename, _ = a.lspPaths().resolve(filename)
	}
	if filename == "" || jump.line < 0 {
		a.toast = "无法定位到目标文件"
		return
	}
	filename = model.filePath(filename)
	if workspace.IsExternalPath(filename) && model.tab(filename) == nil {
		a.openExternalJump(filename, jump, false)
		return
	}
	if !jump.history {
		model.navMark()
	}
	tab := model.cur()
	if tab == nil || tab.id != filename {
		tab = a.openPickedFile(filename, true)
	}
	a.positionJump(tab, jump)
}

func (a *App) positionJump(tab *ideTab, jump fileJump) {
	if tab == nil || tab.buf == nil && tab.textLoad == nil && !tab.restoring {
		return
	}
	position := navPos{id: tab.id, line: jump.line, col: jump.start, utf16: jump.utf16}
	if tab.buf != nil {
		tab.reveal, tab.pendingJump = jump.selection(tab.buf), nil
		position.col, position.utf16 = tab.reveal[1], false
		a.focusEditor = tab
	} else {
		tab.reveal, tab.pendingJump = nil, &jump
	}
	a.ide.sel = tab.path
	if !jump.history {
		a.ide.navPush(position)
	}
}

func (a *App) openExternalJump(filename string, jump fileJump, confirmed bool) {
	model, fs, origin := a.ide, a.ide.fs, a.ide.cur()
	current := func() bool { return a.ide == model && model.fs == fs && model.cur() == origin }
	a.bg("打开工作区外的跳转目标", func() func() {
		defer diag.SpanSlow("ide", "读取工作区外文件", 100*time.Millisecond, "path", filename)()
		info, err := os.Stat(filename)
		var loaded *ideTab
		var binary bool
		if err == nil && !info.IsDir() && info.Size() <= workspace.MaxRead && (confirmed || info.Size() <= externalOpenWarn) {
			var source string
			source, err = workspace.ReadLimit(workspace.NewWithExternal(fs), filename, workspace.MaxRead)
			binary = strings.IndexByte(source, 0) >= 0
			if err == nil && !binary {
				loaded = &ideTab{id: filename, path: filename, diskRO: true, buf: editor.NewBuffer(source)}
				loaded.buf.SetLanguage(editor.LanguageFor(filepath.Base(filename)))
				loaded.saved = loaded.buf.String()
				loaded.st = &editor.State{Buffer: loaded.buf, ReadOnly: true}
			}
		}
		return func() {
			if !current() {
				return
			}
			switch {
			case err != nil:
				extOpenLog.Warn("无法打开跳转目标", "path", filename, "原因", err)
				a.toastOpenReadErr(filename, err)
			case info.IsDir():
				a.toast = "这是文件夹，不能用编辑器打开"
			case info.Size() > workspace.MaxRead:
				a.toast = "文件过大，不能用编辑器打开"
			case !confirmed && info.Size() > externalOpenWarn:
				a.confirmDlg("文件较大，仍要打开？", filepath.Base(filename)+" · "+humanBytes(info.Size())+"\n只读打开，不会写入磁盘。", "仍然打开", false, func() {
					if current() {
						a.openExternalJump(filename, jump, true)
					}
				})
			case binary:
				a.toast = "这是二进制文件，不能用编辑器打开"
			default:
				if !jump.history {
					model.navMark()
				}
				tab := model.focusFile(model.filePath(filename), true)
				if tab == nil {
					tab = loaded
					model.addTab(tab)
				}
				a.positionJump(tab, jump)
				a.revealWorkspace()
				extOpenLog.Info("只读打开工作区外文件", "path", filename, "行", jump.line+1)
			}
		}
	})
}
