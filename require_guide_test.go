package cli

import (
	"context"
	"strings"
	"testing"
)

func guideTestApp(t *testing.T, commands ...*Command[*Call]) *App[*Call] {
	t.Helper()
	table, err := NewTable("prog", []string{""}, commands...)
	if err != nil {
		t.Fatal(err)
	}
	return &App[*Call]{Table: table}
}

func plainCommand(name string) *Command[*Call] {
	return NewCommand(Command[*Call]{Name: name, Summary: "s"}, struct{}{},
		func(context.Context, *Call, *struct{}) error { return nil })
}

func TestCheckWantsGuide(t *testing.T) {
	group := func(name, sub string) *Command[*Call] {
		return NewGroup(Command[*Call]{Name: name, Summary: "s"}, plainCommand(sub))
	}
	for name, app := range map[string]*App[*Call]{
		"none":    guideTestApp(t, plainCommand("run")),
		"nested":  guideTestApp(t, group("area", "guide")),
		"a group": guideTestApp(t, group("guide", "show")),
	} {
		err := app.Check()
		if err == nil || !strings.Contains(err.Error(), "prog has no guide command (add guide.Command") {
			t.Errorf("%s: Check() = %v", name, err)
		}
		if strings.Contains(app.Help(), "AI agents") {
			t.Errorf("%s: help points to a guide that isn't there", name)
		}
		app.NoGuide = "a daemon"
		if err := app.Check(); err != nil {
			t.Errorf("%s, with NoGuide: %v", name, err)
		}
	}
}

func TestHandwrittenGuide(t *testing.T) {
	app := guideTestApp(t, plainCommand("guide"), NewGroup(Command[*Call]{Name: "area", Summary: "s"}, plainCommand("list")))
	if err := app.Check(); err != nil {
		t.Error(err)
	}
	if help := app.Help(); !strings.HasSuffix(help, "\nAI agents: run \"prog guide\" first.\n") {
		t.Errorf("want no --short, which it doesn't have; got:\n%s", help)
	}
	area, _ := app.Table.Lookup("area")
	if help, err := app.CommandHelp(area); err != nil || strings.Contains(help, "AI agents") {
		t.Errorf("a group's help should leave it out: %v\n%s", err, help)
	}
}
