// Package web embeds the static build of the Angular SPA.
//
// `make web` copies web/dist/scrinium/browser into internal/web/dist before
// the Go build. Without a build, the server shows a placeholder page.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS returns the file system of the SPA.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
