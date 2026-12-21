package provider

import "testing"

func TestAnyIDStringLargeNumber(t *testing.T) {
	if got := anyIDString(float64(99458427)); got != "99458427" {
		t.Fatalf("expected 99458427, got %q", got)
	}
	if got := anyIDString("abc"); got != "abc" {
		t.Fatalf("expected abc, got %q", got)
	}
	if got := anyIDString(nil); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}
