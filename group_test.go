package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
	"testing"
)

type treeOpts struct {
	Step  int    `flag:"step" env:"STEP" help:"run in this step"`
	Token string `flag:"token" env:"TOKEN" secret:"true" help:"bearer token"`
}

// newTreeApp is a program with groups, whose commands print what they got.
func newTreeApp(t *testing.T, env map[string]string) (app *App[*Call], stdout, stderr *bytes.Buffer) {
	t.Helper()
	type command = Command[*Call]
	leaf := func(c command) *command {
		c.Summary = "does " + c.Name
		return NewCommand(c, treeOpts{}, func(_ context.Context, c *Call, o *treeOpts) error {
			fmt.Fprintf(c.Stdout, "%s %q step=%d set=%v", c.Command, c.Args, o.Step, c.IsSet("step"))
			return nil
		})
	}
	tab, err := NewTable("prog", []string{"Main"},
		NewGroup(command{Name: "project", Group: "Main", Summary: "manage projects"},
			leaf(command{Name: "add", Args: "[dir]", MaxArgs: 1}),
			NewGroup(command{Name: "area", Aliases: []string{"areas"}, Summary: "manage areas"},
				leaf(command{Name: "add", Args: "<area>", MinArgs: 1, MaxArgs: 1}),
				leaf(command{Name: "list", Aliases: []string{"ls"}}),
			),
		),
		NewGroup(command{Name: "sub", Group: "Main", Summary: "manage subtasks"},
			leaf(command{Name: "note", Args: "<id> <text>...", MinArgs: 2, MaxArgs: Unlimited, TextAfter: 1}),
			leaf(command{Name: "run", Args: "<program> [argument...]", MinArgs: 1, MaxArgs: Unlimited, TextAfter: 1, WrapsProgram: true}),
		),
		leaf(command{Name: "show", Group: "Main"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr = &bytes.Buffer{}, &bytes.Buffer{}
	return &App[*Call]{Table: tab, Intro: "INTRO", Stdout: stdout, Stderr: stderr,
		LookupEnv: func(n string) (string, bool) { v, ok := env[n]; return v, ok }}, stdout, stderr
}

func TestNestedDispatch(t *testing.T) {
	for args, want := range map[string]string{
		"project add":                        `project add [] step=0 set=false`,
		"project add x --step 2":             `project add ["x"] step=2 set=true`,
		"project areas ls":                   `project area list [] step=0 set=false`,
		"sub note 1.2 use --step 3 -h":       `sub note ["1.2" "use" "--step" "3" "-h"] step=0 set=false`,
		"sub run --step 3 cat -- -file":      `sub run ["cat" "--" "-file"] step=3 set=true`,
		"sub note --step 3 1.2 -- --help me": `sub note ["1.2" "--help" "me"] step=3 set=true`,
	} {
		app, stdout, _ := newTreeApp(t, nil)
		if err := app.Dispatch(strings.Fields(args)); err != nil || stdout.String() != want {
			t.Errorf("%q: %v, got %s\nwant %s", args, err, stdout, want)
		}
	}
}

func TestNestedHelp(t *testing.T) {
	for args, want := range map[string][]string{
		"help":                   {"INTRO", "project <command>  manage projects (add, area)"},
		"project -h":             {"Usage: prog project <command>", "Commands:\n  add [dir]", "area, areas <command>", `Run "prog project <command> -h" (or "prog help project <command>")`},
		"help project":           {"Usage: prog project <command>"},
		"project help":           {"Usage: prog project <command>"},
		"help project area":      {"Usage: prog project area <command>", "Aliases: areas"},
		"project help area":      {"Usage: prog project area <command>"},
		"help project areas add": {"Usage: prog project area add <area> [flags]"},
		"project area add -h":    {"Usage: prog project area add <area> [flags]", "--step int\n        run in this step [$STEP]", "bearer token [$TOKEN]"},
		"sub note -h":            {"Usage: prog sub note [flags] <id> <text>..."},
	} {
		app, stdout, stderr := newTreeApp(t, map[string]string{"TOKEN": "hunter2", "STEP": "bad"})
		if err := app.Dispatch(strings.Fields(args)); err != nil {
			t.Errorf("%q: %v", args, err)
		}
		for _, w := range want {
			if !strings.Contains(stdout.String(), w) {
				t.Errorf("%q: help lacks %q:\n%s", args, w, stdout)
			}
		}
		if args != "help" && strings.Contains(stdout.String(), "INTRO") {
			t.Errorf("%q shows the program's intro", args)
		}
		if strings.Contains(stdout.String(), "hunter2") || stderr.Len() != 0 {
			t.Errorf("%q: secret or stderr shown:\n%s\n%s", args, stdout, stderr)
		}
	}
}

func TestBareGroupPrintsItsHelpToStderr(t *testing.T) {
	app, stdout, stderr := newTreeApp(t, nil)
	err := app.Dispatch([]string{"project"})
	if ExitCode(err) != ExitUsage || !errors.Is(err, ErrShown) || !strings.Contains(stderr.String(), "Usage: prog project <command>") || stdout.Len() != 0 {
		t.Errorf("err = %v, stdout %q, stderr %q", err, stdout, stderr)
	}
}

func TestNestedSuggestions(t *testing.T) {
	for args, want := range map[string]string{
		"project ad":     `unknown command "project ad"; did you mean "project add"? (run "prog help project" for the list)`,
		"project zzz":    `unknown command "project zzz" (run "prog help project" for the list)`,
		"area add x":     `unknown command "area"; did you mean "project area add"? (run "prog help" for the list)`,
		"areas":          `unknown command "areas"; did you mean "project area"? (run "prog help" for the list)`,
		"add":            `unknown command "add"; did you mean "project add" or "project area add"? (run "prog help" for the list)`,
		"sub show":       `unknown command "sub show"; did you mean "show"? (run "prog help sub" for the list)`,
		"help projct":    `unknown command "projct"; did you mean "project"? (run "prog help" for the list)`,
		"project -p add": `flag -p comes before a command; flags go after it (usage: prog project <command> [arguments] [flags])`,
	} {
		app, _, _ := newTreeApp(t, nil)
		err := app.Dispatch(strings.Fields(args))
		if ExitCode(err) != ExitUsage || err.Error() != want {
			t.Errorf("%q: got  %v\nwant %s", args, err, want)
		}
	}
}

func TestDispatchAppliesTheEnvironment(t *testing.T) {
	app, stdout, _ := newTreeApp(t, map[string]string{"STEP": "4"})
	if err := app.Dispatch([]string{"show"}); err != nil || stdout.String() != "show [] step=4 set=false" {
		t.Errorf("got %s, %v; want the value but not IsSet", stdout, err)
	}
	app, stdout, _ = newTreeApp(t, map[string]string{"STEP": "x"})
	err := app.Dispatch([]string{"show"})
	if ExitCode(err) != ExitConfig || !strings.Contains(err.Error(), "$STEP") || stdout.Len() != 0 {
		t.Errorf("a bad variable: err = %v, stdout %q; want a config error naming it", err, stdout)
	}
}

func TestParseStopsAtHelpAndGroups(t *testing.T) {
	app, _, _ := newTreeApp(t, nil)
	if _, _, _, err := app.Parse([]string{"help", "show"}); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("help: err = %v, want flag.ErrHelp", err)
	}
	if _, _, _, err := app.Parse([]string{"project"}); ExitCode(err) != ExitUsage {
		t.Errorf("a bare group: err = %v, want a usage error", err)
	}
}

func TestAllListsCommandsInGroups(t *testing.T) {
	app, _, _ := newTreeApp(t, nil)
	var paths []string
	for _, c := range app.Table.All() {
		paths = append(paths, c.Path())
	}
	if want := []string{"project add", "project area add", "project area list", "sub note", "sub run", "show"}; !slices.Equal(paths, want) {
		t.Errorf("got %q, want %q", paths, want)
	}
}
