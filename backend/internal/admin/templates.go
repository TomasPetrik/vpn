package admin

import (
	"embed"
	"html/template"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

//go:embed templates/*.html
var templatesFS embed.FS

// ConsoleDir is where deploy/console.sh publishes the admin UI.
// When this directory exists, vpn-api reads it on each request, so an HTML
// change does not need a process restart. The embedded copies are the fallback.
const ConsoleDir = "/opt/vpn-api/admin"

func LoadTemplates() (*template.Template, error) {
	return template.ParseFS(templatesFS, "templates/*.html")
}

// LiveTemplates serves the embedded admin UI, or the on-disk copy when present.
// Disk files are re-read after they change, so console deploys do not restart vpn-api.
type LiveTemplates struct {
	dir   string
	mu    sync.Mutex
	tmpl  *template.Template
	stamp time.Time
}

func OpenTemplates(dir string) (*LiveTemplates, error) {
	if dir == "" {
		dir = defaultConsoleTemplates()
	}
	lt := &LiveTemplates{}
	if dir != "" {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			lt.dir = dir
		}
	}
	if _, err := lt.current(); err != nil {
		return nil, err
	}
	return lt, nil
}

func (l *LiveTemplates) ExecuteTemplate(w io.Writer, name string, data any) error {
	tmpl, err := l.current()
	if err != nil {
		return err
	}
	return tmpl.ExecuteTemplate(w, name, data)
}

func (l *LiveTemplates) current() (*template.Template, error) {
	if l.dir == "" {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.tmpl == nil {
			t, err := LoadTemplates()
			if err != nil {
				return nil, err
			}
			l.tmpl = t
		}
		return l.tmpl, nil
	}

	stamp, err := newestHTML(l.dir)
	if err != nil {
		return l.fallback(err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.tmpl != nil && !stamp.After(l.stamp) {
		return l.tmpl, nil
	}
	t, err := template.ParseGlob(filepath.Join(l.dir, "*.html"))
	if err != nil {
		slog.Error("admin templates", "dir", l.dir, "err", err)
		if l.tmpl != nil {
			return l.tmpl, nil
		}
		return l.fallbackLocked(err)
	}
	l.tmpl = t
	l.stamp = stamp
	return l.tmpl, nil
}

func (l *LiveTemplates) fallback(reason error) (*template.Template, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.fallbackLocked(reason)
}

func (l *LiveTemplates) fallbackLocked(reason error) (*template.Template, error) {
	slog.Error("admin templates", "dir", l.dir, "err", reason)
	if l.tmpl != nil {
		return l.tmpl, nil
	}
	t, err := LoadTemplates()
	if err != nil {
		return nil, err
	}
	if l.dir == "" {
		l.tmpl = t
	}
	return t, nil
}

func newestHTML(dir string) (time.Time, error) {
	matches, err := filepath.Glob(filepath.Join(dir, "*.html"))
	if err != nil {
		return time.Time{}, err
	}
	var newest time.Time
	for _, name := range matches {
		st, err := os.Stat(name)
		if err != nil {
			return time.Time{}, err
		}
		if st.ModTime().After(newest) {
			newest = st.ModTime()
		}
	}
	if newest.IsZero() {
		return time.Time{}, os.ErrNotExist
	}
	return newest, nil
}

func defaultConsoleTemplates() string {
	if v := os.Getenv("ADMIN_TEMPLATE_DIR"); v != "" {
		return v
	}
	dir := filepath.Join(ConsoleDir, "templates")
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return dir
	}
	return ""
}
