package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/workspace"
)

func BenchmarkEditorWordHighlights(bench *testing.B) {
	block := "alpha beta\n" + strings.Repeat("value = item.amount\n", 99)
	source := strings.TrimSuffix(strings.Repeat(block, 100), "\n")
	for _, mode := range []string{"光标不动", "交替换词"} {
		bench.Run(mode, func(bench *testing.B) {
			app := New(Options{})
			buffer := editor.NewBuffer(source)
			tab := &ideTab{buf: buffer, st: &editor.State{Buffer: buffer}}
			app.decorate(tab)
			cursor := 0
			bench.ReportAllocs()
			for bench.Loop() {
				if mode == "交替换词" {
					cursor = len("alpha ") - cursor
					tab.st.Select(cursor, cursor)
				}
				app.decorate(tab)
			}
			if marks := tab.st.TextBackgrounds; len(marks) != 100 || marks[0].Start != cursor {
				bench.Fatal("应高亮当前光标词的全部 100 处匹配")
			}
		})
	}
}

func BenchmarkMinimapLongLine(bench *testing.B) {
	app := New(Options{})
	app.prefs.Set(pEdScope, false)
	buffer := editor.NewBuffer(strings.Repeat(`f("sample",123);`, 1<<14))
	tab := &ideTab{buf: buffer, st: &editor.State{Buffer: buffer}}
	tab.st.Select(0, 1)
	tester := ui.NewTester(func(ctx *ui.Context) { app.minimap(ctx, tab) }, 80, 360)
	tester.Frame()
	bench.ReportAllocs()
	for bench.Loop() {
		tester.Frame()
	}
}

func BenchmarkTreeFilter(bench *testing.B) {
	files := make(map[string]string, 5000)
	for index := range 5000 {
		suffix := ".go"
		if index%2 != 0 {
			suffix = ".rs"
		}
		files["src/pkg"+itoa(index/500)+"/file"+itoa(index)+suffix] = ""
	}
	app := New(Options{})
	desk := app.ide
	desk.useFS(workspace.NewMem("过滤基准", files), nil, nil)
	desk.fltOpen = true
	paths := desk.allFiles()
	if len(paths) != len(files) {
		bench.Fatal("过滤文件清单不完整")
	}
	bench.Run("交替过滤5000个文件", func(bench *testing.B) {
		bench.ReportAllocs()
		for bench.Loop() {
			if desk.flt == ".go" {
				desk.flt = ".rs"
			} else {
				desk.flt = ".go"
			}
			desk.fltCompute(paths)
		}
	})
	bench.Run("重绘500个命中项", func(bench *testing.B) {
		desk.flt = "src/pkg0/"
		tester := ui.NewTester(app.projectTree, 320, 360)
		tester.Frame()
		tester.Frame()
		if !tester.HasText("file0.go") {
			bench.Fatal("应显示首个过滤结果")
		}
		bench.ReportAllocs()
		for bench.Loop() {
			tester.Frame()
		}
	})
}
