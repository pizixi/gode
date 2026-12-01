package app

// 外部修改状态由同一路径的所有分栏共享。
type extmodState uint8

const (
	extUnchanged extmodState = iota
	extChanged               // 磁盘内容变化，等待用户处理。
	extKeep                  // 用户保留编辑器版本，覆盖前仍需确认。
	extDeleted               // 磁盘文件已删除，等待用户处理。
	extOrphan                // 文件已删除，用户保留了打开的标签。
)

func (d *ide) extAlerted(p string, cur diskSnap) bool {
	alerted, ok := d.extmodAlert[p]
	return ok && alerted.mod.Equal(cur.mod) && alerted.size == cur.size
}

func (d *ide) extMarkAlerted(p string, s diskSnap) {
	if d.extmodAlert == nil {
		d.extmodAlert = map[string]diskSnap{}
	}
	d.extmodAlert[p] = s
}

func (d *ide) extSetState(p string, s extmodState) {
	if s == extUnchanged {
		delete(d.extmodStates, p)
		return
	}
	if d.extmodStates == nil {
		d.extmodStates = map[string]extmodState{}
	}
	d.extmodStates[p] = s
}
