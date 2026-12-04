package peer

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// HourlyCaughtUp reports whether every sample before the current UTC hour is
// already stored in peer_stats_hourly. covered is the exclusive end of that range.
func HourlyCaughtUp(covered, now time.Time) bool {
	if covered.IsZero() {
		return false
	}
	return !covered.UTC().Before(now.UTC().Truncate(time.Hour))
}

type hourlyState struct {
	mu    sync.Mutex
	ready bool
	err   error
}

func (s *Service) setHourlyState(ready bool, err error) {
	s.hourly.mu.Lock()
	s.hourly.ready = ready
	s.hourly.err = err
	s.hourly.mu.Unlock()
}

// HourlyReady is true once historical samples have been rolled into
// peer_stats_hourly. A non-nil error means the rollup cannot be built.
func (s *Service) HourlyReady() (bool, error) {
	s.hourly.mu.Lock()
	defer s.hourly.mu.Unlock()
	return s.hourly.ready, s.hourly.err
}

// PrepareHourlyRollup records whether history is already rolled up, then
// backfills any missing completed hours without blocking the caller.
func (s *Service) PrepareHourlyRollup(ctx context.Context, log *slog.Logger) {
	if log == nil {
		log = slog.Default()
	}
	// Repair the open hour from raw samples before the stats loop starts adding
	// to it. Completed hours are filled in the background.
	nowHour := time.Now().UTC().Truncate(time.Hour)
	if err := s.rebuildHourRange(ctx, nowHour, nowHour.Add(time.Hour)); err != nil {
		s.setHourlyState(false, err)
		log.Warn("hourly rollup status", "err", err)
		return
	}
	covered, err := s.readCoveredUntil(ctx)
	if err != nil {
		s.setHourlyState(false, err)
		log.Warn("hourly rollup status", "err", err)
		return
	}
	if HourlyCaughtUp(covered, time.Now()) {
		s.setHourlyState(true, nil)
		return
	}
	go func() {
		if err := s.catchUpHourly(ctx, log); err != nil {
			if ctx.Err() != nil {
				return
			}
			s.setHourlyState(false, err)
			log.Warn("hourly rollup backfill", "err", err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		s.setHourlyState(true, nil)
		log.Info("hourly rollup ready")
	}()
}

func (s *Service) catchUpHourly(ctx context.Context, log *slog.Logger) error {
	nowHour := time.Now().UTC().Truncate(time.Hour)
	covered, err := s.readCoveredUntil(ctx)
	if err != nil {
		return err
	}
	from := covered
	if from.IsZero() {
		minAt, err := s.minSampleAt(ctx)
		if err != nil {
			return err
		}
		if minAt.IsZero() || !minAt.Before(nowHour) {
			return s.writeCoveredUntil(ctx, nowHour)
		}
		from = minAt.UTC().Truncate(time.Hour)
	}
	if !from.Before(nowHour) {
		return nil
	}
	started := time.Now()
	log.Info("hourly rollup backfill", "from", from.Format(time.RFC3339), "until", nowHour.Format(time.RFC3339))
	for from.Before(nowHour) {
		if err := ctx.Err(); err != nil {
			return err
		}
		to := from.Add(7 * 24 * time.Hour)
		if to.After(nowHour) {
			to = nowHour
		}
		if err := s.rebuildHourRange(ctx, from, to); err != nil {
			return err
		}
		if err := s.writeCoveredUntil(ctx, to); err != nil {
			return err
		}
		log.Info("hourly rollup chunk", "until", to.Format(time.RFC3339))
		from = to
	}
	log.Info("hourly rollup backfill done", "took", time.Since(started).Round(time.Millisecond).String())
	return nil
}

func (s *Service) minSampleAt(ctx context.Context) (time.Time, error) {
	var raw sql.NullString
	err := s.DB.QueryRowContext(ctx, `
		SELECT DATE_FORMAT(MIN(sampled_at), '%Y-%m-%d %H:%i:%s')
		FROM peer_stats_samples`).Scan(&raw)
	if err != nil {
		return time.Time{}, err
	}
	if !raw.Valid || strings.TrimSpace(raw.String) == "" {
		return time.Time{}, nil
	}
	return time.ParseInLocation("2006-01-02 15:04:05", raw.String, time.UTC)
}

func (s *Service) readCoveredUntil(ctx context.Context) (time.Time, error) {
	var raw sql.NullString
	err := s.DB.QueryRowContext(ctx, `
		SELECT DATE_FORMAT(covered_until, '%Y-%m-%d %H:%i:%s')
		FROM peer_stats_rollup_state WHERE id = 1`).Scan(&raw)
	if err != nil {
		return time.Time{}, wrapHourlyErr(err)
	}
	if !raw.Valid || strings.TrimSpace(raw.String) == "" {
		return time.Time{}, nil
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", raw.String, time.UTC)
	if err != nil {
		return time.Time{}, err
	}
	return t, nil
}

func (s *Service) writeCoveredUntil(ctx context.Context, hour time.Time) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE peer_stats_rollup_state SET covered_until = ? WHERE id = 1`,
		hour.UTC().Format("2006-01-02 15:04:05"))
	return wrapHourlyErr(err)
}

func (s *Service) rebuildHourRange(ctx context.Context, from, to time.Time) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO peer_stats_hourly (
			peer_id, hour_start, rx_delta, tx_delta, handshake_delta,
			max_rx_delta, max_tx_delta, rx_samples, tx_samples
		)
		SELECT
			peer_id,
			DATE_FORMAT(sampled_at, '%Y-%m-%d %H:00:00'),
			COALESCE(SUM(rx_delta), 0),
			COALESCE(SUM(tx_delta), 0),
			COALESCE(SUM(handshake_delta), 0),
			COALESCE(MAX(rx_delta), 0),
			COALESCE(MAX(tx_delta), 0),
			COALESCE(SUM(CASE WHEN rx_delta > 0 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN tx_delta > 0 THEN 1 ELSE 0 END), 0)
		FROM peer_stats_samples
		WHERE sampled_at >= ? AND sampled_at < ?
		GROUP BY peer_id, DATE_FORMAT(sampled_at, '%Y-%m-%d %H:00:00')
		ON DUPLICATE KEY UPDATE
			rx_delta = VALUES(rx_delta),
			tx_delta = VALUES(tx_delta),
			handshake_delta = VALUES(handshake_delta),
			max_rx_delta = VALUES(max_rx_delta),
			max_tx_delta = VALUES(max_tx_delta),
			rx_samples = VALUES(rx_samples),
			tx_samples = VALUES(tx_samples)`,
		from.UTC().Format("2006-01-02 15:04:05"),
		to.UTC().Format("2006-01-02 15:04:05"),
	)
	return wrapHourlyErr(err)
}

var hourlyMissOnce sync.Once

// addHourlySample folds one 15s delta into the peer's current hour.
// A missing rollup table is logged once and ignored so stats sync keeps running
// before migrations are applied.
func (s *Service) addHourlySample(ctx context.Context, peerID string, at time.Time, rx, tx uint64, handshakes int) {
	hour := at.UTC().Truncate(time.Hour).Format("2006-01-02 15:04:05")
	rxN, txN := 0, 0
	if rx > 0 {
		rxN = 1
	}
	if tx > 0 {
		txN = 1
	}
	err := s.execHourlyUpsert(ctx, peerID, hour, rx, tx, handshakes, rxN, txN)
	if err != nil {
		err = s.execHourlyUpsert(ctx, peerID, hour, rx, tx, handshakes, rxN, txN)
	}
	if err == nil {
		return
	}
	if isMissingHourly(err) {
		hourlyMissOnce.Do(func() {
			slog.Warn("hourly usage rollup disabled", "err", err)
		})
		return
	}
	slog.Warn("hourly usage rollup", "err", err, "peer_id", peerID)
}

func (s *Service) execHourlyUpsert(ctx context.Context, peerID, hour string, rx, tx uint64, handshakes, rxN, txN int) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO peer_stats_hourly (
			peer_id, hour_start, rx_delta, tx_delta, handshake_delta,
			max_rx_delta, max_tx_delta, rx_samples, tx_samples
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) AS incoming
		ON DUPLICATE KEY UPDATE
			rx_delta = peer_stats_hourly.rx_delta + incoming.rx_delta,
			tx_delta = peer_stats_hourly.tx_delta + incoming.tx_delta,
			handshake_delta = peer_stats_hourly.handshake_delta + incoming.handshake_delta,
			max_rx_delta = GREATEST(peer_stats_hourly.max_rx_delta, incoming.max_rx_delta),
			max_tx_delta = GREATEST(peer_stats_hourly.max_tx_delta, incoming.max_tx_delta),
			rx_samples = peer_stats_hourly.rx_samples + incoming.rx_samples,
			tx_samples = peer_stats_hourly.tx_samples + incoming.tx_samples`,
		peerID, hour, rx, tx, handshakes, rx, tx, rxN, txN,
	)
	return err
}

func wrapHourlyErr(err error) error {
	if err == nil {
		return nil
	}
	if isMissingHourly(err) {
		return fmt.Errorf("usage history table is missing; run vpn-api migrate up")
	}
	return err
}

func isMissingHourly(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "doesn't exist") || strings.Contains(msg, "does not exist")
}
