package admin

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLiveTemplatesReloadDisk(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ping.html")
	if err := os.WriteFile(path, []byte(`{{define "ping"}}one{{end}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	lt, err := OpenTemplates(dir)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := lt.ExecuteTemplate(&buf, "ping", nil); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "one" {
		t.Fatalf("got %q", buf.String())
	}

	if err := os.WriteFile(path, []byte(`{{define "ping"}}two{{end}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := lt.ExecuteTemplate(&buf, "ping", nil); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "two" {
		t.Fatalf("reload got %q", buf.String())
	}
}
