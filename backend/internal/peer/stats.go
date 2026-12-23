package peer

import (
	"context"
	"database/sql"
	"log/slog"
	"strconv"
	"time"

	"github.com/TomasPetrik/vpn/backend/internal/retention"
)

// SyncStats copies live WireGuard peer counters from the kernel into MySQL,
// records deltas into peer_stats_samples, and bumps handshake_count when the
// kernel last-handshake timestamp moves.
func (s *Service) SyncStats(ctx context.Context) (int, error) {
	if s.WG == nil {
		return 0, nil
	}
	stats, err := s.WG.PeerStats()
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	updated := 0
	for _, st := range stats {
		var (
			peerID         string
			prevRX, prevTX uint64
			prevHS         sql.NullTime
			handshakeCount uint64
		)
		err := s.DB.QueryRowContext(ctx, `
			SELECT id, rx_bytes, tx_bytes, last_handshake_at, handshake_count
			FROM wireguard_peers
			WHERE public_key = ? AND server_id = ?`,
			st.PublicKey, s.Cfg.ServerID,
		).Scan(&peerID, &prevRX, &prevTX, &prevHS, &handshakeCount)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return updated, err
		}

		rxDelta := deltaBytes(prevRX, st.RxBytes)
		txDelta := deltaBytes(prevTX, st.TxBytes)
		hsDelta := uint8(0)
		var hs any
		if st.HasHandshake {
			hs = st.LastHandshake
			if !prevHS.Valid || !prevHS.Time.Equal(st.LastHandshake) {
				hsDelta = 1
				handshakeCount++
			}
		} else {
			hs = nil
		}

		_, err = s.DB.ExecContext(ctx, `
			UPDATE wireguard_peers
			SET rx_bytes = ?, tx_bytes = ?,
				last_handshake_at = COALESCE(?, last_handshake_at),
				handshake_count = ?,
				stats_updated_at = ?
			WHERE id = ?`,
			st.RxBytes, st.TxBytes, hs, handshakeCount, now, peerID,
		)
		if err != nil {
			return updated, err
		}

		_, err = s.DB.ExecContext(ctx, `
			INSERT INTO peer_stats_samples
				(peer_id, sampled_at, rx_bytes, tx_bytes, rx_delta, tx_delta, handshake_delta)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			peerID, now, st.RxBytes, st.TxBytes, rxDelta, txDelta, hsDelta,
		)
		if err != nil {
			return updated, err
		}
		s.addHourlySample(ctx, peerID, now, rxDelta, txDelta, int(hsDelta))
		updated++
	}

	s.pruneStats(ctx, now)
	return updated, nil
}

// pruneStats drops samples and hourly rows older than a year, at most once an hour.
// The 15s sync used to run this delete on every tick.
func (s *Service) pruneStats(ctx context.Context, now time.Time) {
	s.pruneMu.Lock()
	if !s.lastPrune.IsZero() && now.Sub(s.lastPrune) < time.Hour {
		s.pruneMu.Unlock()
		return
	}
	s.lastPrune = now
	s.pruneMu.Unlock()

	days := 365
	if pol, err := retention.Load(ctx, s.DB); err == nil && pol.PeerStatsDays > 0 {
		days = pol.PeerStatsDays
	}
	daySQL := strconv.Itoa(days)
	_, _ = s.DB.ExecContext(ctx, `
		DELETE FROM peer_stats_samples
		WHERE sampled_at < UTC_TIMESTAMP(6) - INTERVAL `+daySQL+` DAY`)
	_, _ = s.DB.ExecContext(ctx, `
		DELETE FROM peer_stats_hourly
		WHERE hour_start < UTC_TIMESTAMP() - INTERVAL `+daySQL+` DAY`)
}

// PruneStatsNow drops old peer samples immediately (admin action).
func (s *Service) PruneStatsNow(ctx context.Context) error {
	if s.DB == nil {
		return nil
	}
	s.pruneMu.Lock()
	s.lastPrune = time.Time{}
	s.pruneMu.Unlock()
	s.pruneStats(ctx, time.Now().UTC())
	return nil
}

func deltaBytes(prev, cur uint64) uint64 {
	if cur >= prev {
		return cur - prev
	}
	// Counter reset (interface bounce) — treat current as the delta.
	return cur
}

// StartStatsLoop periodically syncs peer stats until ctx is cancelled.
func (s *Service) StartStatsLoop(ctx context.Context, log *slog.Logger, every time.Duration) {
	if every <= 0 {
		every = 15 * time.Second
	}
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				n, err := s.SyncStats(ctx)
				if err != nil {
					log.Warn("peer stats sync", "err", err)
					continue
				}
				if n > 0 {
					log.Debug("peer stats sync", "peers", n)
				}
			}
		}
	}()
}
