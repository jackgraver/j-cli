package cli

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackgraver/j-cli/internal/bash"
)

type color string

func (c *color) UnmarshalText(b []byte) error { *c = color(b); return nil }
func (color) Choices() []string               { return []string{"red", "green", "grey"} }

type colors []color

func (c *colors) UnmarshalText(b []byte) error { *c = append(*c, color(b)); return nil }
func (colors) Choices() []string               { return color("").Choices() }

type compOpts struct {
	Project string   `flag:"p,project" env:"PROJECT" help:"project"`
	Area    string   `flag:"area" help:"area"`
	Color   color    `flag:"color" help:"color"`
	Colors  colors   `flag:"colors" value:"color,..." help:"colors"`
	Areas   []string `flag:"areas" value:"area,..." help:"areas"`
	Mode    string   `flag:"mode" value:"fast|slow" help:"mode"`
	File    string   `flag:"file" value:"path" help:"file"`
	Token   string   `flag:"token" secret:"true" help:"token"`
	Pin     color    `flag:"pin" secret:"true" value:"red|green" help:"pin"`
	Limit   int      `flag:"n,limit" help:"limit"`
	All     bool     `flag:"all" help:"all"`
	Pull    string   `flag:"pull" value:"near|far" bare:"known" help:"pull"`
}

func compApp(t *testing.T) *App[*Call] {
	t.Helper()
	type command = Command[*Call]
	never := func(context.Context, *Call, *struct{}) error { t.Error("completion ran a command"); return nil }
	lookup := func(c *Call, w Word) ([]string, error) {
		switch w.Flag {
		case "":
			return []string{"id-1", "id-2", "other", "", "id\x1b[2J", "at" + strings.Repeat("+", len(c.Args)), "typed=" + w.Typed}, nil
		case "p":
			return []string{"api", "web"}, nil
		case "area", "areas":
			return []string{w.Given("project") + "-auth", w.Given("p") + "-ui"}, nil
		case "token", "pin":
			t.Errorf("asked about secret %s", w.Flag)
		}
		return nil, nil
	}
	table, err := NewTable("prog", []string{"G"},
		NewCommand(command{Name: "show", Group: "G", Summary: "s", Args: "<id> [id]", MinArgs: 1, MaxArgs: 2, Complete: lookup},
			compOpts{Limit: 5}, func(context.Context, *Call, *compOpts) error { t.Error("completion ran a command"); return nil }),
		NewCommand(command{Name: "ls", Aliases: []string{"list"}, Group: "G", Summary: "s"}, struct{}{}, never),
		NewCommand(command{Name: "note", Group: "G", Summary: "s", Args: "<id> <text>...", MaxArgs: Unlimited, TextAfter: 1, Complete: lookup},
			struct {
				All bool `flag:"all"`
			}{}, func(context.Context, *Call, *struct {
				All bool `flag:"all"`
			}) error {
				return nil
			}),
		NewCommand(command{Name: "open", Group: "G", Summary: "s", Args: "<name> [name|dir]...", MaxArgs: Unlimited}, struct{}{}, never),
		NewCommand(command{Name: "fail", Group: "G", Summary: "s", Args: "<id>", MaxArgs: 1,
			Complete: func(*Call, Word) ([]string, error) { return []string{"x"}, errors.New("broke") }}, struct{}{}, never),
		NewCommand(command{Name: "panic", Group: "G", Summary: "s", Args: "<path>", MaxArgs: 1,
			Complete: func(*Call, Word) ([]string, error) { panic("broke") }}, struct{}{}, never),
		NewCommand(command{Name: "version", Group: "G", Summary: "s"}, struct{}{}, never),
		NewGroup(command{Name: "project", Group: "G", Summary: "s"},
			NewGroup(command{Name: "area", Aliases: []string{"zone"}, Summary: "s"},
				NewCommand(command{Name: "add", Summary: "s"}, struct{}{}, never),
				NewCommand(command{Name: "rm", Summary: "s"}, struct{}{}, never))),
	)
	if err != nil {
		t.Fatal(err)
	}
	return &App[*Call]{Table: table, LookupEnv: func(n string) (string, bool) { return "env", n == "PROJECT" }}
}

func TestComplete(t *testing.T) {
	// Words are separated by a space, so a line ending in one completes a
	// new word.
	for _, tt := range []struct {
		line, want string
		files      bool
		more       bool
	}{
		{line: "", want: "show ls note open fail panic version project help"},
		{line: "l", want: "ls"},
		{line: "li", want: "list"},
		{line: "--", want: "--help --version"},
		{line: "nope "},
		{line: "project ", want: "area"},
		{line: "project zo", want: "zone"},
		{line: "project zone ", want: "add rm"},
		{line: "help ", want: "show ls note open fail panic version project"},
		{line: "help project area a", want: "add"},
		{line: "help show "},
		{line: "ls "},

		{line: "show id", want: "id-1 id-2"},
		{line: "show at", want: "at"},
		{line: "show id-1 --all at", want: "at+"},
		{line: "show typed", want: "typed=typed"},
		{line: "show a b "},
		{line: "show --nope at", want: "at"},
		{line: "show -n x at", want: "at"},
		{line: "show -- id", want: "id-1 id-2"},
		{line: "show -- -"},

		{line: "show --a", want: "--area --areas --all"},
		{line: "show --all --a", want: "--area --areas"},
		{line: "show --areas x --a", want: "--area --areas --all"},
		{line: "show -limit 1 --l"},
		{line: "show --l", want: "--limit"},
		{line: "show -li", want: "-limit"},
		{line: "show -n", want: "-n"},
		{line: "show --tok", want: "--token"},
		{line: "show --all --h", want: "--help"},

		{line: "show --color gr", want: "green grey"},
		{line: "show --color=gr", want: "--color=green --color=grey"},
		{line: "show -color=re", want: "-color=red"},
		{line: "show --mode ", want: "fast slow"},
		{line: "show --mode x"},
		{line: "show --color -"},
		{line: "show --limit "},
		{line: "show --all=t"},
		{line: "show --nope=t"},
		{line: "show --=t"},

		{line: "show --colors ", want: "red green grey", more: true},
		{line: "show --colors red,gr", want: "red,green red,grey", more: true},
		{line: "show --colors !green,!g", want: "!green,!grey", more: true},
		{line: "show --colors=red,!", want: "--colors=red,!green --colors=red,!grey", more: true},
		{line: "show --areas x,env-a", want: "x,env-auth", more: true},

		{line: "show --file ", files: true},
		{line: "show --file=x", files: true},
		{line: "open "},
		{line: "open a ", files: true},
		{line: "open a b c ", files: true},

		{line: "show -p ", want: "api web"},
		{line: "show --project w", want: "web"},
		{line: "show --area ", want: "env-auth env-ui"},
		{line: "show -p api --area ", want: "api-auth api-ui"},
		{line: "show --project=api id-1 --area=api-u", want: "--area=api-ui"},

		{line: "show --token "},
		{line: "show --token="},
		{line: "show --pin "},
		{line: "show --pin=r"},

		{line: "note id", want: "id-1 id-2"},
		{line: "note --a", want: "--all"},
		{line: "note id-1 id"},
		{line: "note id-1 --a"},
		{line: "note id-1 -- --a"},
	} {
		s, err := compApp(t).Complete(strings.Split(tt.line, " "))
		if got := strings.Join(s.Values, " "); got != tt.want || s.Files != tt.files || s.More != tt.more {
			t.Errorf("%q: %q files=%v more=%v (%v); want %q files=%v more=%v", tt.line, got, s.Files, s.More, err, tt.want, tt.files, tt.more)
		}
	}
}

func TestCompleteReportsFailedLookups(t *testing.T) {
	for _, name := range []string{"fail", "panic"} {
		app := compApp(t)
		s, err := app.Complete([]string{name, ""})
		if err == nil || !strings.Contains(err.Error(), "broke") || len(s.Values) > 0 || s.Files {
			t.Errorf("%s: %+v, %v", name, s, err)
		}
		var stdout, stderr bytes.Buffer
		app.Stdout, app.Stderr = &stdout, &stderr
		if code := app.Run([]string{bash.QueryFlag, "bash", "prog " + name + " ", ""}); code != ExitOK || stdout.String() != "j-cli:\n" || stderr.Len() > 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, &stdout, &stderr)
		}
	}
}

func TestCompleteSingle(t *testing.T) {
	app, _, _ := newSingleApp(t)
	for line, want := range map[string]Suggestions{
		"":            {Files: true},
		"a.log b":     {Files: true},
		"--s":         {Values: []string{"--step"}},
		"x --token ":  {},
		"--step 1 --": {Values: []string{"--token", "--help"}},
	} {
		got, err := app.Complete(strings.Split(line, " "))
		if err != nil || !slices.Equal(got.Values, want.Values) || got.Files != want.Files {
			t.Errorf("%q: %+v, %v; want %+v", line, got, err, want)
		}
	}
}

func TestQueryStaysOutOfHelpAndRefusesNonsense(t *testing.T) {
	app := compApp(t)
	var stdout, stderr bytes.Buffer
	app.Stdout, app.Stderr = &stdout, &stderr
	if code := app.Run([]string{bash.QueryFlag, "tcsh", "x", "y"}); code != ExitUsage || stdout.Len() > 0 {
		t.Errorf("exit %d, stdout %q", code, &stdout)
	}
	if strings.Contains(app.Help(), "__complete") {
		t.Error("help mentions the query")
	}
}

func TestGroupRefusesComplete(t *testing.T) {
	_, err := NewTable("prog", []string{""}, NewGroup(Command[*Call]{Name: "g", Summary: "s",
		Complete: func(*Call, Word) ([]string, error) { return nil, nil }},
		NewCommand(Command[*Call]{Name: "x", Summary: "s"}, struct{}{}, func(context.Context, *Call, *struct{}) error { return nil })))
	if err == nil {
		t.Error("accepted a group with Complete")
	}
}

func BenchmarkCompleteQuery(b *testing.B) {
	app := benchApp(b)
	for b.Loop() {
		_ = app.Dispatch([]string{bash.QueryFlag, "bash", "prog command29 --project x --l", "--l"})
	}
}

func TestCompleteAfterBareFlag(t *testing.T) {
	app := compApp(t)
	for _, tc := range []struct{ line, want string }{
		{"show --pull ", "near far"},
		{"show --pull f", "far"},
		{"show --pull --al", "--all"},
		{"show --pull --pu", ""},
		{"show --pull --mode=f", "--mode=fast"},
		{"show --pull --all id-", "id-1 id-2"},
	} {
		s, err := app.Complete(strings.Split(tc.line, " "))
		if got := strings.Join(s.Values, " "); err != nil || got != tc.want {
			t.Errorf("%q: got %q, %v, want %q", tc.line, got, err, tc.want)
		}
	}
}
