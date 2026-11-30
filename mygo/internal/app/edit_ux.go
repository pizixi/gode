package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"gode/internal/diag"
)

var uxLog = diag.L("edit")

// uxState 汇总这一批编辑体验用到的界面状态。
type uxState struct {
	mdNoteOff     map[string]bool // 已点掉「写法会被规范化」提示条的文件
	mdFrontOff    map[string]bool // 已折叠的 YAML 头属性卡片(键 = 标签 id / 技能文件)
	rt            *richtext.Theme // 所见即所得的外观(换主题时清掉)
	blockCmtHint  string          // 块注释退化为行注释时的顶栏提示
	blockCmtUntil time.Time
}

// fileRef 是从文件树 / 编辑器标签 / 源代码管理里拖出来的一个文件或文件夹。
type fileRef struct {
	Path string // 相对项目根(多根工作区带文件夹名前缀)
	Dir  bool
}

// dragRef 提供可拖入编辑器或面板的工作区路径。
func dragRef(e ui.Element, p string, dir bool) ui.Element {
	if p == "" {
		return e
	}
	return e.Drag(fileRef{Path: p, Dir: dir})
}
