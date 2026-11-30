package diag

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateHomeCopiesEditorState(t *testing.T) {
	parent := t.TempDir()
	source := filepath.Join(parent, ".minicode")
	target := filepath.Join(parent, ".gode")
	if err := os.Mkdir(source, 0o700); err != nil {
		t.Fatal(err)
	}
	files := []string{"settings.json", "workspaces.json", "last-editor.json", "provider-keys.json", "last-session.json"}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(source, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(source, "lsp"), 0o700); err != nil {
		t.Fatal(err)
	}
	if copied, err := migrateHome(source, target); !copied || err != nil {
		t.Fatalf("应复制编辑器状态: copied=%v, err=%v", copied, err)
	}
	for _, name := range files {
		if data, err := os.ReadFile(filepath.Join(source, name)); err != nil || string(data) != name {
			t.Fatalf("旧文件不应变更: %s, err=%v", name, err)
		}
	}
	for _, name := range files[:3] {
		if data, err := os.ReadFile(filepath.Join(target, name)); err != nil || string(data) != name {
			t.Fatalf("未复制编辑器状态: %s, err=%v", name, err)
		}
	}
	for _, name := range append(files[3:], "lsp") {
		if _, err := os.Lstat(filepath.Join(target, name)); !os.IsNotExist(err) {
			t.Fatalf("不应复制旧会话、密钥文件或缓存: %s, err=%v", name, err)
		}
	}
	settings := filepath.Join(target, "settings.json")
	if err := os.WriteFile(settings, []byte("新设置"), 0o600); err != nil {
		t.Fatal(err)
	}
	if copied, err := migrateHome(source, target); copied || err != nil {
		t.Fatalf("已存在的新目录不应迁移: copied=%v, err=%v", copied, err)
	}
	if data, err := os.ReadFile(settings); err != nil || string(data) != "新设置" {
		t.Fatalf("新设置不应被覆盖: %v", err)
	}
}

func TestHomeOverride(t *testing.T) {
	parent := t.TempDir()
	t.Setenv("USERPROFILE", parent)
	t.Setenv("HOME", parent)
	t.Setenv("MINI_HOME", "")
	t.Setenv("GODE_HOME", "")
	if got := LogPath(); got != filepath.Join(parent, ".gode", "logs", "gode.log") {
		t.Fatalf("默认日志路径有误: %s", got)
	}
	legacy := filepath.Join(parent, "legacy")
	t.Setenv("MINI_HOME", legacy)
	if got := Home(); got != legacy {
		t.Fatalf("应兼容旧目录覆盖: %s", got)
	}
	custom := filepath.Join(parent, "custom")
	t.Setenv("GODE_HOME", custom)
	if got := Home(); got != custom {
		t.Fatalf("GODE_HOME 应优先: %s", got)
	}
}
