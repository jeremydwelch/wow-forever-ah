package httpapi

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Web serves the built site. The site picks its screen from the address, so
// every address that isn't a file gets index.html.
func Web(files fs.FS) http.Handler {
	server := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(files, name); err != nil || info.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				http.NotFound(w, r) // a file from an older version, not a screen
				return
			}
			name = "index.html"
		}
		if strings.HasPrefix(name, "assets/") {
			// Their names change with their contents.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if name == "index.html" {
			http.ServeFileFS(w, r, files, name)
			return
		}
		server.ServeHTTP(w, r)
	})
}
