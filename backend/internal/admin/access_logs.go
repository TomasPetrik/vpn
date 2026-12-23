package admin

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var accessLogDir = "/var/log/apache2"

var accessLogNameRe = regexp.MustCompile(`^radarcut-(access|error)\.log(\.[0-9]+)?(\.gz)?$`)

type accessLogFile struct {
	Name    string
	Bytes   uint64
	Size    string
	ModTime string
	Group   string
}

func listAccessLogFiles() []accessLogFile {
	patterns := []struct {
		group string
		glob  string
	}{
		{"VPN API access", filepath.Join(accessLogDir, "radarcut-access.log*")},
		{"VPN API error", filepath.Join(accessLogDir, "radarcut-error.log*")},
	}
	byName := map[string]accessLogFile{}
	for _, p := range patterns {
		matches, err := filepath.Glob(p.glob)
		if err != nil {
			continue
		}
		for _, path := range matches {
			info, err := os.Stat(path)
			if err != nil || info.IsDir() {
				continue
			}
			name := filepath.Base(path)
			if !accessLogNameRe.MatchString(name) {
				continue
			}
			byName[name] = accessLogFile{
				Name:    name,
				Bytes:   uint64(info.Size()),
				Size:    humanBytes(uint64(info.Size())),
				ModTime: info.ModTime().UTC().Format("2006-01-02 15:04 UTC"),
				Group:   p.group,
			}
		}
	}
	out := make([]accessLogFile, 0, len(byName))
	for _, f := range byName {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		if out[i].Name == "radarcut-access.log" || out[i].Name == "radarcut-error.log" {
			return true
		}
		if out[j].Name == "radarcut-access.log" || out[j].Name == "radarcut-error.log" {
			return false
		}
		return out[i].Name > out[j].Name
	})
	return out
}

func resolveAccessLogDownload(name string) (string, error) {
	name = strings.TrimSpace(name)
	if !accessLogNameRe.MatchString(name) {
		return "", os.ErrInvalid
	}
	path := filepath.Join(accessLogDir, name)
	path = filepath.Clean(path)
	if !strings.HasPrefix(path, filepath.Clean(accessLogDir)+string(os.PathSeparator)) {
		return "", os.ErrInvalid
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", os.ErrInvalid
	}
	return path, nil
}

func accessLogTotalBytes(files []accessLogFile) uint64 {
	var n uint64
	for _, f := range files {
		n += f.Bytes
	}
	return n
}

func newestLogMod(files []accessLogFile) string {
	var newest time.Time
	for _, f := range files {
		t, err := time.Parse("2006-01-02 15:04 UTC", f.ModTime)
		if err == nil && t.After(newest) {
			newest = t
		}
	}
	if newest.IsZero() {
		return "—"
	}
	return newest.UTC().Format("2006-01-02 15:04 UTC")
}