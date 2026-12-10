package app

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"gode/internal/kit"
	"gode/internal/theme"
)

type saveFormatType struct{ suffix, label string }

const formatTypePrefix = pFmtSave + ".fileType"
const formatDefaultKey = pFmtSave + ".defaultEnabled"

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

func (a *App) extraFormatTypes() []string {
	extras := make(map[string]bool)
	add := func(suffix string) {
		if _, preset := formatTypeBySuffix[suffix]; !preset && strings.HasPrefix(suffix, ".") {
			extras[suffix] = true
		}
	}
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

func (a *App) formatTypeEnabled(kind saveFormatType) bool {
	return a.prefs.Bool(kind.prefKey(), a.prefs.Bool(formatDefaultKey, true))
}

func (a *App) formatBatchControls(c *ui.Context) {
	disabled := !a.persistPrefs() || !a.prefs.Bool(pFmtSave, false)
	ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		for index, label := range []string{"全选", "全不选"} {
			if kit.Btn(c.Key(label), label, kit.BtnOpt{Small: true, Disabled: disabled}).Clicked() && !disabled {
				a.updateFormatPrefs(a.formatBatchPatch(index == 0), label)
			}
		}
	})
}

func (a *App) formatBatchPatch(enabled bool) map[string]any {
	patch := map[string]any{formatDefaultKey: nil}
	if !enabled {
		patch[formatDefaultKey] = false
	}
	for _, key := range a.prefs.Keys() {
		if key == formatTypePrefix || strings.HasPrefix(key, formatTypePrefix+".") {
			patch[key] = nil
		}
	}
	return patch
}

func (a *App) formatTypeControl(c *ui.Context) {
	disabled := !a.persistPrefs() || !a.prefs.Bool(pFmtSave, false)
	extra := a.extraFormatTypes()
	selected := 0
	ui.Column(c).Padding(4, 12, 10, 12).Gap(6).Children(func() {
		ui.Row(c).Wrap().Gap(8).Children(func() {
			draw := func(kind saveFormatType) {
				enabled := a.formatTypeEnabled(kind)
				if enabled {
					selected++
				}
				checked := enabled
				box := ui.Checkbox(c.Key(kind.prefKey()), &checked, kind.label).MinWidth(theme.Px(98)).Disabled(disabled).Label(kind.label + " 保存时格式化")
				if box.Clicked() && !disabled {
					a.setFormatTypeEnabled(kind, !enabled)
				}
			}
			for _, kind := range saveFormatTypes {
				draw(kind)
			}
			for _, suffix := range extra {
				draw(saveFormatType{suffix: suffix, label: suffix})
			}
		})
		ui.Text(c, "已选 "+itoa(selected)+" / "+itoa(len(saveFormatTypes)+len(extra))+" · Go、JSON、Markdown 使用内置规则，其他文本仅整理空白。").FontSize(theme.FsCap).TextColor(a.tk.Tx3)
	})
}

func (a *App) setFormatTypeEnabled(kind saveFormatType, enabled bool) {
	if !a.persistPrefs() || !a.prefs.Bool(pFmtSave, false) {
		return
	}
	a.writeFormatPref(kind.prefKey(), enabled, a.prefs.Bool(formatDefaultKey, true))
}

func (a *App) writeFormatPref(key string, enabled, defaultValue bool) {
	var value any
	if enabled != defaultValue {
		value = enabled
	}
	a.updateFormatPrefs(map[string]any{key: value}, key)
}

func (a *App) updateFormatPrefs(patch map[string]any, action string) {
	if a.prefs.Update(patch) {
		a.set.formatRev++
		setLog.Info("设置保存时格式化", "操作", action)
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
