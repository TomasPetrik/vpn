package peer

import (
	"testing"
	"time"
)

func TestHourlyCaughtUp(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 30, 0, 0, time.UTC)
	if HourlyCaughtUp(time.Time{}, now) {
		t.Fatal("zero covered is not caught up")
	}
	if HourlyCaughtUp(time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC), now) {
		t.Fatal("previous hour is not caught up")
	}
	if !HourlyCaughtUp(time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC), now) {
		t.Fatal("current hour should be caught up")
	}
	if !HourlyCaughtUp(time.Date(2026, 12, 4, 11, 0, 0, 0, time.UTC), now) {
		t.Fatal("future covered should be caught up")
	}
}
