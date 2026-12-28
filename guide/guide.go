// Package guide makes the guide command that App.Check wants: it prints a
// program's operating guide for AI agents, embedded in the binary so that it
// matches the installed version, followed by a reference generated from the
// command table.
package guide

import (
	"context"
	"errors"
	"fmt"
	"strings"

	cli "github.com/jackgraver/j-cli"
	"github.com/jackgraver/j-cli/output"
)

// Doc is a program's guide.
type Doc struct {
	// Text is the guide, in Markdown. Short finds its summary.
	Text string
	// Version is the version stamped into the build, or "" (see
	// cli.Version).
	Version string
}

// Check reports a guide that is empty or has no short version, for which
// --short would print the whole guide. Call it from a test.
func (d Doc) Check() error {
	if strings.TrimSpace(d.Text) == "" {
		return errors.New("the guide is empty")
	}
	_, after, found := strings.Cut(d.Text, shortHeading)
	section, _, _ := strings.Cut("\n"+after, "\n## ")
	if !found || strings.TrimSpace(section) == "" {
		return cli.WithHint(errors.New("the guide has no short version"),
			`put what an agent needs first under a "## Short version" heading`)
	}
	return nil
}

type options struct {
	Short bool `flag:"short" help:"print only the summary at the top of the guide"`
	JSON  bool `flag:"json" help:"print only the command reference, as JSON"`
}

// Command makes the guide command. c places it in the table; an empty Name
// or Summary gets a default. A program that wants other flags can make its
// own command from Short, Reference and cli.Call.Reference.
func Command[I cli.Caller](c cli.Command[I], doc Doc) *cli.Command[I] {
	if c.Name == "" {
		c.Name = "guide"
	}
	if c.Summary == "" {
		c.Summary = "print the operating guide for AI agents (matches this version)"
	}
	return cli.NewCommand(c, options{}, func(_ context.Context, inv I, o *options) error {
		call := inv.CLICall()
		if o.Short && o.JSON {
			return cli.UsageError(errors.New("--short and --json can't be combined"))
		}
		header := fmt.Sprintf("<!-- %s %s -->\n", call.Program, cli.Version(doc.Version))
		if o.Short {
			_, err := fmt.Fprint(call.Stdout, header, Short(doc.Text))
			return err
		}
		ref, err := call.Reference()
		if err != nil {
			return err
		}
		if o.JSON {
			return output.JSON(call.Stdout, ref)
		}
		_, err = fmt.Fprint(call.Stdout, header, strings.TrimRight(doc.Text, "\n"), "\n\n", Reference(ref))
		return err
	})
}

const shortHeading = "\n## Short version\n"

// Short is the start of a guide up to the end of its "## Short version"
// section, or the whole guide if it has none.
func Short(text string) string {
	start := strings.Index(text, shortHeading)
	if start < 0 {
		return text
	}
	body := start + len(shortHeading)
	if end := strings.Index(text[body:], "\n## "); end >= 0 {
		return text[:body+end+1]
	}
	return text
}

// Reference is ref as a Markdown section for the end of a guide.
func Reference(ref cli.Reference) string {
	var b strings.Builder
	b.WriteString("## Command reference\n\nGenerated from this binary's command table: every command and flag it has.\n")
	group := ""
	for _, c := range ref.Commands {
		if c.Group != group {
			group = c.Group
			fmt.Fprintf(&b, "\n### %s\n", group)
		}
		fmt.Fprintf(&b, "\n`%s`: %s", c.Usage, c.Summary)
		if len(c.Aliases) > 0 {
			fmt.Fprintf(&b, " (alias `%s`)", strings.Join(c.Aliases, "`, `"))
		}
		b.WriteString("\n")
		if len(c.Flags) > 0 {
			b.WriteString("\n")
		}
		for _, f := range c.Flags {
			fmt.Fprintf(&b, "- `%s`: %s\n", f.Synopsis(), f.Description())
		}
	}
	return b.String()
}
