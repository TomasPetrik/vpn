package admin

import (
	"strings"
	"testing"
	"time"
)

func TestUsageScanStart(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 30, 0, 0, time.UTC)
	end, since24, since3, since7, since30, sinceLife := usageBounds(now)
	if !end.Equal(time.Date(2026, 12, 4, 11, 0, 0, 0, time.UTC)) {
		t.Fatalf("end %v", end)
	}
	if !since24.Equal(end.Add(-24*time.Hour)) || !since3.Equal(end.Add(-72*time.Hour)) {
		t.Fatalf("short windows 24=%v 3=%v", since24, since3)
	}
	if !since7.Equal(end.Add(-7*24*time.Hour)) || !since30.Equal(end.Add(-30*24*time.Hour)) {
		t.Fatalf("long windows 7=%v 30=%v", since7, since30)
	}
	all := map[string]bool{"24h": true, "3d": true, "7d": true, "1m": true, "life": true}
	if got := usageScanStart(all, end, since24, since3, since7, since30, sinceLife); !got.Equal(sinceLife) {
		t.Fatalf("lifetime scan %v", got)
	}
	month := map[string]bool{"24h": true, "1m": true}
	if got := usageScanStart(month, end, since24, since3, since7, since30, sinceLife); !got.Equal(since30) {
		t.Fatalf("month scan %v", got)
	}
	day := map[string]bool{"24h": true}
	if got := usageScanStart(day, end, since24, since3, since7, since30, sinceLife); !got.Equal(since24) {
		t.Fatalf("day scan %v", got)
	}
}

func TestUsageHourlyArgCount(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	end, since24, since3, since7, since30, sinceLife := usageBounds(now)
	args := usageHourlyArgs(since24, since3, since7, since30, sinceLife, end)
	// The country fallback is the literal '?' and is not a placeholder.
	q := strings.ReplaceAll(usageHourlySQL(), "'?'", "")
	if got := strings.Count(q, "?"); got != len(args) {
		t.Fatalf("placeholders %d args %d", got, len(args))
	}
	if len(args) != 37 {
		t.Fatalf("args %d", len(args))
	}
	if args[len(args)-2] != sinceLife || args[len(args)-1] != end {
		t.Fatalf("scan bounds %+v %+v", args[len(args)-2], args[len(args)-1])
	}
}
