package app

import (
	"embed"
	"io/fs"
)

// brandassets 由 assets/icon/build_all.sh 同步生成，运行时不依赖启动目录。
//
//go:embed brandassets/app-*.png
var brandFS embed.FS

// embeddedIcon 读内嵌素材，例如 "app-style2-dark.png"。
func embeddedIcon(name string) ([]byte, bool) {
	b, err := brandFS.ReadFile("brandassets/" + name)
	if err != nil || len(b) == 0 {
		return nil, false
	}
	return b, true
}

// embeddedHas 内嵌素材是否存在。
func embeddedHas(name string) bool {
	info, err := fs.Stat(brandFS, "brandassets/"+name)
	return err == nil && !info.IsDir() && info.Size() > 0
}
