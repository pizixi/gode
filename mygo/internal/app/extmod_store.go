package app

// 外部修改检测按当前项目保存状态，切换时清理相对路径索引。
type extPathFlags struct {
	keep, deleted, orphan bool
}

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

func (d *ide) extSetFlags(p string, f extPathFlags) {
	if d.extmodFlags == nil {
		d.extmodFlags = map[string]extPathFlags{}
	}
	d.extmodFlags[p] = f
}
