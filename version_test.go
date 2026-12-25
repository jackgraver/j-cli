package cli

import "testing"

func TestVersion(t *testing.T) {
	if got := Version("v1.2.3"); got != "v1.2.3" {
		t.Errorf("Version(stamped) = %q, want the stamp", got)
	}
	if Version("") == "" {
		t.Error("Version should fall back to something")
	}
}
