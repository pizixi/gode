//go:build !gode_conpty || (!amd64 && !arm64)

package term

import "embed"

var conPTYAssets embed.FS
