package app

import "testing"

func TestResolveSetTabID(t *testing.T) {
	cases := map[string]string{
		"perm":        "appearance",
		"intel":       "lsp",
		"appearance":  "appearance",
		"bogus":       "appearance",
		"":            "appearance",
		"prompts":     "appearance",
		"diagnostics": "perf",
		"perf":        "perf",
	}
	for in, want := range cases {
		if got := resolveSetTabID(in); got != want {
			t.Fatalf("resolveSetTabID(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestOpenSettingsResolvesAlias(t *testing.T) {
	a, _, _ := settingsApp(t, "appearance")
	a.openSettings("intel")
	if a.setTab != "lsp" {
		t.Fatalf("openSettings(intel) 应落到 lsp，得到 %q", a.setTab)
	}
}
