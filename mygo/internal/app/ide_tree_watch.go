package app

import (
	"context"
	"path"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"gode/internal/workspace"
)

type treeWatchSession struct {
	ctx      context.Context
	cancel   context.CancelFunc
	fallback map[string]time.Time
}

func (desk *ide) stopTreeWork() {
	if session := desk.treeWatch; session != nil {
		session.cancel()
		desk.treeWatch = nil
	}
	if scan := desk.filterScan; scan != nil {
		scan.cancel()
		desk.filterScan = nil
	}
	desk.filterLast, desk.filterNext = nil, time.Time{}
}

func (a *App) syncTreeWatch(c *ui.Context) {
	if a.win == nil || a.ide.rootShut {
		return
	}
	desk := a.ide
	if desk.treeWatch == nil {
		ctx, cancel := context.WithCancel(context.Background())
		session := &treeWatchSession{ctx: ctx, cancel: cancel, fallback: make(map[string]time.Time)}
		desk.treeWatch = session
		switch fs := workspace.Unwrap(desk.fs).(type) {
		case *workspace.OS:
			a.startTreeWatch(session, "", fs.Abs(""))
		case *workspace.Multi:
			for _, root := range fs.Roots() {
				if diskBacked(root.FS, "") {
					a.startTreeWatch(session, root.Name, root.FS.Abs(""))
				}
			}
		}
	}
	now := a.now()
	for prefix, next := range desk.treeWatch.fallback {
		if !next.After(now) {
			desk.treeChanged(map[string]bool{prefix: true})
			next = now.Add(4 * time.Second)
			desk.treeWatch.fallback[prefix] = next
		}
		c.After(next.Sub(now))
	}
}

func (a *App) startTreeWatch(session *treeWatchSession, prefix, root string) {
	a.bg("监听文件树", func() func() {
		defer diag.SpanSlow("ide", "建立文件树监听", 250*time.Millisecond)()
		watcher, err := mygo.WatchFiles(session.ctx, root, mygo.FileWatchOptions{
			Recursive: true, HintsOnly: true, MaxEntries: 1024,
			Debounce: 150 * time.Millisecond, MaxDelay: 700 * time.Millisecond,
			Ignore: func(rel string, dir bool) bool { return dir && workspace.TreeIgnored(path.Base(rel)) },
		})
		if session.ctx.Err() != nil {
			return nil
		}
		return func() {
			if a.ide.treeWatch != session {
				return
			}
			if err != nil {
				session.degrade(prefix, err)
				return
			}
			a.ide.treeChanged(map[string]bool{prefix: true})
			a.nextTreeChange(session, prefix, watcher)
		}
	})
}

func (session *treeWatchSession) degrade(prefix string, err error) {
	treeLog.Warn("文件树监听不可用，改为低频核对", "根", prefix, "err", err)
	session.fallback[prefix] = time.Time{}
}

func (a *App) nextTreeChange(session *treeWatchSession, prefix string, watcher *mygo.FileWatcher) {
	a.bg("等待文件树变更", func() func() {
		events, err := watcher.Next(session.ctx)
		if session.ctx.Err() != nil {
			return nil
		}
		dirs := make(map[string]bool, len(events))
		for _, event := range events {
			dir := prefix
			if event.Path != "." {
				dir = path.Join(prefix, event.Path)
			}
			dirs[dir] = true
		}
		return func() {
			if a.ide.treeWatch != session {
				return
			}
			if err != nil {
				session.degrade(prefix, err)
				return
			}
			a.ide.treeChanged(dirs)
			a.nextTreeChange(session, prefix, watcher)
		}
	})
}

func (desk *ide) treeChanged(dirs map[string]bool) {
	if len(dirs) == 0 {
		return
	}
	affected := func(dir string) bool {
		for !dirs[dir] && dir != "" {
			dir = parentDir(dir)
		}
		return dirs[dir]
	}
	for dir := range dirs {
		delete(desk.listStamp, dir)
	}
	for dir := range desk.listCache {
		if affected(dir) {
			delete(desk.listCache, dir)
			desk.treeLineBuf = nil
		}
	}
	for dir, read := range desk.listPend {
		if affected(dir) {
			read.dirty = true
		}
	}
	desk.dropFileCatalog()
}
