package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jackgraver/j-cli/internal/suggest"
)

// Table is a binary's commands, in the order help lists them. Make one with
// NewTable or NewSingle.
type Table[I any] struct {
	// Program is the binary's name, as usage lines spell it.
	Program string
	// Groups orders the help's sections; every command's Group must be
	// one of them.
	Groups   []string
	Commands []*Command[I]
	index    map[string]*Command[I]
	// path is the group this is the table of, "" for the program's.
	path string
	// single is the command of a NewSingle table.
	single *Command[I]
}

// NewTable indexes commands and those in their groups, refusing a name or
// alias used twice in one place or that can't be typed as one, a command
// without a name or summary, positionals that Args and MaxArgs disagree on,
// a group that takes anything itself, and a Group help wouldn't list.
func NewTable[I any](program string, groups []string, commands ...*Command[I]) (*Table[I], error) {
	return newTable(program, "", groups, commands)
}

// NewSingle is the table of a program that is one command, run without
// naming it: "prog [path...] [flags]". Every word is an argument, "help" and
// "version" included; only -h and --help print help. command has no Name,
// Aliases or Group.
func NewSingle[I any](program string, command *Command[I]) (*Table[I], error) {
	if command.Name != "" || len(command.Aliases) > 0 || command.Group != "" || command.subs != nil {
		return nil, fmt.Errorf("%s: a program's single command has no Name, Aliases, Group or commands of its own", program)
	}
	named := *command
	named.Name = program
	if err := named.check([]string{""}); err != nil {
		return nil, fmt.Errorf("%s: %w", program, err)
	}
	return &Table[I]{Program: program, Groups: []string{""}, Commands: []*Command[I]{command}, single: command}, nil
}

func newTable[I any](program, path string, groups []string, commands []*Command[I]) (*Table[I], error) {
	t := &Table[I]{Program: program, Groups: groups, Commands: commands, index: make(map[string]*Command[I], 2*len(commands)), path: path}
	for _, c := range commands {
		c.path = join(path, c.Name)
		if err := c.check(groups); err != nil {
			return nil, fmt.Errorf("%s %s: %w", program, c.path, err)
		}
		for _, n := range c.names() {
			if n == "" || n[0] == '-' || strings.ContainsAny(n, " \t\n") {
				return nil, fmt.Errorf("%s %s: bad command name %q", program, c.path, n)
			}
			if other, dup := t.index[n]; dup {
				return nil, fmt.Errorf("%s: %q names both %s and %s", program, n, other.path, c.path)
			}
			if isHelpWord(n) {
				return nil, fmt.Errorf("%s: %q is reserved for help", program, join(path, n))
			}
			t.index[n] = c
		}
		if c.subs != nil {
			var err error
			if c.table, err = newTable(program, c.path, groupsInOrder(c.subs), c.subs); err != nil {
				return nil, err
			}
		}
	}
	return t, nil
}

func (c *Command[I]) check(groups []string) error {
	switch {
	case c.Name == "" || c.Summary == "":
		return fmt.Errorf("command %q needs a name and a summary", c.Name)
	case !slices.Contains(groups, c.Group):
		return fmt.Errorf("group %q is not one of %q", c.Group, groups)
	case c.subs != nil:
		if len(c.subs) == 0 {
			return fmt.Errorf("the group has no commands")
		}
		if c.Args != "" || c.MinArgs != 0 || c.MaxArgs != 0 || c.TextAfter != 0 || c.WrapsProgram || c.Shared != 0 || c.Interrupt || c.Complete != nil {
			return fmt.Errorf("a group takes no arguments, Shared, Interrupt or Complete: set them on its commands")
		}
		return nil
	case c.run == nil:
		return fmt.Errorf("not made with NewCommand or NewGroup")
	case c.MaxArgs < c.MinArgs:
		return fmt.Errorf("MaxArgs %d < MinArgs %d", c.MaxArgs, c.MinArgs)
	case (c.Args == "") != (c.MaxArgs == 0):
		return fmt.Errorf("Args %q doesn't match MaxArgs %d", c.Args, c.MaxArgs)
	case c.TextAfter < 0 || c.TextAfter > 0 && c.MaxArgs != Unlimited:
		return fmt.Errorf("TextAfter %d needs to be positive and MaxArgs Unlimited", c.TextAfter)
	case c.WrapsProgram && c.TextAfter == 0:
		return fmt.Errorf("WrapsProgram needs TextAfter: the number of arguments up to and including the program")
	}
	return nil
}

func groupsInOrder[I any](commands []*Command[I]) []string {
	var groups []string
	for _, c := range commands {
		if !slices.Contains(groups, c.Group) {
			groups = append(groups, c.Group)
		}
	}
	return groups
}

// Lookup finds a command by its name or an alias. "--version" finds the
// program's version command, if it has one.
func (t *Table[I]) Lookup(name string) (*Command[I], bool) {
	c, ok := t.index[name]
	if !ok && t.path == "" && (name == "--version" || name == "-version") {
		c, ok = t.index["version"]
	}
	return c, ok
}

// All returns every command that can be run, those in groups included, in
// the order help lists them.
func (t *Table[I]) All() []*Command[I] {
	var all []*Command[I]
	for _, c := range t.Commands {
		if c.table != nil {
			all = append(all, c.table.All()...)
		} else {
			all = append(all, c)
		}
	}
	return all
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

// elsewhere finds the commands that words name if typed in another group:
// "area add" when it's "project area add".
func (t *Table[I]) elsewhere(words []string) []string {
	var paths []string
	for _, c := range t.Commands {
		if slices.Contains(c.names(), words[0]) {
			paths = append(paths, c.descend(words[1:]).path)
		}
		if c.table != nil {
			paths = append(paths, c.table.elsewhere(words)...)
		}
	}
	return paths
}

func (c *Command[I]) descend(words []string) *Command[I] {
	for c.table != nil && len(words) > 0 {
		next, ok := c.table.index[words[0]]
		if !ok {
			break
		}
		c, words = next, words[1:]
	}
	return c
}

func join(words ...string) string {
	return strings.Join(slices.DeleteFunc(words, func(w string) bool { return w == "" }), " ")
}

func isHelpWord(s string) bool { return s == "help" || s == "-h" || s == "--help" || s == "-help" }
