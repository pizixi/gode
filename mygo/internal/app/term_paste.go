package app

import (
	"runtime"
	"slices"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func (a *App) pasteTerminalClipboard(tp *termPanel, clipboard ui.Services) {
	if !a.visibleTerminal(tp) || tp.t == nil {
		return
	}
	if exited, _ := tp.t.Exited(); exited {
		return
	}
	text := clipboard.ReadClipboard()
	if !a.visibleTerminal(tp) {
		return
	}
	if text != "" {
		a.termPaste(tp, text)
		return
	}
	if runtime.GOOS == "windows" && slices.Contains(clipboard.ClipboardFormats(), transfer.PNG) && a.visibleTerminal(tp) {
		tp.sel.on, tp.focusIt = false, true
		tp.t.SendKey('v', "", uv.ModAlt)
		log.Debug("转发 Windows 终端图片粘贴")
	}
}

// termPaste 向终端粘贴;多行时按偏好确认。
func (a *App) termPaste(tp *termPanel, s string) {
	if tp == nil || tp.t == nil {
		return
	}
	s = strings.TrimSuffix(s, "\n")
	if a.termPasteNeedsConfirm(s) {
		a.confirmDlg("粘贴多行文字?", "剪贴板里有多行内容,将一次性送入 shell。", "粘贴", false, func() {
			if !a.visibleTerminal(tp) {
				return
			}
			tp.t.Paste(s)
			tp.focusIt = true
		})
		return
	}
	tp.t.Paste(s)
	tp.focusIt = true
}
