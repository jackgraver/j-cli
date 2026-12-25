package cli

import (
	"runtime/debug"
	"testing"
)

func TestVersionFromBuildInfo(t *testing.T) {
	vcs := func(modified string) []debug.BuildSetting {
		return []debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789abcdef"}, {Key: "vcs.modified", Value: modified}}
	}
	for want, info := range map[string]debug.BuildInfo{
		"0123456789ab":       {Main: debug.Module{Version: "v0.0.0-2026-0123456789ab"}, Settings: vcs("false")},
		"0123456789ab-dirty": {Settings: vcs("true")},
		"v1.2.3":             {Main: debug.Module{Version: "v1.2.3"}},
		"dev":                {Main: debug.Module{Version: "(devel)"}},
	} {
		if got := versionFrom(&info); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
