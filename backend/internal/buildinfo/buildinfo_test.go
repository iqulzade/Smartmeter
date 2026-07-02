package buildinfo

import "testing"

func TestCurrent(t *testing.T) {
	info := Current()
	if info.Name != AppName {
		t.Errorf("expected name %q, got %q", AppName, info.Name)
	}
	if info.Version != Version {
		t.Errorf("expected version %q, got %q", Version, info.Version)
	}
	if info.Commit != Commit || info.BuildTime != BuildTime {
		t.Error("commit/build time not propagated")
	}
}
