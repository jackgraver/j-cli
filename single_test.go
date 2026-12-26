package cli

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
)

func newSingleApp(t *testing.T) (app *App[*Call], stdout, stderr *bytes.Buffer) {
	t.Helper()
	tab, err := NewSingle("prog", NewCommand(Command[*Call]{
		Summary: "read files", Details: "Examples:\n\n    prog a.log\n", Args: "[path...]", MaxArgs: Unlimited,
	}, treeOpts{}, func(_ context.Context, c *Call, o *treeOpts) error {
		_, err := fmt.Fprintf(c.Stdout, "%q step=%d set=%v", c.Args, o.Step, c.IsSet("step"))
		return err
	}))
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr = &bytes.Buffer{}, &bytes.Buffer{}
	return &App[*Call]{Table: tab, Stdout: stdout, Stderr: stderr,
		LookupEnv: func(string) (string, bool) { return "", false }}, stdout, stderr
}

func TestSingleCommandTakesEveryWord(t *testing.T) {
	for args, want := range map[string]string{
		"":                      `[] step=0 set=false`,
		"a.log -step 2 b.log":   `["a.log" "b.log"] step=2 set=true`,
		"help version":          `["help" "version"] step=0 set=false`,
		"-":                     `["-"] step=0 set=false`,
		"--step 1 -- --step -h": `["--step" "-h"] step=1 set=true`,
	} {
		app, stdout, stderr := newSingleApp(t)
		if code := app.Run(strings.Fields(args)); code != ExitOK || stdout.String() != want || stderr.Len() > 0 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want %q", args, code, stdout, stderr, want)
		}
	}
}

func TestSingleCommandHelp(t *testing.T) {
	const want = `Usage: prog [path...] [flags]

read files

Examples:

    prog a.log

Flags:
  --step int
        run in this step [$STEP]
  --token string
        bearer token [$TOKEN]
`
	for _, args := range []string{"-h", "a.log --help"} {
		app, stdout, stderr := newSingleApp(t)
		if code := app.Run(strings.Fields(args)); code != ExitOK || stdout.String() != want || stderr.Len() > 0 {
			t.Errorf("%q: exit %d, stdout:\n%s\nstderr %q", args, code, stdout, stderr)
		}
		if got := app.Help(); got != want {
			t.Errorf("Help:\n%s", got)
		}
	}
}

func TestSingleCommandUsageErrors(t *testing.T) {
	for args, want := range map[string]string{
		"--stpe 1":  "prog: unknown flag --stpe; did you mean --step? (run \"prog -h\" for usage, or put -- before text that isn't a flag)\n",
		"--step x":  "prog: invalid value \"x\" for flag --step: want a whole number (run \"prog -h\" for usage)\n",
		"--version": "prog: unknown flag --version (run \"prog -h\" for usage, or put -- before text that isn't a flag)\n",
	} {
		app, stdout, stderr := newSingleApp(t)
		if code := app.Run(strings.Fields(args)); code != ExitUsage || stderr.String() != want || stdout.Len() > 0 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want %q", args, code, stdout, stderr, want)
		}
	}
}

func TestSingleCommandCheckAndReference(t *testing.T) {
	app, _, _ := newSingleApp(t)
	if err := app.Check(); err != nil {
		t.Error(err)
	}
	ref, err := app.Reference()
	if err != nil || len(ref.Commands) != 1 || ref.Commands[0].Usage != "prog [path...] [flags]" {
		t.Errorf("reference %+v, %v", ref, err)
	}

	type badOpts struct {
		F float64 `flag:"f"`
	}
	tab, err := NewSingle("prog", NewCommand(Command[*Call]{Summary: "s"}, badOpts{},
		func(context.Context, *Call, *badOpts) error { return nil }))
	if err != nil {
		t.Fatal(err)
	}
	if err := (&App[*Call]{Table: tab}).Check(); err == nil {
		t.Error("Check accepted options that can't be bound")
	}
}

func TestBareSingleCommandThatNeedsArgumentsShowsHelp(t *testing.T) {
	tab, err := NewSingle("prog", NewCommand(Command[*Call]{Summary: "read a file", Args: "<path>", MinArgs: 1, MaxArgs: 1},
		struct{}{}, func(context.Context, *Call, *struct{}) error { return nil }))
	if err != nil {
		t.Fatal(err)
	}
	const missing = "prog: missing argument (usage: prog <path>)\n"
	for args, want := range map[string]string{
		"":   "Usage: prog <path>\n\nread a file\n\n" + missing,
		"--": missing,
	} {
		var stdout, stderr bytes.Buffer
		app := &App[*Call]{Table: tab, Stdout: &stdout, Stderr: &stderr}
		if code := app.Run(strings.Fields(args)); code != ExitUsage || stderr.String() != want || stdout.Len() != 0 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want %q", args, code, &stdout, &stderr, want)
		}
	}
}

func TestNewSingleRefusesBadCommands(t *testing.T) {
	run := func(context.Context, *Call, *struct{}) error { return nil }
	for name, c := range map[string]*Command[*Call]{
		"named":            NewCommand(Command[*Call]{Name: "x", Summary: "s"}, struct{}{}, run),
		"grouped":          NewCommand(Command[*Call]{Group: "x", Summary: "s"}, struct{}{}, run),
		"aliased":          NewCommand(Command[*Call]{Aliases: []string{"x"}, Summary: "s"}, struct{}{}, run),
		"no summary":       NewCommand(Command[*Call]{}, struct{}{}, run),
		"undescribed args": NewCommand(Command[*Call]{Summary: "s", MaxArgs: 1}, struct{}{}, run),
		"not runnable":     {Summary: "s"},
		"a group": NewGroup(Command[*Call]{Summary: "s"},
			NewCommand(Command[*Call]{Name: "x", Summary: "s"}, struct{}{}, run)),
	} {
		if _, err := NewSingle("prog", c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDetailsAreOnlyInTheCommandsOwnHelp(t *testing.T) {
	tab, err := NewTable("prog", []string{"Main"}, NewCommand(
		Command[*Call]{Name: "run", Group: "Main", Summary: "run it", Details: "DETAILS"},
		struct{}{}, func(context.Context, *Call, *struct{}) error { return nil }))
	if err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	app := &App[*Call]{Table: tab, Stdout: &stdout, Stderr: &stdout}
	if app.Run([]string{"run", "-h"}); !strings.Contains(stdout.String(), "run it\n\nDETAILS\n") {
		t.Errorf("command help:\n%s", &stdout)
	}
	if strings.Contains(app.Help(), "DETAILS") {
		t.Errorf("program help:\n%s", app.Help())
	}
}
