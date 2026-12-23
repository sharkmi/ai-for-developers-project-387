// Package web встраивает собранный фронтенд в бинарник сервера.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

// dist хранит результат `npm run build` из каталога web.
//
//go:embed all:dist
var distFS embed.FS

// Dist возвращает файловую систему со собранным фронтендом.
func Dist() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}

// NewStaticHandler отдаёт фронтенд с SPA-фолбэком:
// для неизвестных путей возвращается index.html.
func NewStaticHandler(dist fs.FS) http.Handler {
	index, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		panic("фронтенд не собран: выполните npm install и npm run build в каталоге web")
	}
	fileServer := http.FileServer(http.FS(dist))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		if _, err := fs.Stat(dist, name); err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(index)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}
