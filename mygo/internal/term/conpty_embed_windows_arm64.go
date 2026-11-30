//go:build gode_conpty

package term

import "embed"

//go:embed conpty/arm64/conpty.dll conpty/arm64/OpenConsole.exe conpty/arm64/LICENSE.txt conpty/arm64/version.txt
var conPTYAssets embed.FS
