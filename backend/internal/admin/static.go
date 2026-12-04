package admin

import (
	"embed"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
)

//go:embed static/*
var staticFS embed.FS

// StaticHandler serves brand assets (favicon, logo) under /admin/static/.
// Files published to /opt/vpn-api/admin/static win over the embedded copies.
func StaticHandler() http.Handler {
	if dir := consoleStaticDir(); dir != "" {
		return http.StripPrefix("/admin/static/", http.FileServer(http.Dir(dir)))
	}
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	return http.StripPrefix("/admin/static/", http.FileServer(http.FS(sub)))
}

func consoleStaticDir() string {
	if v := os.Getenv("ADMIN_STATIC_DIR"); v != "" {
		if st, err := os.Stat(v); err == nil && st.IsDir() {
			return v
		}
	}
	dir := filepath.Join(ConsoleDir, "static")
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return dir
	}
	return ""
}
