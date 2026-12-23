package maintenance

import (
	"context"
	"database/sql"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/TomasPetrik/vpn/backend/internal/retention"
	wgpkg "github.com/TomasPetrik/vpn/backend/internal/wg"
)

// Legacy defaults for callers that do not load policy from the database.
const (
	ClientIPRetentionDays      = 30
	InactiveDeviceRetentionMon = 12
)

// RetentionResult counts rows affected by a purge run (apply=true) or eligible rows (dry-run).
type RetentionResult struct {
	StaleIPDevices      int64
	DiagnosticsDeleted  int64
	AdminSessionsDeleted int64
	InactiveDevices     int64
	OrphanUsersDeleted  int64
	WGPeersRemoved      int
}

// PurgeRetention enforces IP and device-record retention. When apply is false, only counts are logged.
func PurgeRetention(ctx context.Context, db *sql.DB, wg wgpkg.Driver, log *slog.Logger, apply bool, pol retention.Policy) (RetentionResult, error) {
	var out RetentionResult
	if db == nil {
		return out, nil
	}
	if pol.ClientIPDays == 0 {
		pol = retention.DefaultPolicy()
	}

	ipCutoff := `UTC_TIMESTAMP(6) - INTERVAL ` + strconv.Itoa(pol.ClientIPDays) + ` DAY`
	diagCutoff := `UTC_TIMESTAMP(6) - INTERVAL ` + strconv.Itoa(pol.DiagnosticsDays) + ` DAY`
	deviceCutoff := `UTC_TIMESTAMP(6) - INTERVAL ` + strconv.Itoa(pol.InactiveDeviceMonths) + ` MONTH`

	n, err := countWhere(ctx, db, `
		SELECT COUNT(*) FROM devices
		WHERE last_client_ip IS NOT NULL
		  AND COALESCE(last_seen_at, created_at) < `+ipCutoff)
	if err != nil {
		return out, err
	}
	out.StaleIPDevices = n

	n, err = countWhere(ctx, db, `
		SELECT COUNT(*) FROM device_diagnostics
		WHERE created_at < `+diagCutoff)
	if err != nil {
		return out, err
	}
	out.DiagnosticsDeleted = n

	n, err = countWhere(ctx, db, `
		SELECT COUNT(*) FROM admin_sessions
		WHERE expires_at < UTC_TIMESTAMP(6)`)
	if err != nil {
		return out, err
	}
	out.AdminSessionsDeleted = n

	inactive, err := listInactiveDevices(ctx, db, deviceCutoff)
	if err != nil {
		return out, err
	}
	out.InactiveDevices = int64(len(inactive))

	if !apply {
		log.Info("retention dry-run",
			"stale_ip_devices", out.StaleIPDevices,
			"diagnostics_old", out.DiagnosticsDeleted,
			"admin_sessions_expired", out.AdminSessionsDeleted,
			"inactive_devices", out.InactiveDevices,
		)
		return out, nil
	}

	res, err := db.ExecContext(ctx, `
		UPDATE devices SET
			last_client_ip = NULL,
			last_client_country = NULL,
			updated_at = UTC_TIMESTAMP(6)
		WHERE last_client_ip IS NOT NULL
		  AND COALESCE(last_seen_at, created_at) < `+ipCutoff)
	if err != nil {
		return out, err
	}
	if c, _ := res.RowsAffected(); c > 0 {
		log.Info("cleared stale client IP on devices", "count", c)
	}

	res, err = db.ExecContext(ctx, `
		DELETE FROM device_diagnostics WHERE created_at < `+diagCutoff)
	if err != nil {
		return out, err
	}
	if c, _ := res.RowsAffected(); c > 0 {
		log.Info("deleted old device diagnostics", "count", c)
	}

	res, err = db.ExecContext(ctx, `DELETE FROM admin_sessions WHERE expires_at < UTC_TIMESTAMP(6)`)
	if err != nil {
		return out, err
	}
	if c, _ := res.RowsAffected(); c > 0 {
		log.Info("deleted expired admin sessions", "count", c)
	}

	var removedKeys []string
	for _, d := range inactive {
		keys, err := peerPubKeysForDevice(ctx, db, d.ID)
		if err != nil {
			return out, err
		}
		removedKeys = append(removedKeys, keys...)

		if _, err := db.ExecContext(ctx, `DELETE FROM devices WHERE id = ?`, d.ID); err != nil {
			return out, err
		}
		log.Info("deleted inactive device", "device_id", d.ID, "user_id", d.UserID)
	}

	orphans, err := deleteOrphanUsers(ctx, db, inactive)
	if err != nil {
		return out, err
	}
	out.OrphanUsersDeleted = orphans
	if orphans > 0 {
		log.Info("deleted orphan users after device purge", "count", orphans)
	}

	for _, pk := range removedKeys {
		if wg == nil || pk == "" {
			continue
		}
		if err := wg.RemovePeer(pk); err != nil {
			log.Warn("wg RemovePeer after retention", "public_key", pk, "err", err)
		} else {
			out.WGPeersRemoved++
		}
	}

	log.Info("retention applied",
		"stale_ip_devices", out.StaleIPDevices,
		"diagnostics_deleted", out.DiagnosticsDeleted,
		"admin_sessions_deleted", out.AdminSessionsDeleted,
		"inactive_devices", out.InactiveDevices,
		"orphan_users", out.OrphanUsersDeleted,
		"wg_peers_removed", out.WGPeersRemoved,
	)
	return out, nil
}

type inactiveDevice struct {
	ID     string
	UserID string
}

func listInactiveDevices(ctx context.Context, db *sql.DB, deviceCutoffSQL string) ([]inactiveDevice, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, user_id FROM devices
		WHERE COALESCE(last_seen_at, created_at) < `+deviceCutoffSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []inactiveDevice
	for rows.Next() {
		var d inactiveDevice
		if err := rows.Scan(&d.ID, &d.UserID); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

func peerPubKeysForDevice(ctx context.Context, db *sql.DB, deviceID string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT public_key FROM wireguard_peers WHERE device_id = ?`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

func deleteOrphanUsers(ctx context.Context, db *sql.DB, removed []inactiveDevice) (int64, error) {
	seen := make(map[string]struct{})
	var n int64
	for _, d := range removed {
		if d.UserID == "" {
			continue
		}
		if _, ok := seen[d.UserID]; ok {
			continue
		}
		seen[d.UserID] = struct{}{}
		var remaining int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM devices WHERE user_id = ?`, d.UserID).Scan(&remaining); err != nil {
			return n, err
		}
		if remaining > 0 {
			continue
		}
		res, err := db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, d.UserID)
		if err != nil {
			return n, err
		}
		c, _ := res.RowsAffected()
		n += c
	}
	return n, nil
}

func countWhere(ctx context.Context, db *sql.DB, query string) (int64, error) {
	var n int64
	err := db.QueryRowContext(ctx, query).Scan(&n)
	return n, err
}

var retentionLoop struct {
	mu       sync.Mutex
	lastRun  time.Time
	minGap   time.Duration
}

// StartRetentionLoop runs PurgeRetention on a schedule until ctx is cancelled.
func StartRetentionLoop(ctx context.Context, db *sql.DB, wg wgpkg.Driver, log *slog.Logger, every time.Duration) {
	if every <= 0 {
		every = 24 * time.Hour
	}
	retentionLoop.minGap = time.Hour

	run := func() {
		retentionLoop.mu.Lock()
		if !retentionLoop.lastRun.IsZero() && time.Since(retentionLoop.lastRun) < retentionLoop.minGap {
			retentionLoop.mu.Unlock()
			return
		}
		retentionLoop.lastRun = time.Now().UTC()
		retentionLoop.mu.Unlock()

		c, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		pol, err := retention.Load(c, db)
		if err != nil {
			log.Warn("retention policy load", "err", err)
			pol = retention.DefaultPolicy()
		}
		if _, err := PurgeRetention(c, db, wg, log, true, pol); err != nil {
			log.Warn("scheduled retention purge", "err", err)
		}
	}

	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Minute):
		}
		run()
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				run()
			}
		}
	}()
}