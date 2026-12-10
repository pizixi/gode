package app

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"gode/internal/prefs"
	"gode/internal/workspace"
)

func TestFormatOnSaveUsesFileTypeOnlyForAutomaticFormatting(test *testing.T) {
	app := New(Options{Demo: true})
	const plain = "有效文本  \n\n"
	const rawJSON = `{"字":1}`
	files := map[string]string{"配置.JSON": rawJSON, "script.PY": plain, "component.JSX": plain, "component.TSX": plain, "data.xyz": plain, "data.abc": plain}
	app.ide.useFS(workspace.NewMem("项目", files), nil, nil)
	app.prefs.Set(pFmtSave, true)
	for _, filename := range []string{"sample.py", "sample.ts", "other.XYZ", "other.json"} {
		app.setFormatTypeEnabled(formatTypeForFile(filename), false)
	}
	for filename, expected := range map[string]string{
		"配置.JSON": rawJSON, "script.PY": plain, "component.JSX": "有效文本\n",
		"component.TSX": plain, "data.xyz": plain, "data.abc": "有效文本\n",
	} {
		app.ide.openFile(filename, true)
		if err := app.ide.saveTab(app.ide.cur()); err != nil {
			test.Fatal(err)
		}
		if disk, err := app.ide.fs.Read(filename); disk != expected || err != nil {
			test.Errorf("%s 写入 %q，期望 %q，错误 %v", filename, disk, expected, err)
		}
	}
	app.ide.openFile("配置.JSON", true)
	app.formatDoc()
	if !strings.Contains(app.ide.cur().buf.String(), `"字": 1`) {
		test.Fatal("关闭某类型只应跳过保存时格式化，不应阻止手动格式化")
	}
	app.ide.openFile("script.PY", true)
	tab := app.ide.cur()
	app.prefs.Set(pTrimSave, true)
	tab.rules.final = -1
	app.beforeSave(tab)
	if tab.buf.String() != "有效文本" {
		test.Fatal("禁用 Python 格式化不应阻止独立去尾空白及末尾换行规则")
	}
}

func TestFormatOnSaveTypeControlAndPersistence(test *testing.T) {
	filename := filepath.Join(test.TempDir(), "settings.json")
	app := New(Options{Demo: true, Prefs: prefs.Open(filename)})
	python := formatTypeForFile("example.pyi")
	if app.prefs.Bool(pFmtSave, false) || !app.prefs.Bool(python.prefKey(), true) {
		test.Fatal("总开关默认关闭，各文件类型默认开启")
	}
	app.prefs.Set(pFmtSave, true)
	tester := ui.NewTester(func(ctx *ui.Context) {
		ui.Column(ctx).Children(func() {
			app.formatBatchControls(ctx)
			app.formatTypeControl(ctx)
		})
	}, 480, 380)
	tester.Frame()
	if err := tester.Click("Python 保存时格式化"); err != nil {
		test.Fatal(err)
	}
	app.prefs.Reset(pFmtSave)
	app.setFormatTypeEnabled(python, true)
	if prefs.Open(filename).Bool(python.prefKey(), true) {
		test.Fatal("关闭总开关不能清除或更改已禁用的类型，重新载入仍应保留")
	}
	app.prefs.Set(pFmtSave, true)
	app.setFormatTypeEnabled(python, true)
	if app.prefs.Has(python.prefKey()) {
		test.Fatal("恢复类型默认值应清除该覆盖项")
	}
	custom := formatTypeForFile("data.xyz")
	app.setFormatTypeEnabled(custom, false)
	app.ide.tabs2 = []*ideTab{{path: "sample.XYZ"}, {path: "schema.other"}, {path: "other.ts"}}
	if got := app.extraFormatTypes(); !slices.Equal(got, []string{".other", ".xyz"}) {
		test.Fatalf("应合并已保存与两组打开的自定义扩展名，并过滤预设、去重：%v", got)
	}
	for _, label := range []string{"全不选", "Go 保存时格式化", "TypeScript 保存时格式化"} {
		if err := tester.Click(label); err != nil {
			test.Fatal(err)
		}
	}
	reopened := New(Options{Demo: true, Prefs: prefs.Open(filename)})
	for name, want := range map[string]bool{"a.GO": true, "a.tsx": true, "a.json": false, "a.new": false, "LICENSE": false} {
		if got := reopened.rulesForSave(&ideTab{}, name).format; got != want {
			test.Errorf("重新载入后，%s 的保存时格式化为 %t，期望 %t", name, got, want)
		}
	}
	if err := tester.Click("全选"); err != nil {
		test.Fatal(err)
	}
	if !app.formatTypeEnabled(formatTypeForFile("a.new")) || app.prefs.Has(custom.prefKey()) || app.prefs.Has(formatDefaultKey) {
		test.Fatal("全选应清除覆盖并包含以后的文件类型")
	}
}

type untitledFormatFS struct {
	*workspace.Mem
	write func() error
}

func (fs *untitledFormatFS) Write(filename, text string) error {
	if err := fs.write(); err != nil {
		return err
	}
	return fs.Mem.Write(filename, text)
}

func TestUntitledFormatOnSaveUsesDestinationAndPreservesDraft(test *testing.T) {
	const original = `{"name":"gode"}`
	const formatted = "{\n    \"name\": \"gode\"\n}\n"
	for _, sample := range []struct {
		name                    string
		disabled, changed, fail bool
	}{
		{name: "按选择的 JSON 路径格式化"}, {name: "禁用 JSON", disabled: true},
		{name: "保存期间继续编辑", changed: true}, {name: "写入失败保留未命名草稿", fail: true},
	} {
		test.Run(sample.name, func(test *testing.T) {
			app := New(Options{Demo: true})
			fs := &untitledFormatFS{Mem: workspace.NewMem("项目", nil)}
			app.ide.useFS(fs, nil, nil)
			app.prefs.Set(pFmtSave, true)
			const dest = "config.JSON"
			if sample.disabled {
				app.setFormatTypeEnabled(formatTypeForFile(dest), false)
			}
			tab := app.newUntitled(0)
			tab.buf.Set(original)
			fs.write = func() error {
				if sample.changed {
					tab.buf.Set("写入期间的新编辑")
				}
				if sample.fail {
					return errors.New("模拟写入失败")
				}
				return nil
			}
			app.writeUntitled(tab, fs, dest, func() bool { return true }, func(saved bool, err error) {
				if saved == sample.fail || (err != nil) != sample.fail {
					test.Fatalf("保存结果与输入情形不符：%t，%v", saved, err)
				}
			})
			if sample.fail {
				if !tab.isUntitled() || tab.buf.String() != original {
					test.Fatal("失败时不得应用格式化或替换未命名标签")
				}
				return
			}
			want := formatted
			if sample.disabled {
				want = original
			}
			if disk, err := fs.Read(dest); disk != want || err != nil || tab.saved != want {
				test.Fatalf("应以目标类型落盘并标记实际写入版本：%q，%v", disk, err)
			}
			if sample.changed {
				if !tab.dirty() || tab.buf.String() != "写入期间的新编辑" {
					test.Fatal("成功回调不应覆盖写入期间的新编辑")
				}
			} else if tab.dirty() || tab.buf.String() != want {
				test.Fatal("成功后未继续编辑的缓冲区应与磁盘一致")
			}
		})
	}
}
