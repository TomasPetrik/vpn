package admin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseMeminfo(t *testing.T) {
	total, avail, err := parseMeminfo("MemTotal:       8000000 kB\nMemAvailable:   2000000 kB\n")
	if err != nil {
		t.Fatal(err)
	}
	if total != 8000000*1024 || avail != 2000000*1024 {
		t.Fatalf("total=%d avail=%d", total, avail)
	}
}

func TestParseLoad(t *testing.T) {
	a, b, c, err := parseLoad("0.15 0.20 0.25 1/100 10\n")
	if err != nil || a != "0.15" || b != "0.20" || c != "0.25" {
		t.Fatalf("%s %s %s %v", a, b, c, err)
	}
}

func TestBackupLeftovers(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, n int) {
		buf := make([]byte, n)
		if err := os.WriteFile(filepath.Join(dir, name), buf, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("vpn-api", 10)
	write("vpn-api.prev", 10)
	write("vpn-api.bak.20261117", 20)
	write("vpn-api.bak.20261118", 30)
	files := deployFiles(dir)
	n, total := backupLeftovers(files)
	if n != 2 || total != 50 {
		t.Fatalf("backups n=%d bytes=%d files=%d", n, total, len(files))
	}
}
