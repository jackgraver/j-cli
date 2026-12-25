package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

// dInv is the test binary's invocation: the call plus one shared flag.
type dInv struct {
	*Call
	shared struct {
		JSON bool `flag:"json" help:"print JSON"`
	}
}

type pushOpts struct {
	NoPush bool `flag:"no-push" help:"skip the push"`
	Limit  int  `flag:"n,limit" help:"at most"`
}

type mergeOpts struct {
	Method string `flag:"method" help:"how"`
	pr     string
}

func (o *mergeOpts) Validate(c *dInv) error {
	if o.Method != "merge" && o.Method != "squash" {
		return errors.New("bad --method")
	}
	o.pr = c.Args[len(c.Args)-1]
	return nil
}

type testApp struct {
	app            *App[*dInv]
	stdout, stderr bytes.Buffer
	ran            []string  // "name args" of each command run
	push           *pushOpts // the last push options run
	merge          *mergeOpts
	inv            *dInv
	usageFailed    []bool // parsed, per UsageFailed call
	interrupted    bool
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	ta := &testApp{}
	tab, err := NewTable("prog", []string{"Release", "Setup"},
		NewCommand(Command[*dInv]{Name: "run", Group: "Release", Summary: "run it", Args: "[dir]", MaxArgs: 1, Shared: 1, Interrupt: true},
			pushOpts{Limit: 20}, func(ctx context.Context, inv *dInv, o *pushOpts) error {
				ta.ran, ta.push, ta.inv = append(ta.ran, "run "+strings.Join(inv.Args, " ")), o, inv
				ta.interrupted = ctx.Value(ctxKey{}) != nil
				return nil
			}),
		NewCommand(Command[*dInv]{Name: "merge", Group: "Release", Summary: "merge a PR", Args: "<pr>", MinArgs: 1, MaxArgs: 1, Shared: 1},
			mergeOpts{Method: "merge"}, func(_ context.Context, inv *dInv, o *mergeOpts) error {
				ta.ran, ta.merge = append(ta.ran, "merge "+o.pr), o
				return nil
			}),
		NewCommand(Command[*dInv]{Name: "list", Aliases: []string{"ls"}, Group: "Setup", Summary: "list things"},
			struct{}{}, func(_ context.Context, inv *dInv, _ *struct{}) error {
				ta.ran = append(ta.ran, "list")
				return errors.New("list broke")
			}),
	)
	if err != nil {
		t.Fatal(err)
	}
	ta.app = &App[*dInv]{
		Table: tab, Intro: "prog - does things", Outro: "Exit status: 0 ok.",
		Stdout: &ta.stdout, Stderr: &ta.stderr,
		Shared: func(c *Command[*dInv], call *Call) (*dInv, []any) {
			inv := &dInv{Call: call}
			if c.Shared&1 != 0 {
				return inv, []any{&inv.shared}
			}
			return inv, nil
		},
		UsageFailed: func(_ *dInv, _ []string, parsed bool, _ error) {
			ta.usageFailed = append(ta.usageFailed, parsed)
		},
		Context: func() (context.Context, context.CancelFunc) {
			return context.WithCancel(context.WithValue(context.Background(), ctxKey{}, true))
		},
	}
	return ta
}

type ctxKey struct{}

func TestDispatchRunsWithParsedOptions(t *testing.T) {
	ta := newTestApp(t)
	if err := ta.app.Dispatch([]string{"run", "--no-push", "/proj", "--json", "--limit", "5"}); err != nil {
		t.Fatal(err)
	}
	if len(ta.ran) != 1 || ta.ran[0] != "run /proj" || !ta.push.NoPush || ta.push.Limit != 5 || !ta.inv.shared.JSON {
		t.Errorf("ran %v with %+v, shared %+v", ta.ran, ta.push, ta.inv.shared)
	}
	if !ta.inv.IsSet("n") || !ta.inv.IsSet("limit") || !ta.inv.IsSet("json") {
		t.Error("IsSet should know set flags by any of their names")
	}
	if !ta.interrupted {
		t.Error("an Interrupt command should get App.Context's context")
	}
	if ta.stdout.Len()+ta.stderr.Len() != 0 {
		t.Errorf("the dispatcher printed %q %q for a good run", ta.stdout.String(), ta.stderr.String())
	}
}

func TestDispatchAliasAndRunError(t *testing.T) {
	ta := newTestApp(t)
	err := ta.app.Dispatch([]string{"ls"})
	if len(ta.ran) != 1 || ta.ran[0] != "list" {
		t.Errorf("ran %v", ta.ran)
	}
	if err == nil || ExitCode(err) != ExitFailure {
		t.Errorf("err = %v, want the command's own error with exit 1", err)
	}
}

func TestDispatchHelpGoesToStdout(t *testing.T) {
	for _, args := range [][]string{{"run", "-h"}, {"run", "/proj", "--help"}, {"help", "run"}} {
		ta := newTestApp(t)
		if err := ta.app.Dispatch(args); err != nil {
			t.Errorf("%q: err = %v, want nil (exit 0)", args, err)
		}
		out := ta.stdout.String()
		for _, want := range []string{"Usage: prog run [dir] [flags]", "run it", "--no-push", "-n, --limit int", "(default 20)", "--json"} {
			if !strings.Contains(out, want) {
				t.Errorf("%q: help lacks %q:\n%s", args, want, out)
			}
		}
		if len(ta.ran) != 0 || ta.stderr.Len() != 0 {
			t.Errorf("%q: ran %v, stderr %q", args, ta.ran, ta.stderr.String())
		}
	}
	for _, args := range [][]string{{"help"}, {"-h"}, {"--help"}, {"-help"}} {
		ta := newTestApp(t)
		if err := ta.app.Dispatch(args); err != nil || !strings.Contains(ta.stdout.String(), "Release:\n  run [dir]") || !strings.Contains(ta.stdout.String(), "Setup:\n  list, ls") {
			t.Errorf("%q: err %v, stdout:\n%s", args, err, ta.stdout.String())
		}
	}
}

func TestDispatchUsageErrors(t *testing.T) {
	cases := []struct {
		args   []string
		parsed bool   // as UsageFailed should be told
		msg    string // in the error
	}{
		{[]string{"run", "--limit", "x"}, false, "want a whole number"},
		{[]string{"run", "--nope"}, false, `unknown flag --nope (run "prog run -h" for usage, or put -- before text that isn't a flag)`},
		{[]string{"run", "--limt", "5"}, false, "unknown flag --limt; did you mean --limit?"},
		{[]string{"run", "a", "b"}, true, `unexpected argument "b" (usage: prog run [dir] [flags])`},
		{[]string{"merge"}, true, "missing argument (usage: prog merge <pr> [flags])"},
		{[]string{"merge", "12", "--method", "fast"}, true, "bad --method"},
	}
	for _, tc := range cases {
		ta := newTestApp(t)
		err := ta.app.Dispatch(tc.args)
		if ExitCode(err) != ExitUsage || !strings.Contains(err.Error(), tc.msg) {
			t.Errorf("%q: err = %v, want a usage error containing %q", tc.args, err, tc.msg)
		}
		if len(ta.usageFailed) != 1 || ta.usageFailed[0] != tc.parsed {
			t.Errorf("%q: UsageFailed calls %v, want one with parsed=%v", tc.args, ta.usageFailed, tc.parsed)
		}
		if len(ta.ran) != 0 || ta.stdout.Len() != 0 {
			t.Errorf("%q: ran %v, stdout %q", tc.args, ta.ran, ta.stdout.String())
		}
	}
	ta := newTestApp(t)
	if err := ta.app.Dispatch([]string{"merge", "#7", "--method=squash"}); err != nil || ta.merge.pr != "#7" {
		t.Errorf("a valid merge: %v, %+v", err, ta.merge)
	}
}

func TestDispatchNoCommandPrintsHelpToStderr(t *testing.T) {
	ta := newTestApp(t)
	err := ta.app.Dispatch(nil)
	if ExitCode(err) != ExitUsage || !errors.Is(err, ErrShown) {
		t.Errorf("err = %v, want a shown usage error", err)
	}
	if !strings.Contains(ta.stderr.String(), "Usage: prog <command>") || ta.stdout.Len() != 0 {
		t.Errorf("stdout %q stderr %q", ta.stdout.String(), ta.stderr.String())
	}
}

func TestDispatchVersionFlag(t *testing.T) {
	version := cmd("version")
	ran := 0
	version.run = func(context.Context, testInv, any) error { ran++; return nil }
	db := NewGroup(Command[testInv]{Name: "db", Group: "G", Summary: "s"}, cmd("version"))
	db.subs[0].Group = ""
	tab, err := NewTable("prog", []string{"G"}, version, db)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	app := &App[testInv]{Table: tab, Stdout: &out, Stderr: &out}
	for _, arg := range []string{"version", "--version", "-version"} {
		if err := app.Dispatch([]string{arg}); err != nil {
			t.Errorf("%s: %v", arg, err)
		}
	}
	if ran != 3 {
		t.Errorf("the version command ran %d times, want 3", ran)
	}
	if err := app.Dispatch([]string{"--version", "extra"}); ExitCode(err) != ExitUsage {
		t.Errorf("--version extra: err = %v, want a usage error", err)
	}

	if err := app.Dispatch([]string{"db", "--version"}); ExitCode(err) != ExitUsage {
		t.Errorf("db --version: err = %v, want a usage error: only the program has --version", err)
	}

	ta := newTestApp(t)
	if err := ta.app.Dispatch([]string{"--version"}); ExitCode(err) != ExitUsage || !strings.Contains(err.Error(), `unknown command "--version"`) {
		t.Errorf("without a version command: err = %v, want an unknown command", err)
	}
}

func TestDispatchUnknownCommand(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"rnu"}, `unknown command "rnu"; did you mean "run"? (run "prog help" for the list)`},
		{[]string{"xyzzy"}, `unknown command "xyzzy" (run "prog help" for the list)`},
		{[]string{"help", "rnu"}, `unknown command "rnu"; did you mean "run"? (run "prog help" for the list)`},
		{[]string{"help", "run", "extra"}, `unexpected "extra" (usage: prog help [command])`},
		{[]string{"--json=x", "run"}, "flag --json comes before a command; flags go after it (usage: prog <command> [arguments] [flags])"},
	} {
		ta := newTestApp(t)
		err := ta.app.Dispatch(tc.args)
		if ExitCode(err) != ExitUsage || err.Error() != tc.want {
			t.Errorf("%q: err = %v, want a usage error %q", tc.args, err, tc.want)
		}
		if ta.stdout.Len() != 0 {
			t.Errorf("%q: stdout %q, want nothing", tc.args, ta.stdout.String())
		}
	}
}

func TestCheckFindsOptionsThatCannotBind(t *testing.T) {
	if err := newTestApp(t).app.Check(); err != nil {
		t.Errorf("a good app: %v", err)
	}
	type badOpts struct {
		F float64 `flag:"f"`
	}
	bad := NewCommand(Command[testInv]{Name: "bad", Group: "G", Summary: "s"}, badOpts{},
		func(context.Context, testInv, *badOpts) error { return nil })
	tab, err := NewTable("prog", []string{"G"}, cmd("ok"), bad)
	if err != nil {
		t.Fatal(err)
	}
	app := &App[testInv]{Table: tab, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
	if err := app.Check(); err == nil || !strings.Contains(err.Error(), "prog bad: ") {
		t.Errorf("Check() = %v, want an error naming the command", err)
	}
	app.Stdout = nil
	if app.Check() == nil {
		t.Error("Check should refuse a nil Stdout")
	}
}
