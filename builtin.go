package glot

import (
	"embed"
	"io/fs"
)

//go:embed locales/*.json
var builtin embed.FS

// builtinFS marks the source that [Load] reads by default.
type builtinFS struct{ fs.FS }

// Builtin returns the translations that glot ships, in en and zh-CN: the
// reasons of github.com/luminyra/veto under keys "veto/<REASON>", and the
// codes, reasons and fixed messages of github.com/luminyra/trans. [Load]
// reads them first by default, so passing Builtin to it again changes
// nothing; it is for Options.NoBuiltin and for tools that read the files.
func Builtin() fs.FS {
	sub, err := fs.Sub(builtin, "locales")
	if err != nil {
		panic(err) // the directory is embedded
	}
	return builtinFS{sub}
}
