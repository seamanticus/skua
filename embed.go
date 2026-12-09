// Package skua holds the files compiled into the skua binary: the built-in
// themes and message templates, used when no file of that name is found on
// disk.
package skua

import (
	"embed"
	"io/fs"
)

//go:embed themes templates
var builtin embed.FS

// Themes returns the built-in themes, one file per theme.
func Themes() fs.FS { return sub("themes") }

// Templates returns the built-in message templates.
func Templates() fs.FS { return sub("templates") }

func sub(dir string) fs.FS {
	f, err := fs.Sub(builtin, dir)
	if err != nil {
		panic("invariant: embedded directory " + dir + ": " + err.Error())
	}
	return f
}
