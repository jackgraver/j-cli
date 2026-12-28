package flags

import (
	"flag"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

type bareOpts struct {
	Pull  string `flag:"pull,p" env:"PULL" value:"hosts" bare:"known" help:"hosts to pull from"`
	Other string `flag:"other"`
	All   bool   `flag:"all"`
}

func bindBare(t *testing.T) (*bareOpts, *flag.FlagSet, []Flag) {
	t.Helper()
	opts := &bareOpts{Pull: "default"}
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	bound, err := Bind(fs, opts)
	if err != nil {
		t.Fatal(err)
	}
	return opts, fs, bound
}

func TestBareFlag(t *testing.T) {
	for _, tc := range []struct {
		args       []string
		positional []string
		given      map[string]string
	}{
		{args: []string{"--pull"}, given: map[string]string{"pull": "known"}},
		{args: []string{"a", "-p"}, positional: []string{"a"}, given: map[string]string{"p": "known"}},
		{args: []string{"--pull", "--all", "a"}, positional: []string{"a"}, given: map[string]string{"pull": "known", "all": "true"}},
		{args: []string{"--pull", "--", "a"}, positional: []string{"a"}, given: map[string]string{"pull": "known"}},
		{args: []string{"--pull", "host", "a"}, positional: []string{"a"}, given: map[string]string{"pull": "host"}},
		{args: []string{"--pull=host", "a"}, positional: []string{"a"}, given: map[string]string{"pull": "host"}},
		{args: []string{"--pull=-x"}, given: map[string]string{"pull": "-x"}},
		{args: []string{"--pull", "-"}, given: map[string]string{"pull": "-"}},
		{args: []string{"--pull", ""}, given: map[string]string{"pull": ""}},
		{args: []string{"--pull="}, given: map[string]string{"pull": ""}},
		// A flag without the tag still takes whatever comes next.
		{args: []string{"--other", "--pull"}, given: map[string]string{"other": "--pull"}},
	} {
		opts, fs, bound := bindBare(t)
		got, err := Parse(fs, tc.args)
		if err != nil {
			t.Errorf("%q: %v", tc.args, err)
			continue
		}
		if err := ApplyEnv(fs, bound, func(string) (string, bool) { return "env", true }); err != nil {
			t.Fatal(err)
		}
		want := "env"
		for _, name := range []string{"pull", "p"} {
			if v, ok := tc.given[name]; ok {
				want = v
			}
		}
		if !slices.Equal(got, tc.positional) || opts.Pull != want {
			t.Errorf("%q: got %q pull=%q, want %q pull=%q", tc.args, got, opts.Pull, tc.positional, want)
		}
		if scanned := Scan(fs, tc.args, 0); !maps.Equal(scanned, tc.given) {
			t.Errorf("Scan(%q) = %q, want %q", tc.args, scanned, tc.given)
		}
		_, fs, _ = bindBare(t)
		if p := ParsePartial(fs, tc.args, 0); !maps.Equal(p.Given, tc.given) || !slices.Equal(p.Args, tc.positional) {
			t.Errorf("ParsePartial(%q) = %+v, want %q and %q", tc.args, p, tc.given, tc.positional)
		}
	}
}

func TestBareFlagHelp(t *testing.T) {
	_, _, bound := bindBare(t)
	if got, want := bound[0].Synopsis(), "-p, --pull [hosts]"; got != want {
		t.Errorf("synopsis %q, want %q", got, want)
	}
	if got, want := bound[0].Description(), `hosts to pull from (without a value: known) (default "default") [$PULL]`; got != want {
		t.Errorf("description %q, want %q", got, want)
	}
}

func TestBareTagRefused(t *testing.T) {
	for want, opts := range map[string]any{
		"a bool flag takes no bare value": &struct {
			F bool `flag:"f" bare:"true"`
		}{},
		"secret flag": &struct {
			F string `flag:"f" secret:"true" bare:"x"`
		}{},
		"empty bare value": &struct {
			F string `flag:"f" bare:""`
		}{},
		`bad bare value "soon": want a duration`: &struct {
			F time.Duration `flag:"f" bare:"soon"`
		}{},
	} {
		_, err := Bind(flag.NewFlagSet("t", flag.ContinueOnError), opts)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got error %v, want %q", err, want)
		}
	}
}
