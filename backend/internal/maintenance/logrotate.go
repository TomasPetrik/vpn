package maintenance

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
)

var rotateLine = regexp.MustCompile(`(?m)^(\s*)rotate\s+\d+\s*$`)

// ReadLogrotateDays returns the rotate count from a logrotate snippet, or 0 if missing.
func ReadLogrotateDays(path string) (int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	re := regexp.MustCompile(`(?m)^\s*rotate\s+(\d+)\s*$`)
	m := re.FindSubmatch(b)
	if len(m) < 2 {
		return 0, nil
	}
	n, err := strconv.Atoi(string(m[1]))
	if err != nil {
		return 0, err
	}
	return n, nil
}

// SetLogrotateDays rewrites rotate N in place. The file must already exist.
func SetLogrotateDays(path string, days int) error {
	if days < 1 || days > 365 {
		return fmt.Errorf("rotate days out of range")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !rotateLine.Match(b) {
		return fmt.Errorf("%s: no rotate line found", path)
	}
	out := rotateLine.ReplaceAll(b, []byte(fmt.Sprintf("${1}rotate %d", days)))
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return err
	}
	return nil
}

// SyncAccessLogRotation sets rotate in common web server logrotate configs on this host.
func SyncAccessLogRotation(days int) ([]string, error) {
	paths := []string{
		"/etc/logrotate.d/apache2",
		"/etc/logrotate.d/nginx",
	}
	var updated []string
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if err := SetLogrotateDays(path, days); err != nil {
			return updated, fmt.Errorf("%s: %w", path, err)
		}
		updated = append(updated, path)
	}
	if len(updated) == 0 {
		return nil, fmt.Errorf("no logrotate config found to update")
	}
	return updated, nil
}