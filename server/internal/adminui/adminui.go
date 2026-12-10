package adminui

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

func Embedded() fs.FS {
	sub, _ := fs.Sub(distFS, "dist")
	return sub
}

func Handler() http.Handler {
	return NewHandler(Embedded())
}

func NewHandler(fsys fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hasIndex(fsys) {
			writeProblem(w, http.StatusServiceUnavailable, "not_ready", "control-plane UI assets were not embedded in this build")
			return
		}
		requestPath := strings.TrimPrefix(r.URL.Path, "/admin")
		if requestPath == "" {
			requestPath = "/"
		}
		cleaned := path.Clean("/" + strings.TrimPrefix(requestPath, "/"))
		name := strings.TrimPrefix(cleaned, "/")
		if name != "" && name != "." {
			if file, err := fsys.Open(name); err == nil {
				info, err := file.Stat()
				_ = file.Close()
				if err == nil && !info.IsDir() {
					fileServer := http.FileServer(http.FS(fsys))
					clone := r.Clone(r.Context())
					clone.URL.Path = "/" + name
					fileServer.ServeHTTP(w, clone)
					return
				}
			}
			if path.Ext(name) != "" {
				writeProblem(w, http.StatusNotFound, "not_found", "route not found")
				return
			}
		}
		serveIndex(w, r, fsys)
	})
}

func hasIndex(fsys fs.FS) bool {
	file, err := fsys.Open("index.html")
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}

func serveIndex(w http.ResponseWriter, r *http.Request, fsys fs.FS) {
	index, err := fs.ReadFile(fsys, "index.html")
	if err != nil {
		writeProblem(w, http.StatusServiceUnavailable, "not_ready", "control-plane UI assets were not embedded in this build")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(index)
}

func writeProblem(w http.ResponseWriter, status int, code string, detail string) {
	problem := map[string]any{
		"type":   "about:blank",
		"title":  http.StatusText(status),
		"status": status,
		"detail": detail,
		"code":   code,
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem)
}
