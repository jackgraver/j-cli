package flags

import (
	"errors"
	"flag"
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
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
		got, err := Parse(fs, strings.Fields(tc.args))
		if err != nil {
			t.Errorf("%q: %v", tc.args, err)
			continue
		}
		if !slices.Equal(got, strings.Fields(tc.want)) || *x != tc.x || *sep != tc.sep {
			t.Errorf("%q: got %q x=%v sep=%q, want %q x=%v sep=%q", tc.args, got, *x, *sep, tc.want, tc.x, tc.sep)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for args, want := range map[string]string{
		"a --nope":       "unknown flag --nope",
		"--nope -- a":    "unknown flag --nope",
		"a ---x -- b":    "bad flag syntax",
		"a --sep":        "needs a value",
		"--x=maybe -- a": `invalid value "maybe" for flag -x`,
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.Bool("x", false, "")
		fs.String("sep", "", "")
		if got, err := Parse(fs, strings.Fields(args)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %q, %v; want an error containing %q", args, got, err, want)
		}
	}
	for _, args := range []string{"-h", "a --help", "a -h -- b"} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		if _, err := Parse(fs, strings.Fields(args)); !errors.Is(err, flag.ErrHelp) {
			t.Errorf("%q: err = %v, want flag.ErrHelp", args, err)
		}
	}
}

func TestParseText(t *testing.T) {
	for args, want := range map[string]struct {
		pos []string
		x   bool
	}{
		"1.2 fix the -x flag": {[]string{"1.2", "fix", "the", "-x", "flag"}, false},
		"1.2 -h":              {[]string{"1.2", "-h"}, false},
		"1.2 --nope=1":        {[]string{"1.2", "--nope=1"}, false},
		"-x 1.2 -x":           {[]string{"1.2", "-x"}, true},
		"1.2 -- -x":           {[]string{"1.2", "-x"}, false},
		"1.2 -- a -- b":       {[]string{"1.2", "a", "--", "b"}, false},
		"1.2 a -- b":          {[]string{"1.2", "a", "--", "b"}, false},
		"-- -x -h":            {[]string{"-x", "-h"}, false},
		"1.2":                 {[]string{"1.2"}, false},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		x := fs.Bool("x", false, "")
		got, err := ParseText(fs, strings.Fields(args), 1)
		if err != nil || !slices.Equal(got, want.pos) || *x != want.x {
			t.Errorf("%q: got %q x=%v, %v; want %q x=%v", args, got, *x, err, want.pos, want.x)
		}
	}
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	if _, err := ParseText(fs, []string{"-h"}, 1); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-h before the text: err = %v, want flag.ErrHelp", err)
	}
}

func TestParseProgram(t *testing.T) {
	for _, tt := range []struct {
		args  string
		after int
		pos   string
		x     bool
	}{
		{"cat -- -file", 1, "cat -- -file", false},
		{"cat -x -h --nope=1", 1, "cat -x -h --nope=1", false},
		{"cat a -- b", 1, "cat a -- b", false},
		{"cat -- --", 1, "cat -- --", false},
		{"cat --", 1, "cat --", false},
		{"cat", 1, "cat", false},
		{"-x cat -- -x", 1, "cat -- -x", true},
		{"-x -- cat -- -x", 1, "cat -- -x", true},
		{"-- -odd -- a", 1, "-odd -- a", false},
		{"box -x cat -- -x", 2, "box cat -- -x", true},
		{"box -- cat -- -x", 2, "box cat -- -x", false},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		x := fs.Bool("x", false, "")
		got, err := ParseProgram(fs, strings.Fields(tt.args), tt.after)
		if err != nil || !slices.Equal(got, strings.Fields(tt.pos)) || *x != tt.x {
			t.Errorf("%q after %d: got %q x=%v, %v; want %q x=%v", tt.args, tt.after, got, *x, err, tt.pos, tt.x)
		}
	}
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	if _, err := ParseProgram(fs, []string{"-h"}, 1); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-h before the program: err = %v, want flag.ErrHelp", err)
	}
	var unknown *UnknownError
	if _, err := ParseProgram(fs, []string{"--nope", "cat"}, 1); !errors.As(err, &unknown) {
		t.Errorf("--nope before the program: err = %v, want an UnknownError", err)
	}
}

func TestScan(t *testing.T) {
	for args, want := range map[string]map[string]string{
		"-x word --sep --nope a": {"x": "true", "sep": "--nope"},
		"--nope --sep=, --sep ;": {"sep": ";"},
		"a b --x":                {},
		"-x -- --sep ,":          {"x": "true"},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.Bool("x", false, "")
		fs.String("sep", "", "")
		if got := Scan(fs, strings.Fields(args), 2); !maps.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", args, got, want)
		}
	}
}
