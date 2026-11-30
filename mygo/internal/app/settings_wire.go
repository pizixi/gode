package app

import (
	"image/color"
	"os"
	"strconv"

	"github.com/egoist/mygo/ui"
	"gode/internal/diag"
	"gode/internal/term"
	"gode/internal/theme"
)

const (
	pSysFollow   = "appearance.system"
	pScrollbar   = "appearance.scrollbar"
	pPrivacyLvl  = "privacy.level"
	pAdvWatchdog = "adv.watchdog"
	pScmDiffMax  = "scm.diffMax"
	pScmFetch    = "scm.fetch"
	pScmFetchMin = "scm.fetchMin"
	pAboutAuto   = "about.autoUpdate"
	pAboutChan   = "about.channel"
)

func (a *App) MigrateSettingsPrefs() {
	migrateIconStyles(a.prefs)
}

func (a *App) DiffMaxPref() string {
	return a.prefs.Str(pScmDiffMax, "512 KB")
}

func (a *App) ApplyDiagPrefs() {
	if os.Getenv("GODE_LOG") == "" {
		levels := []diag.Level{diag.LevelError, diag.LevelWarn, diag.LevelInfo, diag.LevelDebug}
		index := a.prefs.Int(pPrivacyLvl, 2)
		if index < 0 || index >= len(levels) {
			index = 2
		}
		diag.SetLevel(levels[index])
	}
	diag.SetWatchdogEnabled(a.prefs.Bool(pAdvWatchdog, true))
	diag.SetVerbosePerf(a.prefs.Bool(pPerfVerbose, false))
}

func (a *App) preferredPalette() theme.Palette {
	selected := theme.Find(a.prefs.Str(kTheme, a.defaultPal))
	if a.prefs.Bool(pSysFollow, false) {
		return theme.Find(themePairFor(selected.ID, desktopIsDark()))
	}
	return selected
}

func themePairFor(base string, sysDark bool) string {
	lightDark := map[string]string{
		"paper": "ink", "mist": "graphite", "celadon": "aurora",
		"ink": "paper", "graphite": "mist", "aurora": "celadon",
		"glow": "glow-night", "glow-night": "glow",
	}
	if theme.Find(base).Dark == sysDark {
		return base
	}
	if paired := lightDark[base]; paired != "" {
		return paired
	}
	if sysDark {
		return "ink"
	}
	return "paper"
}

func (a *App) TermStartOpts(cols, rows, scrollback int, cwd string) term.Options {
	opts := term.Options{Cols: cols, Rows: rows, Scrollback: scrollback, Cwd: cwd, Notify: a.redraw}
	opts.FG, opts.BG, opts.Dark = a.termThemeColors()
	opts.Integration = a.prefs.Bool(pTermIntegrate, true)
	opts.LoginShell = a.prefs.Bool("term.login", true)
	if !a.prefs.Bool("term.cwd", true) {
		opts.Cwd = ""
	}
	opts.Shell = a.prefs.Str("term.shell", "")
	opts.ShellArgs = parseShellArgs(a.prefs.Str(pTermShellArgs, ""))
	opts.Env = parseTermEnv(a.prefs.Str(pTermEnv, ""))
	if value, err := strconv.Atoi(a.prefs.Str("term.scrollback", "")); err == nil && value > 0 {
		opts.Scrollback = value
	}
	return opts
}

func (a *App) termThemeColors() (fg, bg color.Color, dark bool) {
	t := a.tk
	rgba := func(col ui.Color) color.Color { return color.RGBA{R: col.R, G: col.G, B: col.B, A: 255} }
	return rgba(t.Tx1), rgba(t.BG), t.Dark()
}

func (a *App) syncTermColors() {
	if a.ide == nil || a.tk == nil {
		return
	}
	fg, bg, _ := a.termThemeColors()
	for panel := range a.ide.terminals {
		if panel != nil && panel.t != nil {
			panel.t.SetColors(fg, bg)
		}
	}
}
