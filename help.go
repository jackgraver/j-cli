package cli

import (
	"fmt"
	"strings"

	"github.com/jackgraver/j-cli/internal/suggest"
)

// Help is the program's help: Intro, the commands grouped in the table's
// order, then Outro. It's generated from the table, so a command can't be
// missing from it.
func (a *App[I]) Help() string {
	t := a.Table
	var b strings.Builder
	if a.Intro != "" {
		b.WriteString(strings.TrimRight(a.Intro, "\n") + "\n\n")
	}
	fmt.Fprintf(&b, "Usage: %s <command> [arguments] [flags]\n", t.Program)

	// One column width for every group, so the summaries line up; a
	// command too long for it gets its summary on the next line rather
	// than pushing every other one across the screen.
	width := 0
	for _, c := range t.Commands {
		if n := len(commandColumn(c)); n <= maxColumn {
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
				lines = append(lines, "  "+col, fmt.Sprintf("  %-*s  %s", width, "", c.Summary))
			} else {
				lines = append(lines, fmt.Sprintf("  %-*s  %s", width, col, c.Summary))
			}
		}
		if len(lines) > 0 {
			fmt.Fprintf(&b, "\n%s:\n%s\n", g, strings.Join(lines, "\n"))
		}
	}
	if a.Outro != "" {
		b.WriteString("\n" + strings.TrimRight(a.Outro, "\n") + "\n")
	}
	fmt.Fprintf(&b, "\nRun \"%s <command> -h\" (or \"%s help <command>\") for a command's flags.\n", t.Program, t.Program)
	return b.String()
}

// maxColumn is the widest the command column of the program's help gets.
const maxColumn = 28

// commandColumn is a command as the program's help lists it: its names
// and positionals, "remove, rm <name>".
func commandColumn[I any](c *Command[I]) string {
	s := strings.Join(c.names(), ", ")
	if c.Args != "" {
		s += " " + c.Args
	}
	return s
}

// CommandHelp is c's help: its usage line, summary, aliases and every
// flag it takes with its description and default.
func (a *App[I]) CommandHelp(c *Command[I]) (string, error) {
	flags, err := a.Flags(c)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Usage: %s\n\n%s\n", synopsis(a.Table.Program, c, len(flags) > 0), c.Summary)
	if len(c.Aliases) > 0 {
		fmt.Fprintf(&b, "\nAliases: %s\n", strings.Join(c.Aliases, ", "))
	}
	if len(flags) > 0 {
		b.WriteString("\nFlags:\n")
		for _, f := range flags {
			help := f.Help
			if f.Default != "" {
				help += " (default " + f.Default + ")"
			}
			fmt.Fprintf(&b, "  %s\n        %s\n", f.Synopsis(), help)
		}
	}
	return b.String(), nil
}

// synopsis is c's usage line: "prog logs <run-id|name> [flags]".
func synopsis[I any](program string, c *Command[I], hasFlags bool) string {
	s := program + " " + c.Name
	if c.Args != "" {
		s += " " + c.Args
	}
	if hasFlags {
		s += " [flags]"
	}
	return s
}

// Suggest is the command name closest to a mistyped one, for "did you
// mean", or "" if nothing is close.
func (t *Table[I]) Suggest(typed string) string {
	names := make([][]string, len(t.Commands))
	for i, c := range t.Commands {
		names[i] = c.names()
	}
	return suggest.Closest(typed, names)
}
