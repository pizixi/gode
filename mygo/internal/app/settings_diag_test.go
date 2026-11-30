package app

import (
	"path/filepath"
	"testing"

	"gode/internal/diag"
	"gode/internal/prefs"
)

func TestApplyDiagPrefsLogLevel(t *testing.T) {
	store := prefs.Open(filepath.Join(t.TempDir(), "p.json"))
	store.Set(pPrivacyLvl, 0)
	app := New(Options{Prefs: store})
	app.ApplyDiagPrefs()
	if diag.CurrentLevel() != diag.LevelError {
		t.Fatalf("日志级别应为 error，实际 %v", diag.CurrentLevel())
	}
}
