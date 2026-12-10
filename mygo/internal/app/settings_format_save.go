package app

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"gode/internal/kit"
)

type saveFormatType struct{ suffix, label string }

const formatTypePrefix = pFmtSave + ".fileType"

func (kind saveFormatType) prefKey() string { return formatTypePrefix + kind.suffix }

var saveFormatTypes, formatTypeBySuffix = func() ([]saveFormatType, map[string]saveFormatType) {
	var types []saveFormatType
	bySuffix := make(map[string]saveFormatType)
	for _, preset := range []struct{ label, suffixes string }{
		{"Go", ".go"}, {"JSON", ".json"}, {"Markdown", ".md .markdown .mdc"},
		{"JavaScript", ".js .jsx .mjs .cjs"}, {"TypeScript", ".ts .tsx .mts .cts"},
		{"Python", ".py .pyi .pyw"}, {"HTML", ".html .htm"}, {"CSS", ".css"},
		{"Rust", ".rs"}, {"Java", ".java"}, {"C/C++", ".c .h .cc .hh .cpp .hpp .cxx .hxx"},
		{"Shell", ".sh .bash .zsh .ksh"}, {"YAML", ".yaml .yml"}, {"TOML", ".toml"},
		{"纯文本", ".txt .text"}, {"无扩展名", ""},
	} {
		primary, _, _ := strings.Cut(preset.suffixes, " ")
		kind := saveFormatType{suffix: primary, label: preset.label}
		types = append(types, kind)
		for suffix := range strings.SplitSeq(preset.suffixes, " ") {
			bySuffix[suffix] = kind
		}
	}
	return types, bySuffix
}()

func formatTypeForFile(name string) saveFormatType {
	suffix := strings.ToLower(filepath.Ext(name))
	if suffix == "." {
		suffix = ""
	}
	if kind, ok := formatTypeBySuffix[suffix]; ok {
		return kind
	}
	return saveFormatType{suffix: suffix, label: suffix}
}

func (a *App) extraFormatTypes(current saveFormatType) []string {
	extras := make(map[string]bool)
	add := func(suffix string) {
		if _, preset := formatTypeBySuffix[suffix]; !preset && strings.HasPrefix(suffix, ".") {
			extras[suffix] = true
		}
	}
	add(current.suffix)
	for _, tabs := range [][]*ideTab{a.ide.tabs, a.ide.tabs2} {
		for _, tab := range tabs {
			if isFileTab(tab) && !tab.diff && tab.viewer == "" {
				add(formatTypeForFile(tab.path).suffix)
			}
		}
	}
	for _, key := range a.prefs.Keys() {
		if suffix, ok := strings.CutPrefix(key, formatTypePrefix); ok {
			add(suffix)
		}
	}
	ordered := make([]string, 0, len(extras))
	for suffix := range extras {
		ordered = append(ordered, suffix)
	}
	slices.Sort(ordered)
	return ordered
}

func (a *App) formatTypeControl(c *ui.Context) {
	current := a.set.formatType
	if current.label == "" {
		current = saveFormatTypes[0]
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		picker := kit.Btn(c.Key("format-type-picker"), current.label, kit.BtnOpt{Small: true, Icon: "chevD"}).Label("选择文件类型")
		kit.MenuBtn(picker, func(menu *ui.Menu) {
			option := func(kind saveFormatType) {
				if menu.Item(kind.label).Checked(kind == current).Chosen() {
					a.set.formatType = kind
				}
			}
			for _, kind := range saveFormatTypes {
				option(kind)
			}
			if extra := a.extraFormatTypes(current); len(extra) > 0 {
				menu.Separator()
				for _, suffix := range extra {
					option(saveFormatType{suffix: suffix, label: suffix})
				}
			}
		})
		enabled := a.prefs.Bool(current.prefKey(), true)
		if kit.Tog(c, enabled, "tog-"+current.prefKey(), kit.TogOpt{Disabled: !a.prefs.Bool(pFmtSave, false), Label: current.label + " 保存时格式化"}) {
			a.setFormatTypeEnabled(current, !enabled)
		}
	})
}

func (a *App) setFormatTypeEnabled(kind saveFormatType, enabled bool) {
	if !a.persistPrefs() || !a.prefs.Bool(pFmtSave, false) {
		return
	}
	a.writeFormatPref(kind.prefKey(), enabled, true)
}

func (a *App) writeFormatPref(key string, enabled, defaultValue bool) {
	var value any
	if enabled != defaultValue {
		value = enabled
	}
	if a.prefs.Update(map[string]any{key: value}) {
		a.set.formatRev++
		setLog.Info("设置保存时格式化", "键", key, "启用", enabled)
		a.saveFormatTypes()
	}
}

func (a *App) saveFormatTypes() {
	if !a.persistPrefs() {
		return
	}
	store, revision := a.prefs, a.set.formatRev
	a.bg("保存格式化类型设置", func() func() {
		defer diag.SpanSlow("settings", "保存格式化类型设置", 100*time.Millisecond)()
		err := store.Save()
		return func() {
			if err == nil {
				a.set.formatSaved = max(a.set.formatSaved, revision)
			} else if revision == a.set.formatRev && revision > a.set.formatSaved {
				setLog.Warn("保存格式化类型设置失败", "err", err)
				a.formatTypeSaveWarning()
			}
		}
	})
}

func (a *App) formatTypeSaveWarning() {
	a.noticeWarn("格式化设置未保存", "请检查设置目录权限后重试。", []noticeAction{{label: "重试保存", run: a.saveFormatTypes}})
}

func (a *App) SavePendingFormatTypes() {
	if a.persistPrefs() && a.set.formatSaved < a.set.formatRev {
		_ = a.prefs.Save()
	}
}
