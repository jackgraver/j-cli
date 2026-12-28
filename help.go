package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jackgraver/j-cli/flags"
)

// Help is the program's help: Intro, the commands grouped in the table's
// order, then Outro. It's generated from the table, so a command can't be
// missing from it.
//
// For a NewSingle program it's the command's help, or "" if its options can't
// be bound (see Check).
func (a *App[I]) Help() string {
	if c := a.Table.single; c != nil {
		text, _ := a.CommandHelp(c)
		return text
	}
	return a.tableHelp(a.Table, nil)
}

func (a *App[I]) tableHelp(t *Table[I], group *Command[I]) string {
	prog := join(a.Table.Program, t.path)
	var b strings.Builder
	if group == nil && a.Intro != "" {
		b.WriteString(strings.TrimRight(a.Intro, "\n") + "\n\n")
	}
	fmt.Fprintf(&b, "Usage: %s <command> [arguments] [flags]\n", prog)
	if group != nil {
		writeAbout(&b, group)
	}

	// One column width for every section, so the summaries line up; a
	// command too long for it gets its summary on the next line rather
	// than pushing every other one across the screen.
	width := 0
	for _, c := range t.Commands {
		if n := len(commandColumn(c)); n <= maxColumnWidth {
			width = max(width, n)
		}
	}
	for _, g := range t.Groups {
		var lines []string
		for _, c := range t.Commands {
			if c.Group != g {
				continue
			}
			if col := commandColumn(c); len(col) > width {
				lines = append(lines, "  "+col, fmt.Sprintf("  %-*s  %s", width, "", listSummary(c)))
			} else {
				lines = append(lines, fmt.Sprintf("  %-*s  %s", width, col, listSummary(c)))
			}
		}
		if g == "" {
			g = "Commands"
		}
		if len(lines) > 0 {
			fmt.Fprintf(&b, "\n%s:\n%s\n", g, strings.Join(lines, "\n"))
		}
	}
	if group == nil && a.Outro != "" {
		b.WriteString("\n" + strings.TrimRight(a.Outro, "\n") + "\n")
	}
	fmt.Fprintf(&b, "\nRun \"%s <command> -h\" (or \"%s <command>\") for a command's flags.\n", prog, join(a.Table.Program, "help", t.path))
	if group == nil {
		b.WriteString(a.guidePointer())
	}
	return b.String()
}

// guidePointer sends agents that start at the program's help to its guide, or
// is "" if it has none.
func (a *App[I]) guidePointer() string {
	c := a.guide()
	if c == nil {
		return ""
	}
	line := join(a.Table.Program, "guide")
	// Options that can't be bound are Check's to report.
	bound, _ := a.Flags(c)
	if slices.ContainsFunc(bound, func(f flags.Flag) bool { return slices.Contains(f.Names, "short") }) {
		line += " --short"
	}
	return fmt.Sprintf("AI agents: run \"%s\" first.\n", line)
}

const maxColumnWidth = 28

func commandColumn[I any](c *Command[I]) string {
	s := strings.Join(c.names(), ", ")
	if c.subs != nil {
		s += " <command>"
	}
	if c.Args != "" {
		s += " " + c.Args
	}
	return s
}

// listSummary is c's summary, naming a group's commands too so that one look
// at the program's help finds them.
func listSummary[I any](c *Command[I]) string {
	if c.subs == nil {
		return c.Summary
	}
	names := make([]string, len(c.subs))
	for i, sub := range c.subs {
		names[i] = sub.Name
	}
	return c.Summary + " (" + strings.Join(names, ", ") + ")"
}

// CommandHelp is c's help: its usage line, summary, details, aliases and every
// flag it takes with its description and default, or a group's commands.
func (a *App[I]) CommandHelp(c *Command[I]) (string, error) {
	if c.table != nil {
		return a.tableHelp(c.table, c), nil
	}
	flags, err := a.Flags(c)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Usage: %s\n", synopsis(a.Table.Program, c, len(flags) > 0))
	writeAbout(&b, c)
	if len(flags) > 0 {
		b.WriteString("\nFlags:\n")
		for _, f := range flags {
			fmt.Fprintf(&b, "  %s\n        %s\n", f.Synopsis(), f.Description())
		}
	}
	return b.String(), nil
}

func writeAbout[I any](b *strings.Builder, c *Command[I]) {
	fmt.Fprintf(b, "\n%s\n", c.Summary)
	if c.Details != "" {
		fmt.Fprintf(b, "\n%s\n", strings.Trim(c.Details, "\n"))
	}
	if len(c.Aliases) > 0 {
		fmt.Fprintf(b, "\nAliases: %s\n", strings.Join(c.Aliases, ", "))
	}
}

// synopsis is c's usage line: "prog logs <run-id|name> [flags]". Flags come
// first for a command that ends in free text, where they'd be text.
func synopsis[I any](program string, c *Command[I], hasFlags bool) string {
	s := join(program, c.Path())
	if hasFlags && c.TextAfter > 0 {
		s += " [flags]"
	}
	if c.Args != "" {
		s += " " + c.Args
	}
	if hasFlags && c.TextAfter == 0 {
		s += " [flags]"
	}
	return s
}
