package admin

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/TomasPetrik/vpn/backend/internal/retention"
)

type serviceTable struct {
	Name      string
	Rows      int64
	Bytes     uint64
	Size      string
	Oldest    string
	Newest    string
	Daily     string
	Year      string
	Note      string
	Important bool
}

type serviceFile struct {
	Name  string
	Bytes uint64
	Size  string
	Note  string
}

type serviceCheckView struct {
	DiskUsed  string
	DiskTotal string
	DiskFree  string
	DiskPct   float64
	DiskTone  string
	MemUsed   string
	MemTotal  string
	MemAvail  string
	MemPct    float64
	Load1     string
	Load5     string
	Load15    string
	Tables    []serviceTable
	Files     []serviceFile
	Notes     []string
}

func (h *Handler) loadServiceCheck() serviceCheckView {
	v := serviceCheckView{
		Load1: "—", Load5: "—", Load15: "—",
		DiskTone: "",
	}
	if total, free, err := diskUsage("/"); err == nil && total > 0 {
		used := total - free
		v.DiskTotal = humanBytes(total)
		v.DiskFree = humanBytes(free)
		v.DiskUsed = humanBytes(used)
		v.DiskPct = float64(used) / float64(total) * 100
		if v.DiskPct >= 90 {
			v.DiskTone = "over"
		} else if v.DiskPct >= 75 {
			v.DiskTone = "near"
		}
	} else {
		v.Notes = append(v.Notes, "Disk usage is not readable from this process.")
	}

	if total, avail, err := memInfo(); err == nil && total > 0 {
		used := total - avail
		v.MemTotal = humanBytes(total)
		v.MemAvail = humanBytes(avail)
		v.MemUsed = humanBytes(used)
		v.MemPct = float64(used) / float64(total) * 100
	}
	if a, b, c, err := loadAvg(); err == nil {
		v.Load1, v.Load5, v.Load15 = a, b, c
	}

	tables, err := h.serviceTables()
	if err != nil {
		v.Notes = append(v.Notes, "Database sizes could not be read.")
	} else {
		v.Tables = tables
	}
	v.Files = deployFiles("/opt/vpn-api")
	if n, bytes := backupLeftovers(v.Files); n > 0 {
		v.Notes = append(v.Notes, strconv.Itoa(n)+" old vpn-api.bak copies use "+humanBytes(bytes)+". The next server deploy deletes them and keeps only the live binary and one rollback.")
	}
	pol, _ := retention.Load(context.Background(), h.DB)
	if pol.ClientIPDays == 0 {
		pol = retention.DefaultPolicy()
	}
	v.Notes = append(v.Notes, fmt.Sprintf(
		"Automated retention (editable under Maintenance): client IP cleared after %d days; diagnostics after %d days; inactive devices after %d months; peer samples after %d days (daily job). Access logs: policy %d days — apply logrotate sync from Maintenance if the host differs. MySQL binary logs expire after 30 days.",
		pol.ClientIPDays, pol.DiagnosticsDays, pol.InactiveDeviceMonths, pol.PeerStatsDays, pol.AccessLogRotateDays,
	))
	v.Notes = append(v.Notes, "Open Maintenance for retention settings, access log downloads, and purge actions.")
	return v
}

func diskUsage(path string) (total, free uint64, err error) {
	var st unix.Statfs_t
	if err = unix.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	bsize := uint64(st.Bsize)
	if bsize == 0 {
		bsize = 1
	}
	return st.Blocks * bsize, st.Bavail * bsize, nil
}

func memInfo() (total, avail uint64, err error) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0, err
	}
	return parseMeminfo(string(b))
}

func parseMeminfo(s string) (total, avail uint64, err error) {
	for _, line := range strings.Split(s, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		n, convErr := strconv.ParseUint(fields[1], 10, 64)
		if convErr != nil {
			continue
		}
		bytes := n * 1024
		switch strings.TrimSuffix(fields[0], ":") {
		case "MemTotal":
			total = bytes
		case "MemAvailable":
			avail = bytes
		}
	}
	if total == 0 {
		return 0, 0, os.ErrNotExist
	}
	return total, avail, nil
}

func loadAvg() (string, string, string, error) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return "", "", "", err
	}
	return parseLoad(string(b))
}

func parseLoad(s string) (string, string, string, error) {
	fields := strings.Fields(s)
	if len(fields) < 3 {
		return "", "", "", os.ErrInvalid
	}
	return fields[0], fields[1], fields[2], nil
}

func (h *Handler) serviceTables() ([]serviceTable, error) {
	rows, err := h.DB.Query(`
		SELECT table_name,
			IFNULL(table_rows, 0),
			IFNULL(data_length, 0) + IFNULL(index_length, 0)
		FROM information_schema.tables
		WHERE table_schema = DATABASE()
		ORDER BY (IFNULL(data_length, 0) + IFNULL(index_length, 0)) DESC, table_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []serviceTable
	for rows.Next() {
		var t serviceTable
		if err := rows.Scan(&t.Name, &t.Rows, &t.Bytes); err != nil {
			return nil, err
		}
		t.Size = humanBytes(t.Bytes)
		t.Oldest, t.Newest = "—", "—"
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	h.fillSampleSpan(out)
	return out, nil
}

func (h *Handler) fillSampleSpan(tables []serviceTable) {
	for i := range tables {
		switch tables[i].Name {
		case "peer_stats_samples":
			h.fillSpan(&tables[i], "peer_stats_samples", "sampled_at", "Grows with every 15s sample. Rows older than the peer stats retention policy are deleted.")
		case "peer_stats_hourly":
			h.fillSpan(&tables[i], "peer_stats_hourly", "hour_start", "One row per device per hour. This is what Usage and Status read.")
		}
	}
}

func (h *Handler) fillSpan(t *serviceTable, table, column, note string) {
	var oldest, newest sql.NullTime
	q := "SELECT MIN(" + column + "), MAX(" + column + ") FROM " + table
	if err := h.DB.QueryRow(q).Scan(&oldest, &newest); err != nil {
		return
	}
	t.Important = true
	t.Note = note
	if oldest.Valid {
		t.Oldest = oldest.Time.UTC().Format("2006-01-02")
	}
	if newest.Valid {
		t.Newest = newest.Time.UTC().Format("2006-01-02 15:04")
	}
	if oldest.Valid && newest.Valid && t.Bytes > 0 {
		days := newest.Time.Sub(oldest.Time).Hours() / 24
		if days >= 1 {
			perDay := float64(t.Bytes) / days
			t.Daily = humanBytes(uint64(perDay)) + "/day"
			t.Year = humanBytes(uint64(perDay * 365))
		}
	}
}

func deployFiles(dir string) []serviceFile {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []serviceFile{{Name: dir, Size: "—", Note: "not readable"}}
	}
	var out []serviceFile
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		name := e.Name()
		size := uint64(info.Size())
		item := serviceFile{Name: name, Bytes: size, Size: humanBytes(size)}
		switch {
		case name == "vpn-api":
			item.Note = "running binary"
		case name == "vpn-api.prev":
			item.Note = "rollback copy"
		case name == "vpn-api.new":
			item.Note = "upload leftover, removed after a successful deploy"
		case strings.HasPrefix(name, "vpn-api.bak."):
			item.Note = "old deploy copy, safe to delete"
		default:
			item.Note = info.ModTime().UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	admin := filepath.Join(dir, "admin")
	if n, bytes := dirSize(admin); n > 0 {
		out = append(out, serviceFile{
			Name:  "admin/",
			Bytes: bytes,
			Size:  humanBytes(bytes),
			Note:  "console files, " + strconv.Itoa(n) + " files",
		})
	}
	return out
}

func backupLeftovers(files []serviceFile) (int, uint64) {
	var n int
	var total uint64
	for _, f := range files {
		if strings.HasPrefix(f.Name, "vpn-api.bak.") {
			n++
			total += f.Bytes
		}
	}
	return n, total
}

func dirSize(dir string) (files int, bytes uint64) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return 0, 0
	}
	var walk func(string)
	walk = func(path string) {
		list, err := os.ReadDir(path)
		if err != nil {
			return
		}
		for _, e := range list {
			p := filepath.Join(path, e.Name())
			if e.IsDir() {
				walk(p)
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			files++
			bytes += uint64(info.Size())
		}
	}
	walk(dir)
	return files, bytes
}
