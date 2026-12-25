package suggest

import "testing"

func TestClosest(t *testing.T) {
	candidates := [][]string{{"run"}, {"merge"}, {"list", "ls"}, {"logs"}, {"login"}}
	for typed, want := range map[string]string{
		"rnu":     "run",   // a swap is one edit
		"mrge":    "merge", // missing
		"merrge":  "merge", // extra
		"mergr":   "merge", // wrong
		"mregs":   "merge", // a swap and a wrong letter
		"erg":     "merge", // two missing
		"mexrgxe": "merge", // two extra
		"mer":     "merge", // a prefix of only one, though two edits away
		"m":       "merge", // too far by edits, but still that prefix
		"lss":     "list",  // through the alias, giving the name
		"log":     "logs",  // a prefix of two, so the nearest wins
		"mxxxe":   "",      // three edits
		"zz":      "",      // two edits from "ls", but nothing in common
		"":        "",
	} {
		if got := Closest(typed, candidates); got != want {
			t.Errorf("Closest(%q) = %q, want %q", typed, got, want)
		}
	}
}
