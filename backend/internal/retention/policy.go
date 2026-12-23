package retention

import "fmt"

// Policy drives automated deletion in the API and on the host.
type Policy struct {
	ClientIPDays         int
	DiagnosticsDays      int
	InactiveDeviceMonths int
	PeerStatsDays        int
	AccessLogRotateDays  int
}

// Defaults match the public privacy policy at launch.
func DefaultPolicy() Policy {
	return Policy{
		ClientIPDays:         30,
		DiagnosticsDays:      30,
		InactiveDeviceMonths: 12,
		PeerStatsDays:        365,
		AccessLogRotateDays:  14,
	}
}

func (p Policy) Validate() error {
	if p.ClientIPDays < 1 || p.ClientIPDays > 3650 {
		return fmt.Errorf("client IP retention must be between 1 and 3650 days")
	}
	if p.DiagnosticsDays < 1 || p.DiagnosticsDays > 3650 {
		return fmt.Errorf("diagnostics retention must be between 1 and 3650 days")
	}
	if p.InactiveDeviceMonths < 1 || p.InactiveDeviceMonths > 120 {
		return fmt.Errorf("inactive device retention must be between 1 and 120 months")
	}
	if p.PeerStatsDays < 1 || p.PeerStatsDays > 3650 {
		return fmt.Errorf("peer stats retention must be between 1 and 3650 days")
	}
	if p.AccessLogRotateDays < 1 || p.AccessLogRotateDays > 365 {
		return fmt.Errorf("access log rotation must be between 1 and 365 days")
	}
	return nil
}