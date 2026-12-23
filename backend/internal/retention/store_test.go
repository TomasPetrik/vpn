package retention

import "testing"

func TestPolicyValidate(t *testing.T) {
	if err := DefaultPolicy().Validate(); err != nil {
		t.Fatal(err)
	}
	bad := DefaultPolicy()
	bad.ClientIPDays = 0
	if err := bad.Validate(); err == nil {
		t.Fatal("expected error")
	}
}