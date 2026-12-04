package admin

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminTemplatesParse(t *testing.T) {
	tmpl, err := LoadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"dashboard.html", "dashboard_panel", "analytics.html", "usage_panel", "usage_range_tabs"} {
		if tmpl.Lookup(name) == nil {
			t.Fatalf("missing template %s", name)
		}
	}
	var buf bytes.Buffer
	view := usageShell(map[string]bool{"7d": true})
	if err := tmpl.ExecuteTemplate(&buf, "analytics.html", map[string]any{
		"View": view, "FragmentURL": "/admin/fragment/usage?ranges=7d",
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `id="usage-panel"`) || !strings.Contains(buf.String(), "Loading usage") {
		t.Fatal("usage shell missing lazy panel")
	}
	buf.Reset()
	if err := tmpl.ExecuteTemplate(&buf, "dashboard.html", map[string]any{
		"Users": 2, "Devices": 3, "RangeKey": "7d", "Ranges": statusRanges(),
		"FragmentURL": "/admin/fragment/status?range=7d",
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `id="status-panel"`) || !strings.Contains(buf.String(), "3 devices") {
		t.Fatal("status shell missing lazy panel")
	}
	buf.Reset()
	if err := tmpl.ExecuteTemplate(&buf, "usage_panel", map[string]any{"View": view}); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := tmpl.ExecuteTemplate(&buf, "dashboard_panel", map[string]any{
		"Users": 2, "Devices": 3, "Analytics": analyticsView{RangeKey: "7d", Ranges: statusRanges()},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestStaticHandler(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle("GET /admin/static/", StaticHandler())
	srv := httptest.NewServer(mux)
	defer srv.Close()
	for _, path := range []string{
		"/admin/static/logo-64.png",
		"/admin/static/favicon.ico",
		"/admin/static/favicon-32.png",
		"/admin/static/apple-touch-icon.png",
	} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || len(b) < 10 {
			t.Fatalf("%s: status=%d len=%d", path, resp.StatusCode, len(b))
		}
	}
}
