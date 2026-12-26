package flags

import (
	"flag"
	"slices"
	"testing"
)

type volume string

func (l *volume) UnmarshalText(b []byte) error { *l = volume(b); return nil }
func (*volume) Choices() []string              { return []string{"low", "high"} }

func TestChoices(t *testing.T) {
	var o struct {
		Level  volume `flag:"level" help:"how loud"`
		Levels volume `flag:"levels" value:"level,..." help:"any of"`
		Format string `flag:"o" value:"text|json" help:"format"`
		Dir    string `flag:"dir" value:"name|dir" help:"where"`
		Pin    volume `flag:"pin" secret:"true" help:"pin"`
		Plain  string `flag:"plain" help:"plain"`
	}
	bound, err := Bind(flag.NewFlagSet("", flag.ContinueOnError), &o)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct {
		choices     []string
		description string
	}{
		{[]string{"low", "high"}, "how loud (values: low, high)"},
		{[]string{"low", "high"}, "any of (values: low, high)"},
		{[]string{"text", "json"}, "format"},
		{nil, "where"},
		{nil, "pin"},
		{nil, "plain"},
	} {
		if f := bound[i]; !slices.Equal(f.Choices, want.choices) || f.Description() != want.description {
			t.Errorf("%s: %q, %q; want %q", f.Names[0], f.Choices, f.Description(), want)
		}
	}
}

func TestIsPath(t *testing.T) {
	for name, want := range map[string]bool{
		"path": true, "file": true, "dir": true, "name|dir": true,
		"": false, "string": false, "url-path": false, "path,...": false,
	} {
		if IsPath(name) != want {
			t.Errorf("%q: %v", name, !want)
		}
	}
}
