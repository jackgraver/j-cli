package cli

import (
	"context"
	"strings"
	"testing"
)

type testInv struct{}

type noOpts struct{}

func cmd(name string, aliases ...string) *Command[testInv] {
	return NewCommand(Command[testInv]{Name: name, Aliases: aliases, Group: "G", Summary: "does " + name}, noOpts{},
		func(context.Context, testInv, *noOpts) error { return nil })
}

func TestNewTableRejectsBadTables(t *testing.T) {
	noGroup := cmd("x")
	noGroup.Group = "Other"
	badArgs := cmd("x")
	badArgs.Args, badArgs.MinArgs, badArgs.MaxArgs = "<a> <b>", 2, 1
	noMax := cmd("x")
	noMax.Args = "[name]"
	noArgs := cmd("x")
	noArgs.MaxArgs = 1
	textAfter1Max2 := cmd("x")
	textAfter1Max2.Args, textAfter1Max2.MaxArgs, textAfter1Max2.TextAfter = "<a> <text>", 2, 1
	wrapsNoText := cmd("x")
	wrapsNoText.Args, wrapsNoText.MaxArgs, wrapsNoText.WrapsProgram = "<program>...", Unlimited, true
	for name, cmds := range map[string][]*Command[testInv]{
		"duplicate name":        {cmd("run"), cmd("run")},
		"alias names a command": {cmd("list", "ls"), cmd("ls")},
		"duplicate alias":       {cmd("list", "ls"), cmd("lsx", "ls")},
		"reserved help":         {cmd("x", "help")},
		"unknown group":         {noGroup},
		"no summary":            {NewCommand(Command[testInv]{Name: "x", Group: "G"}, noOpts{}, func(context.Context, testInv, *noOpts) error { return nil })},
		"not from NewCommand":   {{Name: "x", Group: "G", Summary: "s"}},
		"max below min":         {badArgs},
		"Args but no MaxArgs":   {noMax},
		"MaxArgs but no Args":   {noArgs},
		"name like a flag":      {cmd("--x")},
		"alias with a space":    {cmd("x", "a b")},
		"empty alias":           {cmd("x", "")},
		"text without a limit":  {textAfter1Max2},
		"program without text":  {wrapsNoText},
		"empty group":           {NewGroup(Command[testInv]{Name: "x", Group: "G", Summary: "s"})},
		"group with arguments":  {NewGroup(Command[testInv]{Name: "x", Group: "G", Summary: "s", Args: "[a]", MaxArgs: 1}, cmd("y"))},
		"group with a program":  {NewGroup(Command[testInv]{Name: "x", Group: "G", Summary: "s", WrapsProgram: true}, cmd("y"))},
		"group with Shared":     {NewGroup(Command[testInv]{Name: "x", Group: "G", Summary: "s", Shared: 1}, cmd("y"))},
		"duplicate in a group":  {NewGroup(Command[testInv]{Name: "x", Group: "G", Summary: "s"}, cmd("y"), cmd("z", "y"))},
	} {
		if _, err := NewTable("prog", []string{"G"}, cmds...); err == nil {
			t.Errorf("%s: NewTable accepted it", name)
		} else if !strings.HasPrefix(err.Error(), "prog") {
			t.Errorf("%s: error %q doesn't name the program", name, err)
		}
	}
}

func TestNewCommandGivesEachRunFreshDefaults(t *testing.T) {
	type opts struct{ N int }
	var seen []int
	c := NewCommand(Command[testInv]{Name: "x"}, opts{N: 20}, func(_ context.Context, _ testInv, o *opts) error {
		seen = append(seen, o.N)
		o.N = 99
		return nil
	})
	for range 2 {
		if err := c.run(context.Background(), testInv{}, c.newOpts()); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 2 || seen[0] != 20 || seen[1] != 20 {
		t.Errorf("runs saw %v, want the default 20 both times", seen)
	}
}
