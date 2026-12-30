package httpapi

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// placeholder is shown when the SPA was not built; it is user-facing text,
// hence in Italian.
const placeholder = `<!doctype html><html lang="it"><meta charset="utf-8"><title>Scrinium</title>
<body><h1>Scrinium</h1><p>Interfaccia non compilata: eseguire <code>make web</code>.</p></body></html>`

// spaHandler serves the static files and falls back to index.html for the
// client-side routes.
func spaHandler(static fs.FS) http.Handler {
	if static == nil {
		return http.HandlerFunc(servePlaceholder)
	}
	if _, err := fs.Stat(static, "index.html"); err != nil {
		return http.HandlerFunc(servePlaceholder)
	}
	files := http.FileServerFS(static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(static, p); err != nil {
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			files.ServeHTTP(w, r2)
			return
		}
		files.ServeHTTP(w, r)
	})
}

func servePlaceholder(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(placeholder))
}
