package diag

import (
	"os"
	"path/filepath"

	"gode/internal/product"
)

const defaultHomeDir = "." + product.Name

// Home 返回应用数据目录；显式指定的目录优先，否则使用 ~/.gode。
func Home() string {
	if path := os.Getenv("GODE_HOME"); path != "" {
		return path
	}
	if path := os.Getenv("MINI_HOME"); path != "" {
		return path
	}
	if path, err := os.UserHomeDir(); err == nil {
		return filepath.Join(path, defaultHomeDir)
	}
	return filepath.Join(os.TempDir(), product.Name)
}
