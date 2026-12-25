package suggest

import "testing"

func TestClosest(t *testing.T) {
	candidates := [][]string{{"run"}, {"merge"}, {"list", "ls"}, {"logs"}, {"login"}}
	for typed, want := range map[string]string{
		"rnu":   "run",
		"mer":   "merge",
		"lss":   "list",
		"log":   "logs", // a prefix of two, so the nearest wins
		"zz":    "",
		"xyzzy": "",
		"":      "",
	} {
		if got := Closest(typed, candidates); got != want {
			t.Errorf("Closest(%q) = %q, want %q", typed, got, want)
		}
	}
}

func TestEditDistance(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{{"run", "run", 0}, {"rnu", "run", 1}, {"rn", "run", 1}, {"logs", "log", 1}, {"abc", "xyz", 3}, {"", "ab", 2}} {
		if got := editDistance(tc.a, tc.b); got != tc.want {
			t.Errorf("editDistance(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
