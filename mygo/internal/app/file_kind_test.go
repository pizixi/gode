package app

import "testing"

func TestFileKindOf(t *testing.T) {
	cases := map[string]string{"app.js": "JS", "A.TSX": "TSX", "main.go": "GO", "README.md": "MD", "x.py": "PY"}
	for name, want := range cases {
		kind, ok := fileKindOf(name)
		if !ok || kind.label != want {
			t.Errorf("%s 应为 %s，得 %q (ok=%v)", name, want, kind.label, ok)
		}
	}
	for _, name := range []string{"Makefile", ".gitignore", "a.unknownext", "noext."} {
		if _, ok := fileKindOf(name); ok {
			t.Errorf("%s 不该有徽标", name)
		}
	}
}
