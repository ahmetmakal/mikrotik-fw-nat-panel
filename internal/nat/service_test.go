package nat

import "testing"

func TestParseComment(t *testing.T) {
	h, s, ok := ParseComment("cp-1 SSH")
	if !ok || h != "cp-1" || s != "SSH" {
		t.Fatalf("got %q %q %v", h, s, ok)
	}
	h, s, ok = ParseComment("app-3 HTTPS")
	if !ok || h != "app-3" || s != "HTTPS" {
		t.Fatalf("got %q %q %v", h, s, ok)
	}
	_, _, ok = ParseComment("panel-baseline: masquerade")
	if ok {
		t.Fatal("baseline should not parse as host")
	}
}
