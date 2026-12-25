package cli

import "github.com/jackgraver/j-cli/flags"

// Reference describes every command of a program, from the table that
// dispatches them: it can't mention a flag the program doesn't have, or miss
// one it does.
type Reference struct {
	Program  string             `json:"program"`
	Commands []CommandReference `json:"commands"`
}

// CommandReference is one command that can be run.
type CommandReference struct {
	// Command is its path, "project area add", and Usage the whole line.
	Command string   `json:"command"`
	Usage   string   `json:"usage"`
	Summary string   `json:"summary"`
	Aliases []string `json:"aliases,omitempty"`
	// Group is the section of the program's help it's under.
	Group string       `json:"group,omitempty"`
	Flags []flags.Flag `json:"flags,omitempty"`
}

// Reference describes a's commands, in the order help lists them. An error
// means a command's options can't be bound.
func (a *App[I]) Reference() (Reference, error) {
	ref := Reference{Program: a.Table.Program}
	for _, group := range a.Table.Groups {
		for _, top := range a.Table.Commands {
			if top.Group != group {
				continue
			}
			commands := []*Command[I]{top}
			if top.table != nil {
				commands = top.table.All()
			}
			for _, c := range commands {
				bound, err := a.Flags(c)
				if err != nil {
					return Reference{}, err
				}
				ref.Commands = append(ref.Commands, CommandReference{
					Command: c.Path(), Usage: synopsis(a.Table.Program, c, len(bound) > 0),
					Summary: c.Summary, Aliases: c.Aliases, Group: group, Flags: bound,
				})
			}
		}
	}
	return ref, nil
}

// Reference describes the program the call is to, for a command that prints
// documentation.
func (c *Call) Reference() (Reference, error) { return c.reference() }

// Caller is an invocation type that embeds *Call, for commands written to
// work in any program (see package guide).
type Caller interface{ CLICall() *Call }

// CLICall returns c. An invocation type that embeds *Call gets it too, which
// makes it a Caller.
func (c *Call) CLICall() *Call { return c }
