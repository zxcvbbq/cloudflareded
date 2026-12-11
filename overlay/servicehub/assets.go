package servicehub

import (
	"embed"
	"html/template"
	"net/http"
	"strings"
)

//go:embed assets
var assetsFS embed.FS

type pageData struct {
	BasePath    string
	CSRF        string
	TokenHeader string
}

// assetSources returns asset file contents (test helper).
func assetSources() map[string]string {
	out := map[string]string{}
	entries, err := assetsFS.ReadDir("assets")
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := assetsFS.ReadFile("assets/" + e.Name())
		if err != nil {
			continue
		}
		out[e.Name()] = string(b)
	}
	return out
}

func serveAsset(w http.ResponseWriter, name string) {
	b, err := assetsFS.ReadFile("assets/" + name)
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", assetContentType(name))
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}

func assetContentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".js"):
		return "application/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".html"):
		return "text/html; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

var (
	pageLogin  = template.Must(template.ParseFS(assetsFS, "assets/login.html"))
	pageDash   = template.Must(template.ParseFS(assetsFS, "assets/dashboard.html"))
	pageFiles  = template.Must(template.ParseFS(assetsFS, "assets/files.html"))
	pageExec   = template.Must(template.ParseFS(assetsFS, "assets/exec.html"))
)

func renderPage(w http.ResponseWriter, tmpl *template.Template, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	tmpl.Execute(w, data)
}
