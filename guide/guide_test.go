package guide

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	cli "github.com/jackgraver/j-cli"
)

const text = "# prog\n\nIntro.\n\n## Short version\n\nDo this.\n\n## More\n\nDetails.\n"

type opts struct {
	Limit int    `flag:"n,limit" help:"at most"`
	Token string `flag:"token" env:"TOKEN" secret:"true" help:"bearer token"`
}

func run(t *testing.T, args ...string) (string, int) {
	t.Helper()
	type command = cli.Command[*cli.Call]
	nothing := func(context.Context, *cli.Call, *opts) error { return nil }
	defaults := opts{Limit: 5, Token: "hunter2"}
	table, err := cli.NewTable("prog", []string{"Main", "Help"},
		Command(command{Group: "Help"}, Doc{Text: text, Version: "v9"}),
		cli.NewGroup(command{Name: "area", Group: "Main", Summary: "areas"},
			cli.NewCommand(command{Name: "list", Aliases: []string{"ls"}, Summary: "list areas"}, defaults, nothing)),
	)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	app := &cli.App[*cli.Call]{Table: table, Stdout: &out, Stderr: &out}
	code := app.Run(append([]string{"guide"}, args...))
	return out.String(), code
}

func TestGuide(t *testing.T) {
	want := "<!-- prog v9 -->\n" + text + `
## Command reference

Generated from this binary's command table: every command and flag it has.

### Main

` + "`prog area list [flags]`: list areas (alias `ls`)" + `

` + "- `-n, --limit int`: at most (default 5)\n- `--token string`: bearer token [$TOKEN]" + `

### Help

` + "`prog guide [flags]`: print the operating guide for AI agents (matches this version)" + `

` + "- `--short`: print only the summary at the top of the guide\n- `--json`: print only the command reference, as JSON\n"
	if got, code := run(t); code != 0 || got != want {
		t.Errorf("exit %d, got:\n%s\nwant:\n%s", code, got, want)
	}
}

func TestGuideShort(t *testing.T) {
	want := "<!-- prog v9 -->\n# prog\n\nIntro.\n\n## Short version\n\nDo this.\n\n"
	if got, code := run(t, "--short"); code != 0 || got != want {
		t.Errorf("exit %d, got:\n%s", code, got)
	}
	if noShort := "# prog\n\n## More\n"; Short(noShort) != noShort {
		t.Error("a guide with no short version should be printed whole")
	}
	if _, code := run(t, "--short", "--json"); code != cli.ExitUsage {
		t.Errorf("--short --json: exit %d, want a usage error", code)
	}
}

func TestGuideJSON(t *testing.T) {
	out, code := run(t, "--json")
	var ref cli.Reference
	if err := json.Unmarshal([]byte(out), &ref); err != nil || code != 0 {
		t.Fatalf("exit %d, %v:\n%s", code, err, out)
	}
	list := ref.Commands[0]
	if ref.Program != "prog" || list.Command != "area list" || list.Flags[0].Default != "5" || list.Flags[1].Env != "TOKEN" {
		t.Errorf("got %+v", ref)
	}
	if strings.Contains(out, "hunter2") {
		t.Error("the reference shows a secret's default")
	}
}

func TestDocCheck(t *testing.T) {
	if err := (Doc{Text: text}).Check(); err != nil {
		t.Error(err)
	}
	for in, want := range map[string]string{
		" \n":                          "empty",
		"# prog\n\n## More\n":          "no short version",
		"# prog\n\n## Short version\n": "no short version",
		"# prog\n\n## Short version\n## More\n\nDetails.\n": "no short version",
	} {
		if err := (Doc{Text: in}).Check(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", in, err, want)
		}
	}
}

func TestHelpPointsToGuide(t *testing.T) {
	table, err := cli.NewTable("prog", []string{"Help"}, Command(cli.Command[*cli.Call]{Group: "Help"}, Doc{Text: text}))
	if err != nil {
		t.Fatal(err)
	}
	app := &cli.App[*cli.Call]{Table: table}
	if err := app.Check(); err != nil {
		t.Error(err)
	}
	if help := app.Help(); !strings.HasSuffix(help, "\nAI agents: run \"prog guide --short\" first.\n") {
		t.Errorf("got:\n%s", help)
	}
}
