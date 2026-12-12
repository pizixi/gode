package app

import (
	"path"
	"strings"

	"github.com/egoist/mygo/ui"
	"gode/internal/kit"
	"gode/internal/matico"
	"gode/internal/theme"
)

func (a *App) fileIc(c *ui.Context, name string) ui.Element {
	return a.fileMark(c, name, kit.S14)
}

func (a *App) fileMark(c *ui.Context, name string, size float32) ui.Element {
	if a.prefs.Bool("appearance.fileIcons", true) {
		if icon := matico.File(name); icon != nil {
			pixels := theme.Px(size)
			return ui.Image(c, icon).Size(pixels, pixels).Shrink(0).TextColor(a.tk.Tx2)
		}
	}
	return kit.Ic(c, fileIcon(name), size).Shrink(0).TextColor(a.tk.Tx3)
}

// fileKindTone 是徽标取哪一种主题色。
type fileKindTone int

const (
	toneOk fileKindTone = iota
	toneErr
	toneWarn
	toneInfo
	toneVio
	toneCyan
	tonePink
	toneMuted
)

type fileKind struct {
	label string
	tone  fileKindTone
}

// fileKinds 按小写扩展名(不带点)查徽标。
var fileKinds = map[string]fileKind{
	"js": {"JS", toneWarn}, "mjs": {"JS", toneWarn}, "cjs": {"JS", toneWarn}, "jsx": {"JSX", toneWarn},
	"ts": {"TS", toneInfo}, "tsx": {"TSX", toneInfo}, "go": {"GO", toneCyan}, "rs": {"RS", toneWarn}, "py": {"PY", toneOk},
	"swift": {"SW", toneErr}, "java": {"JV", toneErr}, "kt": {"KT", toneVio},
	"c": {"C", toneInfo}, "h": {"H", toneInfo}, "cpp": {"C++", toneInfo}, "hpp": {"H++", toneInfo},
	"rb": {"RB", toneErr}, "php": {"PHP", toneVio}, "lua": {"LU", toneInfo},
	"sh": {"SH", toneOk}, "zsh": {"SH", toneOk}, "bash": {"SH", toneOk},
	"html": {"HT", toneErr}, "css": {"#", tonePink}, "scss": {"#", tonePink}, "less": {"#", tonePink}, "vue": {"VU", toneOk},
	"md": {"MD", toneMuted}, "mdx": {"MD", toneMuted}, "json": {"{}", toneWarn},
	"toml": {"TM", toneMuted}, "yaml": {"YM", toneErr}, "yml": {"YM", toneErr},
	"sql": {"SQ", toneVio}, "csv": {"CS", toneOk}, "xml": {"XM", toneWarn},
}

// fileKindOf 返回文件名对应的徽标;没有扩展名(Makefile、.gitignore)或不认识的返回 false。
func fileKindOf(name string) (fileKind, bool) {
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
	if ext == "" {
		return fileKind{}, false
	}
	k, ok := fileKinds[ext]
	return k, ok
}

func (a *App) fileKindColor(tone fileKindTone) ui.Color {
	t := a.tk
	switch tone {
	case toneOk:
		return t.Ok
	case toneErr:
		return t.Err
	case toneWarn:
		return t.Warn
	case toneInfo:
		return t.Info
	case toneVio:
		return t.Vio
	case toneCyan:
		return t.Cyan
	case tonePink:
		return t.Pink
	}
	return t.Tx2
}
