package retention

import (
	"context"
	"database/sql"
	"errors"
)

type Store struct {
	DB *sql.DB
}

func (s *Store) Load(ctx context.Context) (Policy, error) {
	def := DefaultPolicy()
	if s == nil || s.DB == nil {
		return def, nil
	}
	var p Policy
	err := s.DB.QueryRowContext(ctx, `
		SELECT client_ip_days, diagnostics_days, inactive_device_months,
		       peer_stats_days, access_log_rotate_days
		FROM retention_policy WHERE id = 1`).Scan(
		&p.ClientIPDays, &p.DiagnosticsDays, &p.InactiveDeviceMonths,
		&p.PeerStatsDays, &p.AccessLogRotateDays,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return def, nil
	}
	if err != nil {
		return def, err
	}
	return p, nil
}

func (s *Store) Save(ctx context.Context, p Policy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if s == nil || s.DB == nil {
		return errors.New("no database")
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE retention_policy SET
			client_ip_days = ?,
			diagnostics_days = ?,
			inactive_device_months = ?,
			peer_stats_days = ?,
			access_log_rotate_days = ?,
			updated_at = UTC_TIMESTAMP(6)
		WHERE id = 1`,
		p.ClientIPDays, p.DiagnosticsDays, p.InactiveDeviceMonths,
		p.PeerStatsDays, p.AccessLogRotateDays,
	)
	return err
}

// Load is a shortcut for jobs that only have *sql.DB.
func Load(ctx context.Context, db *sql.DB) (Policy, error) {
	return (&Store{DB: db}).Load(ctx)
}