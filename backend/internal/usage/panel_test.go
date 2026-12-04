package usage

import (
	"testing"
	"time"
)

func TestBuildPanelSumsBuckets(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 30, 0, 0, time.UTC)
	ar := ParseRange("24h", now)
	first := ar.Since.Format("2006-01-02 15:04:05")
	second := ar.Since.Add(time.Hour).Format("2006-01-02 15:04:05")
	series, speed, points := buildPanel(ar, []panelBucket{
		{key: first, rx: 15_000_000, tx: 1_500_000, hs: 2, maxRX: 1_500_000, maxTX: 150_000, rxSamples: 2, txSamples: 1},
		{key: second, rx: 15_000_000, tx: 0, hs: 1, maxRX: 3_000_000, maxTX: 0, rxSamples: 1, txSamples: 0},
	}, 1000, 100)

	if series.TotalRxBytes != 30_000_000 || series.TotalTxBytes != 1_500_000 || series.TotalHandshakes != 3 {
		t.Fatalf("totals rx=%d tx=%d hs=%d", series.TotalRxBytes, series.TotalTxBytes, series.TotalHandshakes)
	}
	if len(series.Points) != 24 || len(points) != 24 {
		t.Fatalf("points series=%d speed=%d", len(series.Points), len(points))
	}
	if speed.MaxDownloadMBps != bytesToMBps(3_000_000, sampleIntervalSec) {
		t.Fatalf("max down %v", speed.MaxDownloadMBps)
	}
	if speed.CurrentDownloadMBps != bytesToMBps(1000, sampleIntervalSec) {
		t.Fatalf("current %v", speed.CurrentDownloadMBps)
	}
	// 3 active samples × 15s. 30_000_000 bytes / 45s / 1e6 = 0.67 MB/s.
	if speed.ActiveDownSeconds != 45 {
		t.Fatalf("active seconds %v", speed.ActiveDownSeconds)
	}
	if speed.ActiveDownloadMBps != 0.67 {
		t.Fatalf("active down %v", speed.ActiveDownloadMBps)
	}
	if series.Points[0].RxBytes != 15_000_000 {
		t.Fatalf("first bucket %+v", series.Points[0])
	}
}
