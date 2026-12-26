package bash

import (
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		line, text string
		words      []string
		redirect   bool
	}{
		{"prog ", "", []string{""}, false},
		{"prog", "prog", []string{"prog"}, false},
		{"prog  a\tb", "b", []string{"a", "b"}, false},
		{`prog a\ b 'c d' "e \"f\" \g" h`, "h", []string{"a b", "c d", `e "f" \g`, "h"}, false},
		{`prog '' x`, "x", []string{"", "x"}, false},
		{`prog 'open wo`, "open wo", []string{"open wo"}, false},
		{`prog a\`, `a\`, []string{"a"}, false},
		{"prog --type=fe", "fe", []string{"--type=fe"}, false},
		{"prog host:80", "80", []string{"host:80"}, false},
		{"prog a >out b", "b", []string{"a", "b"}, false},
		{"prog a 2>&1 b", "b", []string{"a", "b"}, false},
		{"prog a > ou", "ou", []string{"a", "ou"}, true},
		{"prog a &>", "", []string{"a", ""}, true},
		{"prog é", "é", []string{"é"}, false},
		{"", "", []string{""}, false},
	} {
		q := Parse(tt.line, tt.text)
		if !slices.Equal(q.Words, tt.words) || q.Redirect != tt.redirect {
			t.Errorf("%q: %q, redirect %v; want %q, %v", tt.line, q.Words, q.Redirect, tt.words, tt.redirect)
		}
	}
}

func TestReplyReplacesWhatBashDoes(t *testing.T) {
	for _, tt := range []struct{ line, text, value, want string }{
		{"prog fe", "fe", "feature", "feature"},
		{"prog --type=fe", "fe", "--type=feature", "feature"},
		{"prog --type=", "", "--type=feature", "feature"},
		{"prog --type=", "=", "--type=feature", "feature"},
		{"prog --type=fe", "--type=fe", "--type=feature", "--type=feature"},
		{"prog host:8", "8", "host:80", "80"},
		{"prog a", "a", "a b$c", `a\ b\$c`},
		{`prog a\ b`, `a\ b`, "a bc", `a\ bc`},
		{`prog "a b`, "a b", "a b'$c", `a b'\$c`},
		{`prog 'a b`, "a b", "a b'$c", `a b'\''$c`},
		{`prog 'a b`, "'a b", "a bc", "a bc"},
		{`prog --t="a b`, "a b", "--t=a bc", "a bc"},
		{"prog r,!t", "r,!t", "r,!tri", `r,\!tri`},
		{"prog 'r,!t", "r,!t", "r,!tri", "r,!tri"},
	} {
		got := Parse(tt.line, tt.text).Reply([]string{tt.value}, false, false)
		if want := replyStart + "\n" + tt.want + "\n"; got != want {
			t.Errorf("%q replacing %q: %q, want %q", tt.line, tt.text, got, want)
		}
	}
}

func TestReplyOptions(t *testing.T) {
	q := Parse("prog x", "x")
	for _, tt := range []struct {
		values      []string
		files, more bool
		want        string
	}{
		{nil, false, false, replyStart + "\n"},
		{nil, true, false, replyStart + "default\n"},
		{[]string{"x1"}, true, false, replyStart + "\nx1\n"},
		{[]string{"x1", "x2"}, false, true, replyStart + "nospace\nx1\nx2\n"},
	} {
		if got := q.Reply(tt.values, tt.files, tt.more); got != tt.want {
			t.Errorf("%+v: %q", tt, got)
		}
	}
}

func TestScriptRefusesNamesThatArentCommands(t *testing.T) {
	for _, name := range []string{"", "a b", "../x", "a/b", "$(x)", "-x", ".x", "a\nb"} {
		if s, err := Script(name); err == nil {
			t.Errorf("%q: accepted: %s", name, s)
		}
	}
	s, err := Script("j-task")
	if err != nil || !strings.HasPrefix(s, Marker) || !strings.Contains(s, "complete -F _j_cli_complete_j_task j-task\n") {
		t.Errorf("%v, %s", err, s)
	}
}
