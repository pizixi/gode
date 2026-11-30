package app

// askCloseTermTab 关闭第 i 个终端标签;有前台命令时先确认。
func (a *App) askCloseTermTab(i int) {
	if i < 0 || i >= len(a.ide.tps) {
		return
	}
	a.confirmEndTerminal(a.ide.tps[i], func() { a.closeTermTab(i) })
}

func (a *App) confirmEndTerminal(tp *termPanel, end func()) {
	running := tp.t != nil && tp.t.CmdRunning()
	switch {
	case !a.termCloseNeedsConfirm(running):
		end()
	case running:
		a.confirmEndRunningTerminal(end)
	default:
		a.confirmDlg("关闭终端?", "将结束此 shell 会话。", "关闭", false, end)
	}
}

func (a *App) confirmEndRunningTerminal(end func()) {
	a.confirmDlg("结束正在运行的命令?", "这个终端里还有前台命令在跑,结束 shell 会一并终止。", "结束 shell", true, end)
}
