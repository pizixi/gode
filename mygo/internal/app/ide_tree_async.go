package app

import (
	"os"
	"time"

	"gode/internal/diag"
	"gode/internal/workspace"
)

type treeDirRead struct{ obsolete, dirty bool }

func (d *ide) cacheListing(dir string, entries []workspace.Entry) {
	delete(d.listStamp, dir)
	if d.listCache == nil {
		d.listCache = make(map[string][]workspace.Entry)
	}
	if d.listLast == nil {
		d.listLast = make(map[string][]workspace.Entry)
	}
	visible := d.visible(dir, entries)
	d.listCache[dir], d.listLast[dir] = visible, visible
	d.treeLineBuf = nil
}

// listDirAsync 在后台读一个目录,读完回主线程写进目录缓存(ide.listing 的异步一半)。
//
// 为什么:此前缓存失效(刷新 / 文件变化 / 换项目)后,界面线程在下一帧同步 os.ReadDir,磁盘慢或系统弹权限提示时
// 整个界面冻住(栈在 os.ReadDir)。
// 项目约定「界面线程不做阻塞 IO」,这里改为后台读;读的期间 listing 返回上一次读到的列表,树不闪空。
//
// 参数 dir:要读的目录。无返回值。读取结果若发现缓存在途中被清空(缓存换了一代),就丢弃,下一帧会重新请求。
func (a *App) listDirAsync(dir string) {
	d := a.ide
	read := d.listPend[dir]
	fs := d.fs
	previous, last := d.listStamp[dir], d.listLast[dir]
	a.bg("列目录", func() func() {
		defer diag.SpanSlow("ide", "列目录", 300*time.Millisecond, "dir", dir)()
		var stamp time.Time
		if diskBacked(fs, dir) {
			if info, err := os.Stat(fs.Abs(dir)); err == nil && info.IsDir() {
				stamp = info.ModTime()
			}
		}
		unchanged := !stamp.IsZero() && stamp.Equal(previous)
		var entries []workspace.Entry
		var err error
		if !unchanged {
			entries, err = fs.List(dir)
		}
		return func() {
			if d.fs != fs || d.listPend[dir] != read {
				return
			}
			delete(d.listPend, dir)
			if read.obsolete {
				d.treeLineBuf = nil
				return
			}
			if unchanged {
				d.listCache[dir], d.treeLineBuf = last, nil
				if read.dirty {
					delete(d.listCache, dir)
				}
				return
			}
			if err != nil {
				diag.L("ide").Warn("列目录失败", "dir", dir, "err", err)
			}
			d.cacheListing(dir, entries)
			if read.dirty {
				delete(d.listCache, dir)
			} else if err == nil && !stamp.IsZero() {
				if d.listStamp == nil {
					d.listStamp = make(map[string]time.Time)
				}
				d.listStamp[dir] = stamp
			}
		}
	})
}
