package cli

import (
	"errors"
	"flag"
	"slices"
	"strings"
	"testing"
)

func TestParseInterleaved(t *testing.T) {
	for _, tc := range []struct {
		args string
		want string // the positionals
		x    bool
		sep  string
	}{
		{args: ""},
		{args: "a b", want: "a b"},
		{args: "-x a", want: "a", x: true},
		{args: "a -x b --sep , c", want: "a b c", x: true, sep: ","},
		{args: "- a", want: "- a"},

		{args: "--"},
		{args: "-- a -x", want: "a -x"},
		{args: "-- -x -x", want: "-x -x"},
		{args: "a -- -x", want: "a -x"},
		{args: "-x -- a -x", want: "a -x", x: true},
		{args: "a -x b -- --sep c", want: "a b --sep c", x: true},
		{args: "a -- b -- -x", want: "a b -- -x"},
		{args: "-- -h --nope", want: "-h --nope"},

		// "--" as a flag's value doesn't end flag parsing.
		{args: "--sep -- a -x", want: "a", x: true, sep: "--"},
		{args: "--sep=-- a -x", want: "a", x: true, sep: "--"},
		{args: "a -sep -- -- -x", want: "a -x", sep: "--"},
		// A bool flag takes no value, so here it does.
		{args: "a --x -- -x", want: "a -x", x: true},
		{args: "a --x=false -- -x", want: "a -x"},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		x := fs.Bool("x", false, "")
		sep := fs.String("sep", "", "")
		got, err := ParseInterleaved(fs, strings.Fields(tc.args))
		if err != nil {
			t.Errorf("%q: %v", tc.args, err)
			continue
		}
		if !slices.Equal(got, strings.Fields(tc.want)) || *x != tc.x || *sep != tc.sep {
			t.Errorf("%q: got %q x=%v sep=%q, want %q x=%v sep=%q", tc.args, got, *x, *sep, tc.want, tc.x, tc.sep)
		}
	}
}

func TestParseInterleavedErrors(t *testing.T) {
	for args, want := range map[string]string{
		"a --nope":       "not defined: -nope",
		"--nope -- a":    "not defined: -nope",
		"a ---x -- b":    "bad flag syntax",
		"a --sep":        "needs an argument",
		"--x=maybe -- a": "invalid boolean value",
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.Bool("x", false, "")
		fs.String("sep", "", "")
		if got, err := ParseInterleaved(fs, strings.Fields(args)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %q, %v; want an error containing %q", args, got, err, want)
		}
	}
	for _, args := range []string{"-h", "a --help", "a -h -- b"} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		if _, err := ParseInterleaved(fs, strings.Fields(args)); !errors.Is(err, flag.ErrHelp) {
			t.Errorf("%q: err = %v, want flag.ErrHelp", args, err)
		}
	}
}
