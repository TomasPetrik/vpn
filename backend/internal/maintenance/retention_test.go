package maintenance

import "testing"

func TestRetentionPolicyConstants(t *testing.T) {
	if ClientIPRetentionDays != 30 {
		t.Fatalf("ClientIPRetentionDays=%d want 30", ClientIPRetentionDays)
	}
	if InactiveDeviceRetentionMon != 12 {
		t.Fatalf("InactiveDeviceRetentionMon=%d want 12", InactiveDeviceRetentionMon)
	}
}