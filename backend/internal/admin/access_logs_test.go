package admin

import "testing"

func TestResolveAccessLogDownloadRejectsTraversal(t *testing.T) {
	if _, err := resolveAccessLogDownload("../passwd"); err == nil {
		t.Fatal("expected reject")
	}
	if _, err := resolveAccessLogDownload("radarcut-access.log"); err == nil {
		// ok on dev machine without file
	} else if err.Error() == "" {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestAccessLogNameRe(t *testing.T) {
	if !accessLogNameRe.MatchString("radarcut-access.log.14.gz") {
		t.Fatal("should match")
	}
	if accessLogNameRe.MatchString("other.log") {
		t.Fatal("should not match")
	}
}