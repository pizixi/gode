package app

import (
	"errors"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	encunicode "golang.org/x/text/encoding/unicode"
)

const (
	utf8Encoding = "UTF-8"
	utf16LE      = "UTF-16 LE"
	utf16BE      = "UTF-16 BE"
	gb18030      = "GB18030"
	utf8Mark     = "\xef\xbb\xbf"
)

type fileEncoding struct {
	name string
	bom  string
}

func (e fileEncoding) label() string {
	if e.name == "" || e.name == utf8Encoding {
		if e.bom != "" {
			return "UTF-8 BOM"
		}
		return utf8Encoding
	}
	return e.name
}

func (e fileEncoding) legacy() bool { return e.name != "" && e.name != utf8Encoding }

func encodingFor(name string) (encoding.Encoding, string) {
	switch name {
	case utf16LE:
		return encunicode.UTF16(encunicode.LittleEndian, encunicode.IgnoreBOM), "\xff\xfe"
	case utf16BE:
		return encunicode.UTF16(encunicode.BigEndian, encunicode.IgnoreBOM), "\xfe\xff"
	case gb18030:
		return simplifiedchinese.GB18030, ""
	}
	return nil, utf8Mark
}

var errNotText = errors.New("文件不是有效的文本")

func decodeFileText(raw, name string) (string, fileEncoding, error) {
	if name == "" {
		switch {
		case strings.HasPrefix(raw, "\xff\xfe"):
			name = utf16LE
		case strings.HasPrefix(raw, "\xfe\xff"):
			name = utf16BE
		default:
			name = utf8Encoding
		}
	}
	codec, mark := encodingFor(name)
	if codec == nil {
		name = utf8Encoding
	}
	format := fileEncoding{name: name}
	if mark != "" && strings.HasPrefix(raw, mark) {
		format.bom = mark
		raw = raw[len(mark):]
	}
	text := raw
	if codec != nil {
		var err error
		text, err = codec.NewDecoder().String(raw)
		if err != nil {
			return "", format, errNotText
		}
		// 解码器遇到不完整序列可能生成替换字符，往返校验避免保存时覆盖原字节。
		if back, err := codec.NewEncoder().String(text); err != nil || back != raw {
			return "", format, errNotText
		}
	}
	if !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
		return "", format, errNotText
	}
	return text, format, nil
}

func (e fileEncoding) encode(text string) (string, error) {
	codec, _ := encodingFor(e.name)
	if codec != nil {
		var err error
		text, err = codec.NewEncoder().String(text)
		if err != nil {
			return "", errors.New("内容无法用 " + e.label() + " 编码")
		}
	}
	return e.bom + text, nil
}

func (a *App) encodingMenuFor(m *ui.Menu, tab *ideTab) {
	for _, name := range []string{utf8Encoding, utf16LE, utf16BE, gb18030} {
		if menuItem(m, name).Radio(!tab.encodingIssue && (tab.encoding.name == name || tab.encoding.name == "" && name == utf8Encoding)).
			Disabled(tab.encodingBusy).Chosen() {
			a.reopenFileEncoding(tab, name)
		}
	}
}

func (a *App) reopenFileEncoding(tab *ideTab, name string) {
	apply := func() { a.readFileEncoding(tab, name) }
	if !a.anyDirtyForPath(tab.path) {
		apply()
		return
	}
	a.confirmDlg("以其他编码重新打开？", "重新打开会丢弃此文件中的未保存修改。", "重新打开", true, apply)
}

func (a *App) readFileEncoding(tab *ideTab, name string) {
	if tab.encodingBusy {
		return
	}
	tab.encodingBusy = true
	d, path := a.ide, tab.path
	fs, ro, lang := d.fs, tab.diskRO, tab.langPick
	type previousText struct {
		tab     *ideTab
		version uint64
	}
	var prev []previousText
	for _, t := range a.tabsForPath(path) {
		var version uint64
		if t.buf != nil {
			version = t.buf.Version()
		}
		prev = append(prev, previousText{tab: t, version: version})
	}
	a.bg("按编码重新打开", func() func() {
		defer diag.SpanSlow("ide", "按编码重新打开", 150*time.Millisecond, "path", path)()
		raw, err := fs.Read(path)
		var snap diskSnap
		loaded := &ideTab{path: path, diskRO: ro, langPick: lang}
		if err == nil {
			text, format, decodeErr := decodeFileText(raw, name)
			err = decodeErr
			if err == nil {
				loader := ide{fs: fs}
				loader.initFileText(loaded, text, format)
				if diskBacked(fs) {
					if info, statErr := os.Stat(fs.Abs(path)); statErr == nil {
						snap = diskSnap{mod: info.ModTime(), size: info.Size()}
					}
				}
			}
		}
		return func() {
			tab.encodingBusy = false
			if a.ide != d || d.fs != fs {
				return
			}
			if err != nil {
				a.toast = "无法按 " + name + " 重开：" + err.Error()
				ideLog.Warn("按编码重新打开失败", "path", path, "encoding", name, "err", err)
				if tab.buf == nil {
					tab.err = a.toast
				}
				return
			}
			for _, p := range prev {
				if p.tab.buf != nil && p.tab.buf.Version() != p.version {
					a.toast = "文件在读取期间已修改，请重试"
					return
				}
			}
			for _, item := range a.tabsForPath(path) {
				if item.buf != nil {
					setKeepCursor(item, loaded.saved)
					item.buf.MarkSaved()
				} else {
					item.buf, item.st = loaded.buf, loaded.st
				}
				item.saved, item.eol, item.eolDisk = loaded.saved, loaded.eol, loaded.eolDisk
				item.encoding, item.encodingIssue, item.err = loaded.encoding, false, ""
				item.draftRecovered, item.extBanner, item.extKeep, item.extDeleted, item.extOrphan = false, false, false, false, false
				item.md, item.mm = nil, nil
			}
			delete(d.extmodFlags, path)
			if !snap.mod.IsZero() {
				a.setDiskSnap(path, snap)
			}
			d.invalidate()
			ideLog.Info("已按编码重新打开", "path", path, "encoding", name)
		}
	})
}

func (a *App) demoFileEncoding(mode string) {
	if !a.runDemo || diskBacked(a.ide.fs) {
		return
	}
	const name = "legacy-encoding.txt"
	raw, _ := fileEncoding{name: gb18030}.encode("中文示例\r\n第二行\r\n")
	_ = a.ide.fs.Write(name, raw)
	a.ide.openFile(name, true)
	if tab := a.ide.tab(name); tab != nil {
		switch mode {
		case "gb18030":
			a.readFileEncoding(tab, gb18030)
		case "loading":
			tab.encodingBusy = true
		}
	}
}
