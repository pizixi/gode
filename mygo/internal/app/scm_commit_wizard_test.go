package app

import (
	"slices"
	"strings"
	"testing"
)

func TestCommitWizard(t *testing.T) {
	app, tester := newTestApp(t)
	app.ActivateWorkspace("ws-fullstack")
	app.OpenSCM()
	tester.Frame()
	app.startCommitWizard()
	tester.Frame()
	wizard := app.cw
	// 演示项目还包含有改动的子模块和正在解决冲突的文档仓库。
	if wizard == nil || !slices.Equal(wizard.order, []int{0, 1, 2, 3}) || app.repoAct != 0 || strings.TrimSpace(app.sc.msg) == "" {
		t.Fatalf("向导应从 router-demo 开始并预填说明：%+v act=%d", wizard, app.repoAct)
	}
	app.setActiveRepo(1)
	tester.Frame()
	if app.cw != wizard || wizard.pos != 0 {
		t.Fatal("手动切仓库不应退出向导")
	}
	app.wizardGo(wizard.pos)
	if app.repoAct != 0 {
		t.Fatal("回到向导应切回当前步仓库")
	}
	app.wizardAfterCommit()
	tester.Frame()
	if wizard.pos != 1 || app.repoAct != 1 || strings.TrimSpace(app.sc.msg) == "" {
		t.Fatal("提交后应前进到下一个仓库并预填说明")
	}
	for step := 1; step < len(wizard.order); step++ {
		if app.repoAct != wizard.order[step] || wizard.pos != step || !wizard.finished.IsZero() {
			t.Fatalf("提交步骤未切到第 %d 个仓库", step+1)
		}
		app.wizardNext("skip")
	}
	if wizard.finished.IsZero() || wizard.count("ok") != 1 || wizard.count("skip") != 3 {
		t.Fatal("跳过最后一个仓库后应汇总结果")
	}
}
