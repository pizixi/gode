package app

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"gode/internal/workspace"
)

type countedTextFS struct {
	*workspace.Mem
	reads int
}

func (fs *countedTextFS) Read(filename string) (string, error) {
	fs.reads++
	return fs.Mem.Read(filename)
}

func TestTextOpenDefersReadAndSharesAcrossPanes(test *testing.T) {
	app := New(Options{Demo: true})
	const filename = "sample.go"
	fs := &countedTextFS{Mem: workspace.NewMem("项目", map[string]string{filename: utf8Mark + "package sample\r\nvar result = 1\r\n"})}
	model := app.ide
	model.useFS(fs, nil, nil)
	first := &ideTab{id: filename, path: filename, preview: true}
	model.addTab(first)
	work := app.prepareTextOpen(first)
	app.paletteOpenFile(filename, "sample:2:3")
	if _, ok := model.fileText(filename); ok || len(model.fileSyms(filename)) != 0 || fs.reads != 0 || first.preview {
		test.Fatal("排队时不能在界面线程补读或构建符号，重复选择应复用标签")
	}
	app.splitEditor(1)
	second := model.cur()
	if second == first || second.textLoad == nil || second.textLoad != first.textLoad {
		test.Fatal("待打开文件在两个分栏应共用一次读取")
	}
	app.paletteOpenFile(filename, "sample:2:5")
	apply := work()
	if first.buf != nil || second.buf != nil || fs.reads != 1 || apply == nil {
		test.Fatal("后台读取只生成结果，尚不能更改界面")
	}
	apply()
	if first.buf == nil || first.buf != second.buf || first.st == second.st || first.encoding.bom != utf8Mark || first.eol != eolCRLF || first.saved != "package sample\nvar result = 1\n" || first.dirty() {
		test.Fatal("后台打开后应共享未修改的缓冲区，保留原编码、行尾和独立光标")
	}
	if first.reveal == nil || *first.reveal != [3]int{1, 2, 2} || second.reveal == nil || *second.reveal != [3]int{1, 4, 4} {
		test.Fatal("各分栏应保留各自的待定位行列")
	}
}

func TestTextOpenDropsStaleResults(test *testing.T) {
	for _, action := range []string{"关闭", "替换预览", "切换项目", "改名"} {
		test.Run(action, func(test *testing.T) {
			app := New(Options{Demo: true})
			fs := workspace.NewMem("项目", map[string]string{"old.txt": "旧内容", "new.txt": "新内容"})
			model := app.ide
			model.useFS(fs, nil, nil)
			tab := &ideTab{id: "old.txt", path: "old.txt", preview: true}
			model.addTab(tab)
			work := app.prepareTextOpen(tab)
			apply := work()
			switch action {
			case "关闭":
				model.closeTab(tab.id)
			case "替换预览":
				model.openFile("new.txt", false)
			case "切换项目":
				model.useFS(workspace.NewMem("新项目", nil), nil, nil)
			case "改名":
				app.renameTabs("old.txt", "new.txt")
			}
			apply()
			if tab.textLoad != nil || tab.buf != nil && tab.saved != "新内容" || model.tab("old.txt") != nil {
				test.Fatal("过期结果不能改写旧标签或盖过新文件")
			}
		})
	}
}

func TestTextOpenDemoRendersLoadingAndError(test *testing.T) {
	for _, mode := range []string{"loading", "error"} {
		app, tester := newTestApp(test)
		app.EditorDemo("file-open:" + mode)
		tester.Frame()
		label := "重试"
		if mode == "loading" {
			label = "取消打开"
		}
		if err := tester.Click(label); err != nil {
			test.Fatalf("%s 状态不能操作「%s」：%v", mode, label, err)
		}
		tester.Frame()
		tab := app.ide.tab("src/router.rs")
		if mode == "loading" && tab != nil || mode == "error" && (tab == nil || tab.buf == nil) {
			test.Fatalf("%s 状态没有正确退出", mode)
		}
	}
}

func TestTextOpenInvalidEncoding(test *testing.T) {
	app := New(Options{Demo: true})
	fs := workspace.NewOS(test.TempDir())
	app.ide.useFS(fs, nil, nil)
	const filename = "sample.txt"
	if err := os.WriteFile(fs.Abs(filename), []byte{0xff}, 0o600); err != nil {
		test.Fatal(err)
	}
	if tab := app.openPickedFile(filename, true); tab.buf != nil || !tab.encodingIssue {
		test.Fatal("无效编码应保留按编码重新打开的入口")
	}
}

func TestLargeTextOpenEditAndSave(test *testing.T) {
	app := New(Options{})
	fs := workspace.NewWithExternal(workspace.NewOS(test.TempDir()))
	app.ide.useFS(fs, nil, nil)
	const filename = "sample.txt"
	line := strings.Repeat("a", 1023) + "\n"
	text := strings.Repeat(line, (8<<20)/len(line)) + "末行\n"
	if err := fs.Write(filename, text); err != nil {
		test.Fatal(err)
	}
	if got, err := workspace.ReadLimit(fs, filename, 8<<20); !errors.Is(err, workspace.ErrTooLarge) || got != "" {
		test.Fatal("指定读取预算时应拒绝整份超限文件")
	}
	tab := app.openPickedFile(filename, true)
	if tab.buf == nil || tab.st == nil || tab.st.ReadOnly || tab.buf.String() != text || tab.dirty() {
		test.Fatalf("大文本应完整载入可编辑缓冲区，打开错误 %q", tab.err)
	}
	edited := text + "追加内容\n"
	tab.buf.Set(edited)
	app.saveCurrent()
	if got, err := fs.Read(filename); err != nil || got != edited || tab.dirty() {
		test.Fatalf("大文本保存失败，读取错误 %v", err)
	}
	app.ide.closeTab(filename)
	app.OpenExternalFile(fs.Abs(filename))
	if reopened := app.ide.cur(); reopened == nil || reopened.buf == nil || reopened.st == nil || reopened.st.ReadOnly || reopened.buf.String() != edited {
		test.Fatal("直接打开磁盘路径时应能继续编辑完整内容")
	}
}

func TestTextOpenCancelQueuedAndRetry(test *testing.T) {
	app := New(Options{Demo: true})
	model := app.ide
	fs := workspace.NewOS(test.TempDir())
	model.useFS(fs, nil, nil)
	const filename = "sample.txt"
	tab := &ideTab{id: filename, path: filename}
	model.addTab(tab)
	app.textReadSlots = make(chan struct{}, 1)
	app.textReadSlots <- struct{}{}
	work := app.prepareTextOpen(tab)
	tester := ui.NewTester(func(ctx *ui.Context) {
		if current := model.cur(); current != nil {
			if current.textLoad != nil {
				app.codeView(ctx, current)
			} else if current.err != "" {
				app.errView(ctx, current)
			}
		}
	}, 1000, 720)
	tester.Frame()
	if err := tester.Click("取消打开"); err != nil {
		test.Fatal(err)
	}
	if model.tab(filename) != nil {
		test.Fatal("取消后应移除标签")
	}
	if result := work(); result != nil {
		test.Fatal("排队时取消不能再读文件")
	}
	<-app.textReadSlots
	tab = app.openPickedFile(filename, true)
	if tab.err == "" || tab.textLoad != nil {
		test.Fatal("找不到文件应结束加载，显示错误")
	}
	if err := os.WriteFile(fs.Abs(filename), []byte("恢复成功"), 0o600); err != nil {
		test.Fatal(err)
	}
	tester.Frame()
	if err := tester.Click("重试"); err != nil {
		test.Fatal(err)
	}
	if tab.err != "" || tab.buf == nil || tab.saved != "恢复成功" {
		test.Fatal("重试应就地显示恢复后的内容")
	}
}
