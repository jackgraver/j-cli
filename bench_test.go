package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
)

type benchOpts struct {
	Project string `flag:"project,p" help:"project"`
	Status  string `flag:"status,s" help:"status"`
	Limit   int    `flag:"n,limit" help:"at most"`
	JSON    bool   `flag:"json" help:"print JSON"`
	All     bool   `flag:"all,a" help:"everything"`
}

// benchApp is a program of 30 commands, about the size of the largest j-* tool.
func benchApp(b *testing.B) *App[*Call] {
	b.Helper()
	cmds := make([]*Command[*Call], 30)
	for i := range cmds {
		cmds[i] = NewCommand(Command[*Call]{
			Name: fmt.Sprintf("command%d", i), Aliases: []string{fmt.Sprintf("c%d", i)},
			Group: "G", Summary: "does a thing", Args: "[arg]...", MaxArgs: Unlimited,
		}, benchOpts{Limit: 20}, func(context.Context, *Call, *benchOpts) error { return nil })
	}
	table, err := NewTable("prog", []string{"G"}, cmds...)
	if err != nil {
		b.Fatal(err)
	}
	return &App[*Call]{Table: table, Stdout: io.Discard, Stderr: io.Discard,
		Shared: func(_ *Command[*Call], c *Call) (*Call, []any) { return c, nil }}
}

func BenchmarkNewTable(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		benchApp(b)
	}
}

func BenchmarkDispatch(b *testing.B) {
	for name, args := range map[string][]string{
		"run":             {"command29", "a", "--project", "x", "-n", "5", "b", "--json"},
		"10000 arguments": append([]string{"command29"}, strings.Fields(strings.Repeat("word ", 10000))...),
		"command help":    {"command29", "-h"},
		"program help":    {"help"},
		"bad flag":        {"command29", "--nope"},
		"typo":            {"comand29"},
		"100 kB typo":     {strings.Repeat("x", 100_000)},
	} {
		b.Run(name, func(b *testing.B) {
			app := benchApp(b)
			b.ReportAllocs()
			for b.Loop() {
				_ = app.Dispatch(args)
			}
		})
	}
}
