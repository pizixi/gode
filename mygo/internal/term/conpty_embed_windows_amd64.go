//go:build gode_conpty

package term

import "embed"

//go:embed conpty/amd64/conpty.dll conpty/amd64/OpenConsole.exe conpty/amd64/LICENSE.txt conpty/amd64/version.txt
var conPTYAssets embed.FS
