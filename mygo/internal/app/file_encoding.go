package app

import (
	"errors"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"gode/internal/diag"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	encunicode "golang.org/x/text/encoding/unicode"
)

const (
	utf8Encoding = "UTF-8"
	utf16LE      = "UTF-16 LE"
	utf16BE      = "UTF-16 BE"
	gb18030      = "GB18030"
	gbk          = "GBK"
	big5         = "Big5"
	shiftJIS     = "Shift JIS"
	eucJP        = "EUC-JP"
	eucKR        = "EUC-KR"
	windows1252  = "Windows-1252"
	utf8Mark     = "\xef\xbb\xbf"
	encodingHint = "无法自动识别文件编码，请选择编码重新打开。"
)

var fileEncodings = []struct {
	name  string
	codec encoding.Encoding
	mark  string
}{
	{name: utf8Encoding, mark: utf8Mark},
	{name: utf16LE, codec: encunicode.UTF16(encunicode.LittleEndian, encunicode.IgnoreBOM), mark: "\xff\xfe"},
	{name: utf16BE, codec: encunicode.UTF16(encunicode.BigEndian, encunicode.IgnoreBOM), mark: "\xfe\xff"},
	{name: gb18030, codec: simplifiedchinese.GB18030},
	{name: gbk, codec: simplifiedchinese.GBK},
	{name: big5, codec: traditionalchinese.Big5},
	{name: shiftJIS, codec: japanese.ShiftJIS},
	{name: eucJP, codec: japanese.EUCJP},
	{name: eucKR, codec: korean.EUCKR},
	{name: windows1252, codec: charmap.Windows1252},
}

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
	for _, option := range fileEncodings {
		if option.name == name {
			return option.codec, option.mark
		}
	}
	return nil, utf8Mark
}

var errNotText = errors.New("文件不是有效的文本")

func decodeAs(raw, name string) (string, fileEncoding, error) {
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
	if menuItem(m, "自动检测").Disabled(tab.encodingBusy).Chosen() {
		a.reopenFileEncoding(tab, "")
	}
	m.Separator()
	for _, option := range fileEncodings {
		name := option.name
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
	if a.ide.textSaves[tab.path] != nil {
		a.toast = "文件正在保存，请稍后重新打开"
		return
	}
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
				if diskBacked(fs, path) {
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
			current := a.tabsForPath(path)
			if !slices.Contains(current, tab) {
				return
			}
			if err != nil {
				switch {
				case name == "" && errors.Is(err, errNotText):
					a.toast = encodingHint
				case name == "":
					a.toast = "自动检测失败：" + err.Error()
				default:
					a.toast = "无法按 " + name + " 重开：" + err.Error()
				}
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
			for _, item := range current {
				if item.buf != nil {
					setKeepCursor(item, loaded.saved)
					item.buf.MarkSaved()
				} else {
					item.buf = loaded.buf
					item.st = &editor.State{Buffer: item.buf, ReadOnly: item.diskRO}
					item.resolvePendingJump()
				}
				item.saved, item.eol, item.eolDisk = loaded.saved, loaded.eol, loaded.eolDisk
				item.encoding, item.encodingIssue, item.err = loaded.encoding, false, ""
				item.eolManual, item.draftRecovered = false, false
				item.clearMarkdown()
				item.mm = nil
			}
			d.extSetState(path, extUnchanged)
			if !snap.mod.IsZero() {
				a.setDiskSnap(path, snap)
			}
			d.invalidate()
			ideLog.Info("已按编码重新打开", "path", path, "encoding", loaded.encoding.label(), "auto", name == "")
		}
	})
}

func (a *App) demoFileEncoding(mode string) {
	const name = "legacy-encoding.txt"
	if !a.runDemo || diskBacked(a.ide.fs, name) {
		return
	}
	format := fileEncoding{name: gb18030}
	switch mode {
	case "utf16le":
		format.name = utf16LE
	case "utf16be":
		format.name = utf16BE
	}
	raw, _ := format.encode("中文示例\r\n第二行\r\n")
	if mode == "invalid" || mode == "loading" {
		raw = "\xe9"
	}
	_ = a.ide.fs.Write(name, raw)
	a.ide.openFile(name, true)
	if tab := a.ide.tab(name); tab != nil && mode == "loading" {
		tab.encodingBusy = true
	}
}
