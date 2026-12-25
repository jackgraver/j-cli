package output

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	cli "github.com/jackgraver/j-cli"
)

type invocation struct {
	*cli.Call
	out Flag
}

type notFound struct{}

func (notFound) Error() string { return "no ticket <x>" }
func (notFound) Kind() string  { return "not_found" }

func TestErrors(t *testing.T) {
	for _, tc := range []struct{ args, stdout, stderr string }{
		{"show", "", "prog: no ticket <x> (run y)\n"},
		{"show -o json", `{"status":"error","kind":"not_found","error":"no ticket <x> (run y)","hint":"run y","exit_code":1}`, ""},
		{"show --nope -o json", `{"status":"error","kind":"usage","error":"unknown flag --nope (run \"prog show -h\" for usage)","hint":"run \"prog show -h\" for usage","exit_code":2}`, ""},
		{"nope -o=json", `{"status":"error","kind":"usage","error":"unknown command \"nope\" (run \"prog help\" for the list)","hint":"run \"prog help\" for the list","exit_code":2}`, ""},
		{"show -o xml", "", "prog: -o \"xml\": use text or json\n"},
	} {
		table, err := cli.NewTable("prog", []string{"G"},
			cli.NewCommand(cli.Command[*invocation]{Name: "show", Group: "G", Summary: "show it"}, struct{}{},
				func(context.Context, *invocation, *struct{}) error { return cli.WithHint(notFound{}, "run y") }))
		if err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		app := &cli.App[*invocation]{
			Table: table, Stdout: &stdout, Stderr: &stderr,
			Shared: func(_ *cli.Command[*invocation], c *cli.Call) (*invocation, []any) {
				inv := &invocation{Call: c}
				return inv, []any{&inv.out}
			},
			Validate: func(inv *invocation) error { return inv.out.Check() },
			OnError:  Errors(AskedForJSON),
		}
		app.Run(strings.Fields(tc.args))
		if got := strings.TrimSpace(stdout.String()); got != tc.stdout || stderr.String() != tc.stderr {
			t.Errorf("%q:\nstdout %s\n  want %s\nstderr %q\n  want %q", tc.args, got, tc.stdout, stderr.String(), tc.stderr)
		}
	}
}

func TestErrorKinds(t *testing.T) {
	boom := errors.New("boom")
	for want, err := range map[string]error{
		"failed":      boom,
		"usage":       cli.UsageError(boom),
		"config":      cli.ConfigError(boom),
		"interrupted": &cli.ExitError{Code: 130, Err: cli.ErrInterrupted},
	} {
		if got := ErrorOf(err).Kind; got != want {
			t.Errorf("%v: kind %q, want %q", err, got, want)
		}
	}
}
