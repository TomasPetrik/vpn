package maintenance

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetAndReadLogrotateDays(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "apache2")
	orig := "/var/log/apache2/*.log {\n\tdaily\n\trotate 14\n\tcompress\n}\n"
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetLogrotateDays(path, 30); err != nil {
		t.Fatal(err)
	}
	n, err := ReadLogrotateDays(path)
	if err != nil || n != 30 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}