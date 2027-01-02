package cli

import (
	"context"
	"io"
)

// Command describes one subcommand: what it's called, where it sits in
// the help and what it takes. Each binary lists its commands in a Table,
// which is the only place a command has to be added.
//
// I is the binary's invocation type, what every command of that binary
// receives besides its own options (see App).
type Command[I any] struct {
	// Name is what the user types; Aliases are other spellings of it.
	Name    string
	Aliases []string
	// Group is the help section the command is listed under. Commands in
	// a NewGroup may leave it empty.
	Group string
	// Summary is one line for the command list and the top of its help.
	Summary string
	// Details is more for the command's own help, printed as it is after
	// the summary: what the arguments mean, examples.
	Details string
	// Args is the positional synopsis ("[name|dir] <pr>"), and MinArgs
	// and MaxArgs bound how many positionals it accepts (MaxArgs
	// Unlimited for no bound).
	Args             string
	MinArgs, MaxArgs int
	// TextAfter, if not 0, makes everything after that many positionals
	// free text: words are kept as typed even if they look like flags, so
	// the command's own flags must come before them. It needs MaxArgs
	// Unlimited, and the words arrive in Call.Args one by one.
	TextAfter int
	// WrapsProgram says that the command runs another program: the last of
	// the TextAfter positionals names it and the text is its arguments. They
	// are all kept, even a "--" right before them, which is otherwise dropped.
	WrapsProgram bool
	// Shared says which of the binary's common flags the command takes,
	// as a bit set whose meaning belongs to the binary (App.Shared).
	Shared uint
	// Interrupt makes Ctrl-C / SIGTERM cancel the command's context
	// (App.Context) instead of killing the process outright.
	Interrupt bool
	// Complete, if set, looks up what w could be, for shell completion: ids
	// for an argument, or the values of a flag that aren't fixed. It isn't
	// asked about secrets or free text. inv is as for the command, but its
	// arguments and flags are only those before w, unchecked, and its output
	// goes nowhere. An error means no suggestions.
	//
	// It runs on every press of Tab, so it should only look at local data.
	// The caller picks out the values that fit what's typed.
	Complete func(inv I, w Word) ([]string, error)

	// newOpts and run come from NewCommand, which erases the options' type
	// so one Table holds commands whose options differ.
	newOpts func() any
	run     func(ctx context.Context, inv I, opts any) error

	subs  []*Command[I]
	table *Table[I]
	path  string
}

// Path is what the user types after the program's name to run the command:
// its name, preceded by those of the groups it's in ("project area add").
func (c *Command[I]) Path() string {
	if c.path == "" {
		return c.Name
	}
	return c.path
}

// Commands are the commands of a NewGroup, nil for any other command.
func (c *Command[I]) Commands() []*Command[I] { return c.subs }

// NewCommand completes c with its options and the function that runs it.
// defaults is the options as they are before any flag is parsed: each
// tagged field's value is that flag's default (see flags.Bind).
//
// If *O has a Validate(I) error method (see Validator), it runs after
// parsing and before run, and an error from it is a usage error the
// dispatcher reports like a bad flag.
func NewCommand[I, O any](c Command[I], defaults O, run func(ctx context.Context, inv I, opts *O) error) *Command[I] {
	c.newOpts = func() any {
		o := defaults
		return &o
	}
	c.run = func(ctx context.Context, inv I, opts any) error { return run(ctx, inv, opts.(*O)) }
	return &c
}

// NewGroup completes c as a command that only holds others, which run as
// "prog group command" and may be groups themselves. c needs a Name and
// Summary and may have Aliases; what a command takes is said by the commands
// in it.
func NewGroup[I any](c Command[I], commands ...*Command[I]) *Command[I] {
	c.subs = append([]*Command[I]{}, commands...)
	return &c
}

// Validator is implemented by options that need checking once parsed:
// combinations of flags, the shape of a positional, anything a flag's
// type can't say. It gets the whole invocation, shared flags included,
// and may fill in untagged fields of the options from what it checked.
type Validator[I any] interface {
	Validate(inv I) error
}

// Call is what the dispatcher knows about one invocation. A binary's
// invocation type embeds it and adds what that binary's commands share.
type Call struct {
	// Program and Command name what ran ("prog", "project add"); Command
	// is the canonical path even if an alias was typed, or "" in a program
	// that is a single command.
	Program, Command string
	// Args are the positional arguments, flags removed.
	Args []string
	// Stdout carries data and Stderr prose, so a test can check exactly
	// what went where.
	Stdout, Stderr io.Writer
	isSet          map[string]bool
	reference      func() (Reference, error)
}

// IsSet reports whether the flag with this name or alias was given on the
// command line, as opposed to left at its default or set from the
// environment.
func (c *Call) IsSet(name string) bool { return c.isSet[name] }

// Unlimited is MaxArgs for a command taking any number of positionals.
const Unlimited = int(^uint(0) >> 1)

func (c *Command[I]) names() []string { return append([]string{c.Name}, c.Aliases...) }
