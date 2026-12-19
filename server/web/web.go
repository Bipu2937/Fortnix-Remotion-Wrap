// Package web holds the browser app, embedded into the server binary.
package web

import (
	"embed"
	"io/fs"
	"mime"
)

// Some systems (Termux among them) have no mime.types file listing WebM.
func init() { _ = mime.AddExtensionType(".webm", "video/webm") }

//go:embed static
var files embed.FS

// FS is the web app's root folder.
func FS() fs.FS {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	return sub
}
