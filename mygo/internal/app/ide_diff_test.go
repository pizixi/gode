package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/prefs"
	"gode/internal/workspace"
)

func TestHunkStageAndRevert(t *testing.T) {
	a, tt := demoIDE(t)
	tt.Frame()
	if a.repo == nil {
		t.Fatal("演示应有仓库")
	}
	a.openDiffKind(dkWork, "src/router.rs", true)
	tb := a.ide.tab(diffID(dkWork, "src/router.rs"))
	if tb == nil || tb.dv == nil || !tb.dv.Editable || tb.dk != dkWork {
		t.Fatalf("差异标签没打开 / 应可编辑:%+v", tb)
	}
	hunks := tb.dv.Hunks()
	if len(hunks) == 0 {
		t.Fatal("router.rs 相对暂存区应有改动块")
	}
	work := tb.dv.New.String()
	// 暂存第一块:暂存区的版本 = 旧文本 + 这一块
	a.stageHunk(tb, 0)
	idx, _ := a.repo.Index("src/router.rs")
	if idx != tb.dv.Old.String() || idx == "" || idx == work && len(hunks) > 1 {
		t.Fatalf("暂存这一块后,暂存区应是旧文本 + 该块;得到 %d 字节(工作区 %d)", len(idx), len(work))
	}
	if left := len(tb.dv.Hunks()); left != len(hunks)-1 {
		t.Fatalf("暂存一块后应少一块:%d → %d", len(hunks), left)
	}
	// 还原一块:工作区文件被改回去
	if left := tb.dv.Hunks(); len(left) > 0 {
		before, _ := a.ide.fs.Read("src/router.rs")
		a.revertDiffHunk(tb, 0)
		after, _ := a.ide.fs.Read("src/router.rs")
		if before == after {
			t.Fatal("还原一块后文件内容应变化")
		}
	}
	// 补丁文本
	if hs := tb.dv.Hunks(); len(hs) > 0 {
		if p := a.hunkPatch(tb, hs[0]); !strings.HasPrefix(p, "--- a/src/router.rs") || !strings.Contains(p, "@@") {
			t.Fatalf("补丁格式不对:%q", p)
		}
	}
}

func TestDiffFollowsEditorFont(t *testing.T) {
	a, tt := demoIDE(t)
	source := a.ide.cur()
	a.setEditorFont(18)
	t.Cleanup(a.resetEditorFont)
	a.openInlineDiff(source, 17)
	tt.Frame()
	if source.inline == nil || source.inline.change == nil {
		t.Fatal("未打开行内差异")
	}
	inline := source.inline.change.dv
	if source.st.Font.Size != 18 || inline.Font != source.st.Font || inline.LineHeight != source.st.LineHeight {
		t.Fatal("行内差异应沿用当前编辑器的字体与行高")
	}
	source.closeInline()
	a.openDiffKind(dkWork, source.path, true)
	tab := a.ide.cur()
	a.focusEditor = tab
	tt.Frame()
	if tab.dv == nil || tab.dv.Font != source.st.Font || tab.dv.LineHeight != source.st.LineHeight {
		t.Fatal("打开工作区差异时应使用编辑器的字体与行高")
	}
	tab.lay = 2
	a.setEditorFont(21)
	tt.Frame()
	if tab.dv.Layout != editor.DiffUnified || tab.dv.Font.Size != 21 {
		t.Fatal("已打开的统一差异应跟随字号修改")
	}
	tt.Key(ui.Cmd, ui.Key0)
	tt.Frame()
	if tab.dv.Font.Size != edFontDefault || a.prefs.Has(pEdFont) {
		t.Fatal("在差异视图重置字号应同步恢复编辑器默认值")
	}
}

func TestInlineDiffRestore(t *testing.T) {
	a, tt := demoIDE(t)
	tab := a.ide.cur()
	before := tab.buf.String()
	a.openInlineDiff(tab, 17)
	if tab.inline == nil || tab.inline.change == nil {
		t.Fatal("未找到路由改动块", tab.inline)
	}
	tt.Frame()
	if !tt.HasText("还原此块") {
		t.Fatal("缺少还原操作")
	}
	a.restoreInline(tab, tab.inline)
	if tab.buf.String() == before || !tab.buf.Undo() || tab.buf.String() != before {
		t.Fatal("应能一次撤销还原")
	}
	a.openInlineDiff(tab, 17)
	tab.buf.Set(before + "// 草稿")
	a.restoreInline(tab, tab.inline)
	if tab.buf.String() != before+"// 草稿" {
		t.Fatal("迟到的还原不能覆盖新编辑")
	}
}

func TestStagedDiffUnstageHunk(t *testing.T) {
	a, tt := demoIDE(t)
	tt.Frame()
	_ = a.repo.StageContent("src/router.rs", "pub struct Router;\n")
	a.openDiffKind(dkStaged, "src/router.rs", true)
	tb := a.ide.tab(diffID(dkStaged, "src/router.rs"))
	if tb == nil || tb.dv.Editable {
		t.Fatal("暂存区视图应只读")
	}
	if len(tb.dv.Hunks()) == 0 {
		t.Fatal("HEAD ↔ 暂存区应有改动块")
	}
	a.unstageHunk(tb, 0)
	if idx, _ := a.repo.Index("src/router.rs"); idx != tb.dv.New.String() {
		t.Fatal("取消暂存后暂存区应等于还原后的暂存区一侧")
	}
}

func TestEditableDiffPreservesWhitespaceAndLineEndings(t *testing.T) {
	const name = "example.txt"
	const old = "a b\r\n旧内容\r\n"
	const work = "a    b\r\n当前内容\r\n"
	fs := workspace.NewMem("项目", map[string]string{name: work})
	d := &ide{fs: fs}
	d.addDiffTab(diffID(dkWork, name), name, "差异", old, work, true)
	tab := d.cur()
	tab.dk, tab.dv.Editable = dkWork, true
	a := &App{ide: d, prefs: prefs.Memory()}
	a.prefs.Set(pDiffIgnWS, true)
	a.applyDiffSource(tab, old, work, false)
	if got := tab.dv.New.String(); got != normEOL(work) || tab.dv.Old.Line(0) != "a    b" {
		t.Fatalf("仅应调整只读侧的空白，工作区实际为 %q", got)
	}
	a.saveCurrent()
	if got, err := fs.Read(name); err != nil || got != work {
		t.Fatalf("无修改的保存不应改写文件，实际 %q，错误 %v", got, err)
	}

	tab.dv.New.Edit(editor.Edit{Text: "新增\n"})
	a.saveCurrent()
	if got, err := fs.Read(name); err != nil || got != "新增\r\n"+work {
		t.Fatalf("保存应保留 CRLF 和原有空白，实际 %q，错误 %v", got, err)
	}
}

func TestEditableDiffKeepsEditsWhenDiskChanges(t *testing.T) {
	const p = "example.txt"
	const base = "第一行\r\n第二行\n"
	const latest = "第一行\n第二行\r\n"
	fs := workspace.NewMem("项目", map[string]string{p: base})
	a := &App{ide: &ide{fs: fs}, prefs: prefs.Memory()}
	a.openDiffKind(dkWork, p, true)
	tab := a.ide.cur()
	tab.dv.New.Edit(editor.Edit{Text: "未保存的编辑\n"})
	edited := tab.dv.New.String()
	if err := fs.Write(p, latest); err != nil {
		t.Fatal(err)
	}
	// 刷新差异后，保存仍应核对编辑开始时的原始内容。
	a.reloadDiffSource(tab)
	a.saveCurrent()
	if got, err := fs.Read(p); err != nil || got != latest {
		t.Fatalf("版本冲突时磁盘内容 %q，错误 %v", got, err)
	}
	if tab.dvNew != base || tab.dv.New.String() != edited || !tab.hasEdits() || tab.diffIssue != errDiffDiskChanged.Error() {
		t.Fatalf("版本冲突时应保留编辑和写入基准，当前提示 %q", tab.diffIssue)
	}
}

func TestEditableDiffSavesOriginallyAbsentFile(t *testing.T) {
	const p = "absent.txt"
	fs := workspace.NewMem("项目", nil)
	a := &App{ide: &ide{fs: fs}, prefs: prefs.Memory()}
	a.openDiffKind(dkWork, p, true)
	tab := a.ide.cur()
	tab.dv.New.Edit(editor.Edit{Text: "新内容"})
	a.saveCurrent()
	if got, err := fs.Read(p); err != nil || got != "新内容" || tab.diffWorkMissing || tab.hasEdits() {
		t.Fatalf("保存新文件后内容 %q，错误 %v，提示 %q", got, err, tab.diffIssue)
	}
}

// 窄档临时强制统一,窗口变宽后回到用户选的左右;没点过的标签跟随偏好。
func TestDiffLayoutSurvivesNarrow(t *testing.T) {
	a, tt := demoIDE(t)
	tt.Frame()
	a.openDiffKind(dkHead, "src/router.rs", true)
	tb := a.ide.cur()
	if tb == nil || !tb.diff {
		t.Fatal("应打开了差异标签")
	}
	if a.diffLayout(tb, false) != editor.DiffSplit {
		t.Fatal("默认偏好是左右")
	}
	tb.lay = 1 // 用户选了左右
	if a.diffLayout(tb, true) != editor.DiffUnified {
		t.Fatal("窄档应强制统一")
	}
	if a.diffLayout(tb, false) != editor.DiffSplit || tb.lay != 1 {
		t.Fatal("变宽后应回到左右,选择不能被改写")
	}
	tb.lay = 0
	a.prefs.Set("scm.diff", 1)
	if a.diffLayout(tb, false) != editor.DiffUnified {
		t.Fatal("没点过的标签应跟随偏好(统一)")
	}
}

// 在别处暂存 / 取消暂存之后,已打开的差异标签要跟着刷新;工作区一侧正在编辑的内容不被覆盖。
func TestRefreshDiffTabsAfterStage(t *testing.T) {
	a, tt := demoIDE(t)
	tt.Frame()
	a.openDiffKind(dkWork, "src/router.rs", true)
	tb := a.ide.tab(diffID(dkWork, "src/router.rs"))
	if tb == nil {
		t.Fatal("差异标签没打开")
	}
	work := tb.dv.New.String()
	// 在标签之外把整份工作区内容暂存(等价于 SCM 里点「暂存」)
	if err := a.repo.StageContent("src/router.rs", work); err != nil {
		t.Fatal(err)
	}
	a.refreshDiffTabs()
	if len(tb.dv.Hunks()) != 0 {
		t.Fatalf("暂存全部后,暂存区 ↔ 工作区应没有差异块,实际 %d 块", len(tb.dv.Hunks()))
	}
	tt.Frame()
	if !tt.HasText(diffEmptyText(dkWork)) {
		t.Fatalf("差异为空时应有说明,实际文本:%v", tt.Texts())
	}
	// 用户在工作区一侧改了内容:再刷新不能把它冲掉
	tb.dv.New.Reset(work + "// 我的修改\n")
	a.refreshDiffTabs()
	if !strings.HasSuffix(tb.dv.New.String(), "// 我的修改\n") {
		t.Fatal("正在编辑的工作区一侧被刷新覆盖了")
	}
}
