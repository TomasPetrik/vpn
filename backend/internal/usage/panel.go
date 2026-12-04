package usage

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// panelBucket is one chart bucket already aggregated in SQL.
type panelBucket struct {
	key                  string
	rx, tx               uint64
	hs                   int64
	maxRX, maxTX         uint64
	rxSamples, txSamples int64
}

// LoadPanel aggregates one device (or the whole fleet when deviceID is empty)
// with two indexed reads: bucketed samples, then the latest sample rate.
func LoadPanel(ctx context.Context, db *sql.DB, deviceID, rangeKey string, now time.Time) (Series, Speed, []SpeedPoint, error) {
	ar := ParseRange(rangeKey, now)
	buckets, err := querySampleBuckets(ctx, db, deviceID, ar)
	if err != nil {
		return Series{}, Speed{}, nil, err
	}
	curRX, curTX, err := queryCurrentDelta(ctx, db, deviceID, ar)
	if err != nil {
		return Series{}, Speed{}, nil, err
	}
	series, speed, points := buildPanel(ar, buckets, curRX, curTX)
	return series, speed, points, nil
}

// LoadPanelHourly reads the fleet summary from peer_stats_hourly.
// deviceID is ignored; per-device pages use LoadPanel on the raw samples.
func LoadPanelHourly(ctx context.Context, db *sql.DB, rangeKey string, now time.Time) (Series, Speed, []SpeedPoint, error) {
	ar := ParseRange(rangeKey, now)
	buckets, err := queryHourlyBuckets(ctx, db, ar)
	if err != nil {
		return Series{}, Speed{}, nil, err
	}
	curRX, curTX, err := queryCurrentDelta(ctx, db, "", ar)
	if err != nil {
		return Series{}, Speed{}, nil, err
	}
	series, speed, points := buildPanel(ar, buckets, curRX, curTX)
	return series, speed, points, nil
}

func querySampleBuckets(ctx context.Context, db *sql.DB, deviceID string, ar Range) ([]panelBucket, error) {
	from := "peer_stats_samples s"
	peerFilter := ""
	args := []any{ar.Since, ar.Until}
	if deviceID != "" {
		from = "peer_stats_samples s JOIN wireguard_peers p ON p.id = s.peer_id"
		peerFilter = " AND p.device_id = ?"
		args = append(args, deviceID)
	}
	q := fmt.Sprintf(`
		SELECT CAST(%s AS CHAR),
			COALESCE(SUM(s.rx_delta),0), COALESCE(SUM(s.tx_delta),0), COALESCE(SUM(s.handshake_delta),0),
			COALESCE(MAX(s.rx_delta),0), COALESCE(MAX(s.tx_delta),0),
			COALESCE(SUM(CASE WHEN s.rx_delta > 0 THEN 1 ELSE 0 END),0),
			COALESCE(SUM(CASE WHEN s.tx_delta > 0 THEN 1 ELSE 0 END),0)
		FROM %s
		WHERE s.sampled_at >= ? AND s.sampled_at < ?%s
		GROUP BY 1
		ORDER BY 1`, sampleBucketExpr(ar), from, peerFilter)
	return scanBuckets(ctx, db, q, args...)
}

func queryHourlyBuckets(ctx context.Context, db *sql.DB, ar Range) ([]panelBucket, error) {
	q := fmt.Sprintf(`
		SELECT CAST(%s AS CHAR),
			COALESCE(SUM(h.rx_delta),0), COALESCE(SUM(h.tx_delta),0), COALESCE(SUM(h.handshake_delta),0),
			COALESCE(MAX(h.max_rx_delta),0), COALESCE(MAX(h.max_tx_delta),0),
			COALESCE(SUM(h.rx_samples),0), COALESCE(SUM(h.tx_samples),0)
		FROM peer_stats_hourly h
		WHERE h.hour_start >= ? AND h.hour_start < ?
		GROUP BY 1
		ORDER BY 1`, hourlyBucketExpr(ar))
	return scanBuckets(ctx, db, q, ar.Since, ar.Until)
}

func sampleBucketExpr(ar Range) string {
	switch {
	case ar.Hourly:
		return "DATE_FORMAT(s.sampled_at, '%Y-%m-%d %H:00:00')"
	case ar.Monthly:
		return "DATE_FORMAT(s.sampled_at, '%Y-%m-01')"
	default:
		return "DATE_FORMAT(s.sampled_at, '%Y-%m-%d')"
	}
}

func hourlyBucketExpr(ar Range) string {
	switch {
	case ar.Hourly:
		return "DATE_FORMAT(h.hour_start, '%Y-%m-%d %H:00:00')"
	case ar.Monthly:
		return "DATE_FORMAT(h.hour_start, '%Y-%m-01')"
	default:
		return "DATE_FORMAT(h.hour_start, '%Y-%m-%d')"
	}
}

func scanBuckets(ctx context.Context, db *sql.DB, q string, args ...any) ([]panelBucket, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []panelBucket
	for rows.Next() {
		var b panelBucket
		if err := rows.Scan(&b.key, &b.rx, &b.tx, &b.hs, &b.maxRX, &b.maxTX, &b.rxSamples, &b.txSamples); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func queryCurrentDelta(ctx context.Context, db *sql.DB, deviceID string, ar Range) (uint64, uint64, error) {
	var rx, tx uint64
	if deviceID != "" {
		err := db.QueryRowContext(ctx, `
			SELECT s.rx_delta, s.tx_delta
			FROM peer_stats_samples s
			JOIN wireguard_peers p ON p.id = s.peer_id
			WHERE p.device_id = ?
				AND s.sampled_at >= ? AND s.sampled_at < ?
			ORDER BY s.sampled_at DESC
			LIMIT 1`, deviceID, ar.Since, ar.Until).Scan(&rx, &tx)
		if err == sql.ErrNoRows {
			return 0, 0, nil
		}
		return rx, tx, err
	}
	err := db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(s.rx_delta),0), COALESCE(SUM(s.tx_delta),0)
		FROM peer_stats_samples s
		INNER JOIN (
			SELECT peer_id, MAX(sampled_at) AS mx
			FROM peer_stats_samples
			WHERE sampled_at >= GREATEST(?, UTC_TIMESTAMP(6) - INTERVAL 2 MINUTE)
				AND sampled_at < ?
			GROUP BY peer_id
		) last ON last.peer_id = s.peer_id AND last.mx = s.sampled_at`,
		ar.Since, ar.Until,
	).Scan(&rx, &tx)
	return rx, tx, err
}

func buildPanel(ar Range, buckets []panelBucket, curRX, curTX uint64) (Series, Speed, []SpeedPoint) {
	bucketSec := 24 * 3600.0
	switch {
	case ar.Hourly:
		bucketSec = 3600
	case ar.Monthly:
		bucketSec = 30 * 24 * 3600.0
	}
	byTransfer := map[string]Point{}
	bySpeed := map[string]SpeedPoint{}
	var totalRX, totalTX, maxRX, maxTX uint64
	var totalHS, rxSamples, txSamples int64
	for _, b := range buckets {
		totalRX += b.rx
		totalTX += b.tx
		totalHS += b.hs
		rxSamples += b.rxSamples
		txSamples += b.txSamples
		if b.maxRX > maxRX {
			maxRX = b.maxRX
		}
		if b.maxTX > maxTX {
			maxTX = b.maxTX
		}
		byTransfer[b.key] = Point{
			Date:           b.key,
			Label:          labelFor(b.key, ar),
			RxBytes:        b.rx,
			TxBytes:        b.tx,
			HandshakeDelta: b.hs,
		}
		bySpeed[b.key] = SpeedPoint{
			Date:        b.key,
			Label:       labelFor(b.key, ar),
			AvgDownMBps: bytesToMBps(b.rx, bucketSec),
			AvgUpMBps:   bytesToMBps(b.tx, bucketSec),
			MaxDownMBps: bytesToMBps(b.maxRX, sampleIntervalSec),
			MaxUpMBps:   bytesToMBps(b.maxTX, sampleIntervalSec),
		}
	}

	windowSec := ar.Until.Sub(ar.Since).Seconds()
	if windowSec < 1 {
		windowSec = 1
	}
	activeDown := float64(rxSamples) * sampleIntervalSec
	activeUp := float64(txSamples) * sampleIntervalSec
	if activeDown > windowSec {
		activeDown = windowSec
	}
	if activeUp > windowSec {
		activeUp = windowSec
	}
	speed := Speed{
		Range:               ar.Key,
		DownloadMBps:        bytesToMBps(totalRX, windowSec),
		UploadMBps:          bytesToMBps(totalTX, windowSec),
		MaxDownloadMBps:     bytesToMBps(maxRX, sampleIntervalSec),
		MaxUploadMBps:       bytesToMBps(maxTX, sampleIntervalSec),
		SampleSeconds:       windowSec,
		ActiveDownSeconds:   activeDown,
		ActiveUpSeconds:     activeUp,
		TotalRxBytes:        totalRX,
		TotalTxBytes:        totalTX,
		CurrentDownloadMBps: bytesToMBps(curRX, sampleIntervalSec),
		CurrentUploadMBps:   bytesToMBps(curTX, sampleIntervalSec),
	}
	if activeDown > 0 {
		speed.ActiveDownloadMBps = bytesToMBps(totalRX, activeDown)
	} else {
		speed.ActiveDownloadMBps = speed.DownloadMBps
	}
	if activeUp > 0 {
		speed.ActiveUploadMBps = bytesToMBps(totalTX, activeUp)
	} else {
		speed.ActiveUploadMBps = speed.UploadMBps
	}

	series := Series{
		Range:           ar.Key,
		Points:          fillBuckets(ar, byTransfer),
		TotalRxBytes:    totalRX,
		TotalTxBytes:    totalTX,
		TotalHandshakes: totalHS,
	}
	return series, speed, fillSpeedBuckets(ar, bySpeed)
}
