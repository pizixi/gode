package diag

import (
	"os"
	"path/filepath"
	"time"

	"gode/internal/product"
)

const defaultHomeDir = "." + product.Name

func homeOverride() string {
	if path := os.Getenv("GODE_HOME"); path != "" {
		return path
	}
	return os.Getenv("MINI_HOME")
}

// Home 返回应用数据目录；显式指定的目录优先，否则使用 ~/.gode。
func Home() string {
	if path := homeOverride(); path != "" {
		return path
	}
	if path, err := os.UserHomeDir(); err == nil {
		return filepath.Join(path, defaultHomeDir)
	}
	return filepath.Join(os.TempDir(), product.Name)
}

// MigrateHome 首次启动时尝试复制旧版编辑器状态。若执行了迁移或出错，返回旧目录供启动通知使用。
func MigrateHome() (string, error) {
	if homeOverride() != "" {
		return "", nil
	}
	parent, err := os.UserHomeDir()
	if err != nil {
		return "", nil
	}
	legacy := filepath.Join(parent, ".minicode")
	migrated, err := migrateHome(legacy, filepath.Join(parent, defaultHomeDir))
	if migrated || err != nil {
		return legacy, err
	}
	return "", nil
}

func migrateHome(source, target string) (bool, error) {
	defer SpanSlow("diag", "迁移旧版数据", 150*time.Millisecond)()
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		return false, err
	}
	info, err := os.Lstat(source)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, nil
	}
	stage, err := os.MkdirTemp(filepath.Dir(target), ".gode-migrate-")
	if err != nil {
		return false, err
	}
	files := [...]string{"settings.json", "workspaces.json", "last-editor.json", "dev-mode", "locale", "window-state.json"}
	defer func() {
		for _, name := range files {
			_ = os.Remove(filepath.Join(stage, name))
		}
		_ = os.Remove(stage)
	}()
	copied := false
	for _, name := range files {
		path := filepath.Join(source, name)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return false, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return false, err
		}
		if err := os.WriteFile(filepath.Join(stage, name), data, 0o600); err != nil {
			return false, err
		}
		copied = true
	}
	if !copied {
		return false, nil
	}
	if err := os.Rename(stage, target); err != nil {
		if _, statErr := os.Lstat(target); statErr == nil {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
