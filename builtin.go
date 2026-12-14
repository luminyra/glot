package glot

import (
	"embed"
	"io/fs"
)

//go:embed locales/*.json
var builtin embed.FS

// Builtin returns the translations that glot ships, in en and zh-CN: the
// reasons of github.com/luminyra/veto under keys "veto/<REASON>", and the
// canonical codes of github.com/luminyra/trans under "trans/<CODE>". Load it
// first, so that your files can replace its messages.
func Builtin() fs.FS {
	sub, err := fs.Sub(builtin, "locales")
	if err != nil {
		panic(err) // the directory is embedded
	}
	return sub
}
