package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"gode/internal/workspace"
)

const (
	draftsFile    = "project-drafts.json"
	draftDelay    = 2 * time.Second
	draftMaxBytes = 8 << 20
	draftMaxFiles = 64
)

type draftText struct {
	Path     string            `json:"path"`
	Text     string            `json:"text"`
	Base     [sha256.Size]byte `json:"base"`
	EOL      string            `json:"eol"`
	DiskEOL  string            `json:"diskEol"`
	Encoding string            `json:"encoding,omitempty"`
	baseText string
}

type draftDisk struct {
	Key   string      `json:"key"`
	Files []draftText `json:"files"`
}

type draftWriter struct {
	mu   sync.Mutex
	path string
	rev  uint64
}

type projectDrafts struct {
	writer         draftWriter
	rev            uint64
	count          int
	due            time.Time
	loading, ready bool
	saving         bool
	discard        bool
	diskKey        string
}

func draftEligible(tab *ideTab) bool {
	return isFileTab(tab) && tab.buf != nil && !tab.diff && !tab.diskRO && tab.dirty()
}

// draftTick 先比较缓冲区版本。稳定时不复制文本，不触发定时唤醒。
func (a *App) draftTick(c *ui.Context) {
	r := &a.drafts
	if r.writer.path == "" || !a.RestoreEnabled() || a.ide.restoreCancel != nil {
		return
	}
	if !r.ready {
		if !r.loading {
			a.loadDrafts()
		}
		return
	}
	if r.saving {
		return
	}
	count, changed := 0, false
	for _, group := range [][]*ideTab{a.ide.tabs, a.ide.tabs2} {
		for _, tab := range group {
			if draftEligible(tab) {
				count++
				changed = changed || tab.draftRev != r.rev || tab.draftVersion != tab.buf.Version() || tab.draftEOL != tab.eolNow()
			}
		}
	}
	if !changed && count == r.count && r.due.IsZero() && (count != 0 || r.diskKey == "" || r.diskKey != a.runtimeKey()) {
		return
	}
	now := a.now()
	if r.due.IsZero() && count >= r.count && count > 0 {
		r.due = now.Add(draftDelay)
	}
	if timeLeft := r.due.Sub(now); timeLeft > 0 {
		c.After(timeLeft)
		return
	}
	r.rev++
	r.count, r.due = count, time.Time{}
	a.queueDraftWrite(a.captureDrafts())
}

func (a *App) captureDrafts() draftDisk {
	r := &a.drafts
	st := draftDisk{Key: a.runtimeKey()}
	seen := make(map[string]bool)
	size := 0
	for _, group := range [][]*ideTab{a.ide.tabs, a.ide.tabs2} {
		for _, tab := range group {
			if !draftEligible(tab) {
				continue
			}
			tab.draftRev, tab.draftVersion, tab.draftEOL = r.rev, tab.buf.Version(), tab.eolNow()
			if seen[tab.path] || len(st.Files) >= draftMaxFiles || size+tab.buf.Len() > draftMaxBytes {
				continue
			}
			seen[tab.path] = true
			size += tab.buf.Len()
			st.Files = append(st.Files, draftText{
				Path: tab.path, Text: tab.buf.String(), baseText: tab.saved,
				EOL: tab.eolNow(), DiskEOL: tab.eolSaved(), Encoding: tab.encoding.name,
			})
		}
	}
	return st
}

func (a *App) queueDraftWrite(st draftDisk) {
	r := &a.drafts
	rev := r.rev
	r.saving = true
	a.bg("保存未保存草稿", func() func() {
		err := r.writer.write(rev, st)
		return func() {
			if rev != r.rev {
				return
			}
			r.saving = false
			if err != nil {
				r.due = a.now().Add(sessionSaveRetry)
				restoreLog.Warn("保存草稿失败", "err", err)
				return
			}
			r.diskKey = ""
			if len(st.Files) > 0 {
				r.diskKey = st.Key
			}
		}
	})
}

func (a *App) loadDrafts() {
	r := &a.drafts
	r.loading = true
	d, key := a.ide, a.runtimeKey()
	fs, filename := d.fs, r.writer.path
	opened := make(map[string]bool)
	for _, tab := range a.allFileTabs() {
		if isFileTab(tab) && tab.buf != nil {
			opened[tab.path] = true
		}
	}
	a.bg("读取未保存草稿", func() func() {
		defer diag.SpanSlow("editor", "读取未保存草稿", 120*time.Millisecond)()
		st, err := readDrafts(filename)
		add := map[string]*ideTab{}
		if err == nil && st.Key == key {
			loader := ide{fs: fs}
			budget := int64(draftMaxBytes)
			for _, file := range st.Files {
				if !opened[file.Path] {
					tab := &ideTab{id: file.Path, path: file.Path, encoding: fileEncoding{name: file.Encoding}}
					if info, statErr := os.Stat(fs.Abs(file.Path)); statErr == nil && info.Size() <= budget {
						raw, readErr := workspace.ReadLimit(fs, file.Path, int(budget))
						loader.decodeTab(tab, raw, readErr)
						budget -= info.Size()
					}
					add[file.Path] = tab
				}
			}
		}
		return func() {
			r.loading = false
			if d.fs != fs || a.runtimeKey() != key {
				return
			}
			r.ready = true
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				restoreLog.Warn("读取草稿失败", "err", err)
			}
			if err == nil {
				r.diskKey = st.Key
			}
			if err == nil && st.Key == key && a.RestoreEnabled() {
				for _, file := range st.Files {
					if tb := d.tab(file.Path); tb != nil && tb.buf != nil {
						a.applyDraft(tb, file)
					} else if tab := add[file.Path]; tab != nil {
						if tb != nil {
							d.closeTab(tb.id)
						}
						d.addTab(tab)
						a.applyDraft(tab, file)
					}
				}
			}
		}
	})
}

func readDrafts(name string) (draftDisk, error) {
	var st draftDisk
	f, err := os.Open(name)
	if err != nil {
		return st, err
	}
	defer f.Close()
	err = json.NewDecoder(io.LimitReader(f, 6*draftMaxBytes+(1<<20))).Decode(&st)
	total := 0
	for _, entry := range st.Files {
		total += len(entry.Text)
		if entry.Path == "" || !utf8.ValidString(entry.Text) {
			return draftDisk{}, errors.New("草稿内容无效")
		}
	}
	if len(st.Files) > draftMaxFiles || total > draftMaxBytes {
		return draftDisk{}, errors.New("草稿超出大小限制")
	}
	return st, err
}

func (a *App) applyDraft(tab *ideTab, file draftText) {
	d := a.ide
	if tab.dirty() {
		id := "diff:draft:" + tab.path
		d.addDiffTab(id, tab.path, "当前编辑 ↔ 恢复的草稿", tab.buf.String(), file.Text, true)
		if diff := d.tab(id); diff != nil && diff.dv != nil {
			diff.dv.Editable = false
		}
		return
	}
	if tab.buf != nil && tab.saved == file.Text && tab.eolSaved() == file.EOL {
		return
	}
	conflict := tab.buf == nil || sha256.Sum256([]byte(tab.saved)) != file.Base || tab.eolSaved() != file.DiskEOL
	if tab.buf == nil {
		tab.buf = editor.NewBuffer("")
		tab.buf.SetLanguage(langForFile(tab.path, file.Text))
		tab.st = &editor.State{Buffer: tab.buf}
		tab.err = ""
	}
	tab.buf.Set(file.Text)
	for _, other := range a.tabsForPath(tab.path) {
		if other.buf == tab.buf {
			other.eol, other.draftRecovered = file.EOL, true
			other.eolManual = file.EOL != file.DiskEOL
		}
	}
	if conflict {
		d.extSetState(tab.path, extChanged)
	}
	restoreLog.Info("恢复未保存草稿", "path", tab.path, "conflict", conflict)
}

func (a *App) discardProjectDrafts() {
	r := &a.drafts
	if !r.ready || r.writer.path == "" || !a.RestoreEnabled() {
		return
	}
	if r.diskKey != a.runtimeKey() && !r.saving {
		return
	}
	r.rev++
	r.count, r.due = 0, time.Time{}
	a.queueDraftWrite(draftDisk{})
}

func (a *App) finishDrafts() {
	r := &a.drafts
	r.rev++
	var st draftDisk
	if !r.discard {
		st = a.captureDrafts()
	}
	if len(st.Files) == 0 && !r.saving && r.diskKey != a.runtimeKey() {
		return
	}
	if err := r.writer.write(r.rev, st); err != nil {
		restoreLog.Warn("退出时保存草稿失败", "err", err)
	}
}

func (w *draftWriter) write(rev uint64, st draftDisk) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if rev <= w.rev {
		return nil
	}
	defer diag.SpanSlow("editor", "写入未保存草稿", 120*time.Millisecond)()
	if len(st.Files) == 0 {
		if err := os.Remove(w.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		w.rev = rev
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(w.path), 0o700); err != nil {
		return err
	}
	tmp := w.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	for i := range st.Files {
		file := &st.Files[i]
		file.Base = sha256.Sum256([]byte(file.baseText))
		file.baseText = ""
	}
	if err := errors.Join(enc.Encode(st), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp, w.path); err != nil {
		return err
	}
	w.rev = rev
	return nil
}
