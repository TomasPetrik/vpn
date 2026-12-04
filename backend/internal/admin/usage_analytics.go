package admin

import (
	"context"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/TomasPetrik/vpn/backend/internal/usage"
)

// 5 GiB reference used for cap planning bars.
const usageCapBytes = 5 * 1024 * 1024 * 1024

// An hour counts toward speed only when the device actually downloaded.
// Keepalive / idle samples stay out so they cannot pull the average down.
const activeHourMinRX = 1 << 20 // 1 MiB

type usageWindowStats struct {
	RX, TX      uint64
	RXHuman     string
	TXHuman     string
	RXPctOfCap  float64
	BarWidthPct float64
	NearCap     bool
	OverCap     bool
}

type usageBar struct {
	Key, Label          string
	AvgLabel, BestLabel string
	usageWindowStats
}

type usageRangeOpt struct {
	Key, Label, Href string
	On               bool
}

const usageRangesCookie = "vpn_admin_usage_ranges"

var usageRangeCatalog = []struct{ Key, Label string }{
	{"24h", "24h"},
	{"3d", "3d"},
	{"7d", "7d"},
	{"1m", "1m"},
	{"life", "Lifetime"},
}

type deviceUsageRow struct {
	ID, Name, Platform, Country string
	LastSeen                    string
	W24h, W3d, W7d, W30d, WAll  usageWindowStats
	Bars                        []usageBar
	// Avg of each active hour's peak download (MB/s). Idle hours excluded.
	AvgDownMBps   float64
	AvgDownLabel  string
	BestDownMBps  float64
	BestDownLabel string
	AvgUpLabel    string
	ActiveHours   int
	Link          string
	Tone          string // "", "near", "over"
}

type usageAnalyticsView struct {
	Pending       bool
	Range         string
	RangeLabel    string
	ShownLabel    string
	Ranges        []usageRangeOpt
	Devices       []deviceUsageRow
	CapHuman      string
	DeviceCount   int
	ActiveDevices int
	NearCap       int
	OverCap       int
	TotalRXHuman  string
	TotalTXHuman  string
	AvgPeakLabel  string
	BestPeakLabel string
}

func (h *Handler) AnalyticsUsage(w http.ResponseWriter, r *http.Request) {
	selected := parseUsageRanges(r)
	persistUsageRanges(w, selected)
	view := usageShell(selected)
	q := url.Values{}
	q.Set("ranges", joinUsageRanges(selected))
	_ = h.Tmpl.ExecuteTemplate(w, "analytics.html", map[string]any{
		"View":        view,
		"FragmentURL": "/admin/fragment/usage?" + q.Encode(),
		"CSRF":        csrfFrom(r),
	})
}

func (h *Handler) AnalyticsUsagePanel(w http.ResponseWriter, r *http.Request) {
	selected := parseUsageRanges(r)
	view, err := h.loadUsageAnalytics(r.Context(), selected)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if view.Pending {
		writePending(w)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = h.Tmpl.ExecuteTemplate(w, "usage_panel", map[string]any{
		"View": view,
	})
}

func usageShell(selected map[string]bool) usageAnalyticsView {
	rangeKey := widestUsageRange(selected)
	return usageAnalyticsView{
		Range:      rangeKey,
		RangeLabel: usageRangeLabel(rangeKey),
		ShownLabel: usageShownLabel(selected),
		Ranges:     usageRangeOptions(selected),
		CapHuman:   humanBytes(usageCapBytes),
	}
}

// usageBounds are hour-aligned so each window is an exact set of hourly rollup rows.
// end is the start of the next UTC hour (exclusive).
func usageBounds(now time.Time) (end, since24, since3, since7, since30, sinceLife time.Time) {
	end = now.UTC().Truncate(time.Hour).Add(time.Hour)
	since24 = end.Add(-24 * time.Hour)
	since3 = end.Add(-72 * time.Hour)
	since7 = end.Add(-7 * 24 * time.Hour)
	since30 = end.Add(-30 * 24 * time.Hour)
	sinceLife = end.Add(-365 * 24 * time.Hour)
	return end, since24, since3, since7, since30, sinceLife
}

func usageScanStart(selected map[string]bool, _, since24, since3, since7, since30, sinceLife time.Time) time.Time {
	switch widestUsageRange(selected) {
	case "life":
		return sinceLife
	case "1m":
		return since30
	case "7d":
		return since7
	case "3d":
		return since3
	default:
		return since24
	}
}

func (h *Handler) loadUsageAnalytics(ctx context.Context, selected map[string]bool) (usageAnalyticsView, error) {
	rangeKey := widestUsageRange(selected)
	ready, err := h.rollupReady()
	if err != nil {
		return usageAnalyticsView{}, err
	}
	if !ready {
		return usageAnalyticsView{
			Pending:    true,
			Range:      rangeKey,
			RangeLabel: usageRangeLabel(rangeKey),
			ShownLabel: usageShownLabel(selected),
			Ranges:     usageRangeOptions(selected),
			CapHuman:   humanBytes(usageCapBytes),
		}, nil
	}

	end, since24h, since3d, since7d, since30d, sinceLife := usageBounds(time.Now())
	scanFrom := usageScanStart(selected, end, since24h, since3d, since7d, since30d, sinceLife)
	rows, err := h.DB.QueryContext(ctx, usageHourlySQL(),
		usageHourlyArgs(since24h, since3d, since7d, since30d, scanFrom, end)...,
	)
	if err != nil {
		return usageAnalyticsView{}, err
	}
	defer rows.Close()

	out := usageAnalyticsView{
		Range:      rangeKey,
		RangeLabel: usageRangeLabel(rangeKey),
		ShownLabel: usageShownLabel(selected),
		Ranges:     usageRangeOptions(selected),
		CapHuman:   humanBytes(usageCapBytes),
	}
	var totalRX, totalTX uint64
	var peakSum float64
	var peakDevices int
	var bestPeak float64

	for rows.Next() {
		var (
			id, platform, model, country, lastSeenRaw string
			rx24, tx24, rx3, tx3, rx7, tx7            uint64
			rx30, tx30, rxAll, txAll                  uint64
			p24, p3, p7, p30, pAll                    peakCols
		)
		if err := rows.Scan(
			&id, &platform, &model, &country, &lastSeenRaw,
			&rx24, &tx24, &rx3, &tx3, &rx7, &tx7, &rx30, &tx30, &rxAll, &txAll,
			&p24.sum, &p24.best, &p24.n,
			&p3.sum, &p3.best, &p3.n,
			&p7.sum, &p7.best, &p7.n,
			&p30.sum, &p30.best, &p30.n,
			&pAll.sum, &pAll.best, &pAll.n,
		); err != nil {
			return usageAnalyticsView{}, err
		}
		name := strings.TrimSpace(model)
		if name == "" {
			name = platform
		}
		if name == "" {
			name = "device"
		}
		lastSeen := "—"
		if lastSeenRaw != "" {
			if t, err := time.ParseInLocation("2006-01-02 15:04:05", lastSeenRaw, time.UTC); err == nil {
				lastSeen = compactTime(t)
			} else {
				lastSeen = lastSeenRaw
			}
		}
		w24 := makeWindowStats(rx24, tx24)
		w3 := makeWindowStats(rx3, tx3)
		w7 := makeWindowStats(rx7, tx7)
		w30 := makeWindowStats(rx30, tx30)
		wall := makeWindowStats(rxAll, txAll)
		headerWindow := selectedWindow(rangeKey, w24, w3, w7, w30, wall)
		byPeriod := map[string]hourlyPeakSpeed{
			"24h":  p24.speed(),
			"3d":   p3.speed(),
			"7d":   p7.speed(),
			"1m":   p30.speed(),
			"life": pAll.speed(),
		}
		visible := visibleUsageBars(selected, byPeriod, w24, w3, w7, w30, wall)
		sp := byPeriod[rangeKey]
		row := deviceUsageRow{
			ID:            id,
			Name:          name,
			Platform:      platform,
			Country:       country,
			LastSeen:      lastSeen,
			W24h:          w24,
			W3d:           w3,
			W7d:           w7,
			W30d:          w30,
			WAll:          wall,
			Bars:          visible,
			AvgDownMBps:   sp.AvgDown,
			AvgDownLabel:  usage.FormatMBps(sp.AvgDown),
			BestDownMBps:  sp.BestDown,
			BestDownLabel: usage.FormatMBps(sp.BestDown),
			AvgUpLabel:    usage.FormatMBps(sp.AvgUp),
			ActiveHours:   sp.Hours,
			Link:          "/admin/devices/" + id,
			Tone:          usageTone(windowsOf(visible)...),
		}
		out.Devices = append(out.Devices, row)
		totalRX += headerWindow.RX
		totalTX += headerWindow.TX
		if headerWindow.RX > 0 {
			out.ActiveDevices++
		}
		if headerWindow.NearCap {
			out.NearCap++
		}
		if headerWindow.OverCap {
			out.OverCap++
		}
		if sp.Hours > 0 {
			peakSum += sp.AvgDown
			peakDevices++
		}
		if sp.BestDown > bestPeak {
			bestPeak = sp.BestDown
		}
	}
	if err := rows.Err(); err != nil {
		return usageAnalyticsView{}, err
	}

	out.DeviceCount = len(out.Devices)
	out.TotalRXHuman = humanBytes(totalRX)
	out.TotalTXHuman = humanBytes(totalTX)
	fleetAvg := 0.0
	if peakDevices > 0 {
		fleetAvg = peakSum / float64(peakDevices)
	}
	out.AvgPeakLabel = usage.FormatMBps(math.Round(fleetAvg*100)/100) + " MB/s"
	out.BestPeakLabel = usage.FormatMBps(bestPeak) + " MB/s"
	sortDeviceUsage(out.Devices, rangeKey)
	return out, nil
}

func parseUsageRanges(r *http.Request) map[string]bool {
	raw := strings.TrimSpace(r.URL.Query().Get("ranges"))
	if raw == "" {
		if c, err := r.Cookie(usageRangesCookie); err == nil {
			raw = strings.TrimSpace(c.Value)
		}
	}
	set := map[string]bool{}
	if raw == "" {
		for _, opt := range usageRangeCatalog {
			set[opt.Key] = true
		}
		return set
	}
	for _, part := range strings.Split(raw, ",") {
		key := strings.ToLower(strings.TrimSpace(part))
		if usageRangeKnown(key) {
			set[key] = true
		}
	}
	if len(set) == 0 {
		set["7d"] = true
	}
	return set
}

func persistUsageRanges(w http.ResponseWriter, selected map[string]bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     usageRangesCookie,
		Value:    joinUsageRanges(selected),
		Path:     "/admin",
		MaxAge:   10 * 365 * 24 * 60 * 60,
		SameSite: http.SameSiteLaxMode,
		Secure:   true,
	})
}

func usageRangeKnown(key string) bool {
	for _, opt := range usageRangeCatalog {
		if opt.Key == key {
			return true
		}
	}
	return false
}

func joinUsageRanges(selected map[string]bool) string {
	parts := make([]string, 0, len(usageRangeCatalog))
	for _, opt := range usageRangeCatalog {
		if selected[opt.Key] {
			parts = append(parts, opt.Key)
		}
	}
	return strings.Join(parts, ",")
}

func usageRangeOptions(selected map[string]bool) []usageRangeOpt {
	out := make([]usageRangeOpt, 0, len(usageRangeCatalog))
	for _, opt := range usageRangeCatalog {
		on := selected[opt.Key]
		next := map[string]bool{}
		for k, v := range selected {
			if v {
				next[k] = true
			}
		}
		if on {
			if len(next) > 1 {
				delete(next, opt.Key)
			}
		} else {
			next[opt.Key] = true
		}
		q := url.Values{}
		q.Set("ranges", joinUsageRanges(next))
		out = append(out, usageRangeOpt{
			Key:   opt.Key,
			Label: opt.Label,
			On:    on,
			Href:  "/admin/analytics?" + q.Encode(),
		})
	}
	return out
}

func usageShownLabel(selected map[string]bool) string {
	parts := make([]string, 0, len(usageRangeCatalog))
	for _, opt := range usageRangeCatalog {
		if selected[opt.Key] {
			parts = append(parts, opt.Label)
		}
	}
	return strings.Join(parts, ", ")
}

func widestUsageRange(selected map[string]bool) string {
	for _, key := range []string{"life", "1m", "7d", "3d", "24h"} {
		if selected[key] {
			return key
		}
	}
	return "7d"
}

func visibleUsageBars(selected map[string]bool, byPeriod map[string]hourlyPeakSpeed, w24, w3, w7, w30, wall usageWindowStats) []usageBar {
	all := []usageBar{
		barWithSpeed("24h", "24h", w24, byPeriod),
		barWithSpeed("3d", "3d", w3, byPeriod),
		barWithSpeed("7d", "7d", w7, byPeriod),
		barWithSpeed("1m", "1m", w30, byPeriod),
		barWithSpeed("life", "life", wall, byPeriod),
	}
	out := make([]usageBar, 0, len(all))
	for _, bar := range all {
		if selected[bar.Key] {
			out = append(out, bar)
		}
	}
	return out
}

func barWithSpeed(key, label string, stats usageWindowStats, byPeriod map[string]hourlyPeakSpeed) usageBar {
	sp := byPeriod[key]
	return usageBar{
		Key:              key,
		Label:            label,
		AvgLabel:         usage.FormatMBps(sp.AvgDown),
		BestLabel:        usage.FormatMBps(sp.BestDown),
		usageWindowStats: stats,
	}
}

func windowsOf(bars []usageBar) []usageWindowStats {
	out := make([]usageWindowStats, 0, len(bars))
	for _, bar := range bars {
		out = append(out, bar.usageWindowStats)
	}
	return out
}

func usageRangeLabel(key string) string {
	switch key {
	case "24h":
		return "Last 24 hours"
	case "3d":
		return "Last 3 days"
	case "1m":
		return "Last 30 days"
	case "life":
		return "Lifetime"
	default:
		return "Last 7 days"
	}
}

func selectedWindow(key string, w24, w3, w7, w30, wall usageWindowStats) usageWindowStats {
	switch key {
	case "24h":
		return w24
	case "3d":
		return w3
	case "1m":
		return w30
	case "life":
		return wall
	default:
		return w7
	}
}

type hourlyPeakSpeed struct {
	AvgDown, BestDown, AvgUp float64
	Hours                    int
}

type peakCols struct {
	sum, best float64
	n         int64
}

func (p peakCols) speed() hourlyPeakSpeed {
	avg := 0.0
	if p.n > 0 {
		avg = math.Round((p.sum/float64(p.n))*100) / 100
	}
	return hourlyPeakSpeed{AvgDown: avg, BestDown: p.best, Hours: int(p.n)}
}

// usageHourlySQL returns one row per device. Bytes and hourly peaks come from
// peer_stats_hourly, limited to the widest selected window.
func usageHourlySQL() string {
	return `
		SELECT
			d.id,
			d.platform,
			COALESCE(d.model, ''),
			COALESCE(NULLIF(TRIM(d.last_client_country), ''), '?'),
			COALESCE(DATE_FORMAT(d.last_seen_at, '%Y-%m-%d %H:%i:%s'), ''),
			COALESCE(a.rx24, 0), COALESCE(a.tx24, 0),
			COALESCE(a.rx3, 0), COALESCE(a.tx3, 0),
			COALESCE(a.rx7, 0), COALESCE(a.tx7, 0),
			COALESCE(a.rx30, 0), COALESCE(a.tx30, 0),
			COALESCE(a.rx_all, 0), COALESCE(a.tx_all, 0),
			COALESCE(a.p24_sum, 0), COALESCE(a.p24_best, 0), COALESCE(a.p24_n, 0),
			COALESCE(a.p3_sum, 0), COALESCE(a.p3_best, 0), COALESCE(a.p3_n, 0),
			COALESCE(a.p7_sum, 0), COALESCE(a.p7_best, 0), COALESCE(a.p7_n, 0),
			COALESCE(a.p30_sum, 0), COALESCE(a.p30_best, 0), COALESCE(a.p30_n, 0),
			COALESCE(a.pall_sum, 0), COALESCE(a.pall_best, 0), COALESCE(a.pall_n, 0)
		FROM devices d
		LEFT JOIN (
			SELECT
				device_id,
				SUM(CASE WHEN hour_start >= ? THEN rx ELSE 0 END) AS rx24,
				SUM(CASE WHEN hour_start >= ? THEN tx ELSE 0 END) AS tx24,
				SUM(CASE WHEN hour_start >= ? THEN rx ELSE 0 END) AS rx3,
				SUM(CASE WHEN hour_start >= ? THEN tx ELSE 0 END) AS tx3,
				SUM(CASE WHEN hour_start >= ? THEN rx ELSE 0 END) AS rx7,
				SUM(CASE WHEN hour_start >= ? THEN tx ELSE 0 END) AS tx7,
				SUM(CASE WHEN hour_start >= ? THEN rx ELSE 0 END) AS rx30,
				SUM(CASE WHEN hour_start >= ? THEN tx ELSE 0 END) AS tx30,
				SUM(rx) AS rx_all,
				SUM(tx) AS tx_all,
				SUM(CASE WHEN hour_start >= ? AND rx >= ? THEN ROUND(peak / 15.0 / 1000000.0, 2) ELSE 0 END) AS p24_sum,
				MAX(CASE WHEN hour_start >= ? AND rx >= ? THEN ROUND(peak / 15.0 / 1000000.0, 2) ELSE 0 END) AS p24_best,
				SUM(CASE WHEN hour_start >= ? AND rx >= ? THEN 1 ELSE 0 END) AS p24_n,
				SUM(CASE WHEN hour_start >= ? AND rx >= ? THEN ROUND(peak / 15.0 / 1000000.0, 2) ELSE 0 END) AS p3_sum,
				MAX(CASE WHEN hour_start >= ? AND rx >= ? THEN ROUND(peak / 15.0 / 1000000.0, 2) ELSE 0 END) AS p3_best,
				SUM(CASE WHEN hour_start >= ? AND rx >= ? THEN 1 ELSE 0 END) AS p3_n,
				SUM(CASE WHEN hour_start >= ? AND rx >= ? THEN ROUND(peak / 15.0 / 1000000.0, 2) ELSE 0 END) AS p7_sum,
				MAX(CASE WHEN hour_start >= ? AND rx >= ? THEN ROUND(peak / 15.0 / 1000000.0, 2) ELSE 0 END) AS p7_best,
				SUM(CASE WHEN hour_start >= ? AND rx >= ? THEN 1 ELSE 0 END) AS p7_n,
				SUM(CASE WHEN hour_start >= ? AND rx >= ? THEN ROUND(peak / 15.0 / 1000000.0, 2) ELSE 0 END) AS p30_sum,
				MAX(CASE WHEN hour_start >= ? AND rx >= ? THEN ROUND(peak / 15.0 / 1000000.0, 2) ELSE 0 END) AS p30_best,
				SUM(CASE WHEN hour_start >= ? AND rx >= ? THEN 1 ELSE 0 END) AS p30_n,
				SUM(CASE WHEN rx >= ? THEN ROUND(peak / 15.0 / 1000000.0, 2) ELSE 0 END) AS pall_sum,
				MAX(CASE WHEN rx >= ? THEN ROUND(peak / 15.0 / 1000000.0, 2) ELSE 0 END) AS pall_best,
				SUM(CASE WHEN rx >= ? THEN 1 ELSE 0 END) AS pall_n
			FROM (
				SELECT p.device_id, h.hour_start,
					SUM(h.rx_delta) AS rx,
					SUM(h.tx_delta) AS tx,
					MAX(h.max_rx_delta) AS peak
				FROM peer_stats_hourly h
				JOIN wireguard_peers p ON p.id = h.peer_id
				WHERE h.hour_start >= ? AND h.hour_start < ?
				GROUP BY p.device_id, h.hour_start
			) hours
			GROUP BY device_id
		) a ON a.device_id = d.id`
}

func usageHourlyArgs(since24, since3, since7, since30, scanFrom, end time.Time) []any {
	minRX := activeHourMinRX
	args := make([]any, 0, 40)
	for _, since := range []time.Time{since24, since3, since7, since30} {
		args = append(args, since, since)
	}
	for _, since := range []time.Time{since24, since3, since7, since30} {
		args = append(args, since, minRX, since, minRX, since, minRX)
	}
	args = append(args, minRX, minRX, minRX, scanFrom, end)
	return args
}

func usageTone(windows ...usageWindowStats) string {
	over, near := false, false
	for _, w := range windows {
		if w.OverCap {
			over = true
		} else if w.NearCap {
			near = true
		}
	}
	if over {
		return "over"
	}
	if near {
		return "near"
	}
	return ""
}

func makeWindowStats(rx, tx uint64) usageWindowStats {
	pct := 0.0
	if usageCapBytes > 0 {
		pct = float64(rx) / float64(usageCapBytes) * 100
	}
	bar := pct
	if bar > 100 {
		bar = 100
	}
	return usageWindowStats{
		RX:          rx,
		TX:          tx,
		RXHuman:     humanBytes(rx),
		TXHuman:     humanBytes(tx),
		RXPctOfCap:  math.Round(pct*10) / 10,
		BarWidthPct: math.Round(bar*10) / 10,
		NearCap:     rx >= uint64(float64(usageCapBytes)*0.8),
		OverCap:     rx >= usageCapBytes,
	}
}

func sortDeviceUsage(list []deviceUsageRow, sortKey string) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		switch sortKey {
		case "24h":
			if a.W24h.RX != b.W24h.RX {
				return a.W24h.RX > b.W24h.RX
			}
		case "3d":
			if a.W3d.RX != b.W3d.RX {
				return a.W3d.RX > b.W3d.RX
			}
		case "1m":
			if a.W30d.RX != b.W30d.RX {
				return a.W30d.RX > b.W30d.RX
			}
		case "life":
			if a.WAll.RX != b.WAll.RX {
				return a.WAll.RX > b.WAll.RX
			}
		case "speed":
			if a.AvgDownMBps != b.AvgDownMBps {
				return a.AvgDownMBps > b.AvgDownMBps
			}
		default:
			if a.W7d.RX != b.W7d.RX {
				return a.W7d.RX > b.W7d.RX
			}
		}
		return a.Name < b.Name
	})
}
