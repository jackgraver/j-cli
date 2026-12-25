//go:build unix

package cli

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"strings"
	"syscall"
	"testing"
)

func TestRunReportsErrors(t *testing.T) {
	for args, want := range map[string]struct {
		code   int
		stderr string
	}{
		"show":       {ExitOK, ""},
		"show -h":    {ExitOK, ""},
		"show extra": {ExitUsage, "prog: unexpected argument \"extra\" (usage: prog show [flags])\n"},
	} {
		app, _, stderr := newTreeApp(t, nil)
		if code := app.Run(strings.Fields(args)); code != want.code || stderr.String() != want.stderr {
			t.Errorf("%q: exit %d, stderr %q; want %d %q", args, code, stderr, want.code, want.stderr)
		}
	}
}

func TestRunLeavesShownErrorsAlone(t *testing.T) {
	version := cmd("x")
	version.run = func(context.Context, testInv, any) error {
		return errors.Join(ConfigError(errors.New("boom")), ErrShown)
	}
	tab, err := NewTable("prog", []string{"G"}, version)
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	app := &App[testInv]{Table: tab, Stdout: &stderr, Stderr: &stderr, OnError: func(Failure) { t.Error("reported again") }}
	if code := app.Run([]string{"x"}); code != ExitConfig || stderr.Len() != 0 {
		t.Errorf("exit %d, printed %q; want the error's code and nothing", code, stderr.String())
	}
}

func TestFailureFlags(t *testing.T) {
	for _, tc := range []struct {
		args string
		env  map[string]string
		want map[string]string
	}{
		{"show --nope --step 3", nil, map[string]string{"step": "3"}},
		{"show --step", nil, map[string]string{"step": "true"}},
		{"show --step=x", nil, map[string]string{"step": "x"}},
		{"show x", map[string]string{"STEP": "4"}, map[string]string{"step": "4"}},
		{"show x --token t", map[string]string{"TOKEN": "t"}, map[string]string{}},
		{"show x -- --step 3", nil, map[string]string{}},
		{"sub note --nope 1.2 --step 3", nil, map[string]string{}},
		{"nope -o json --all", nil, map[string]string{"o": "json", "all": "true"}},
	} {
		app, _, _ := newTreeApp(t, tc.env)
		var got map[string]string
		app.OnError = func(f Failure) { got = f.Flags }
		app.Run(strings.Fields(tc.args))
		if got == nil || !maps.Equal(got, tc.want) {
			t.Errorf("%q: got %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestSignalStopsTheCommand(t *testing.T) {
	configErr := ConfigError(errors.New("boom"))
	for name, tc := range map[string]struct {
		signal syscall.Signal
		result func(context.Context) error
		want   int
	}{
		"SIGINT":            {syscall.SIGINT, context.Context.Err, 130},
		"SIGTERM":           {syscall.SIGTERM, context.Context.Err, 143},
		"finished anyway":   {syscall.SIGINT, func(context.Context) error { return nil }, ExitOK},
		"its own exit code": {syscall.SIGINT, func(context.Context) error { return configErr }, ExitConfig},
	} {
		c := cmd("x")
		c.Interrupt = true
		c.run = func(ctx context.Context, _ testInv, _ any) error {
			if err := syscall.Kill(syscall.Getpid(), tc.signal); err != nil {
				t.Fatal(err)
			}
			<-ctx.Done()
			return tc.result(ctx)
		}
		tab, err := NewTable("prog", []string{"G"}, c)
		if err != nil {
			t.Fatal(err)
		}
		app := &App[testInv]{Table: tab, Context: SignalContext}
		err = app.Dispatch([]string{"x"})
		if ExitCode(err) != tc.want || (tc.want > 128) != errors.Is(err, ErrInterrupted) {
			t.Errorf("%s: err = %v, exit %d; want exit %d", name, err, ExitCode(err), tc.want)
		}
	}
}
