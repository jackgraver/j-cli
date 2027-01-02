package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/jackgraver/j-cli/flags"
	"github.com/jackgraver/j-cli/internal/bash"
	"github.com/jackgraver/j-cli/internal/suggest"
)

// App runs a binary's commands from its Table. See Dispatch for what happens
// on the way to a command.
type App[I any] struct {
	Table *Table[I]
	// Intro and Outro frame the command list in the program's help. A
	// NewSingle program has no list: use the command's Details.
	Intro, Outro string
	// Stdout gets help that was asked for (-h, help); Stderr gets
	// usage mistakes the dispatcher reports itself. Main sets them if nil.
	Stdout, Stderr io.Writer
	// Shared makes the invocation for cmd around call, and returns the
	// structs holding the shared flags cmd takes, for flags.Bind to bind
	// next to the command's own options. It also runs for help and to
	// report errors, so it shouldn't do any work. Nil means no shared
	// flags, and an invocation that is the call itself if I is *Call, else
	// zero.
	Shared func(cmd *Command[I], call *Call) (I, []any)
	// UsageFailed, if set, is told about a usage error caught before the
	// command ran: a bad flag, the wrong number of positionals, a failed
	// Validate. args are the command's raw arguments and parsed says
	// whether its flags parsed (if not, inv's shared flags may be only
	// partly set). Use it to print the error as a JSON object when the
	// caller asked for JSON output. The error is returned either way.
	UsageFailed func(inv I, args []string, parsed bool, err error)
	// Validate, if set, checks the shared flags once parsed, before the
	// command's own Validate; an error is a usage error like a bad flag.
	Validate func(inv I) error
	// Context makes the context of a command with Interrupt set; nil
	// means signal handling is left to the process defaults, except that
	// Main sets it to SignalContext.
	Context func() (context.Context, context.CancelFunc)
	// LookupEnv reads the environment variables flags name; nil means
	// os.LookupEnv.
	LookupEnv func(name string) (string, bool)
	// OnError is how Run reports an error that doesn't wrap ErrShown; nil
	// means PrintError. output.Errors makes one that can print JSON. A
	// command that has reported its own error returns it joined with
	// ErrShown, which keeps its exit status.
	OnError func(Failure)
	// NoGuide is why the program has no guide command, such as "a daemon
	// that agents don't run". If it's empty, Check wants a guide.
	NoGuide string
}

// Dispatch runs the command args name:
//
//	no arguments          program help on Stderr, ErrShown (exit 2)
//	<group>               the same with the group's help
//	help, -h              program help on Stdout
//	help <command>        that command's or group's help on Stdout
//	<command> ... -h      the same
//	<command> ...         parse, environment, count the positionals,
//	                      App.Validate, the options' Validate, run
//
// In a NewSingle program all of args are the command's, as in the last two.
//
// A query from a completion script is answered on Stdout instead (see
// Complete), without running anything.
//
// Help returns nil. Any other error is the caller's to log (unless it wraps
// ErrShown) and turn into an exit status with ExitCode: a mistake in the
// invocation is an ExitUsage error, a bad environment variable an
// ExitConfig one, and either way the command hasn't run. For a command that
// needs arguments and got nothing at all, Run also shows its help.
func (a *App[I]) Dispatch(args []string) error {
	if len(args) > 0 && args[0] == bash.QueryFlag {
		return a.answer(args[1:])
	}
	r, err := a.route(args)
	if err != nil {
		return err
	}
	if r.help {
		return a.printHelp(r)
	}
	if r.command == nil {
		fmt.Fprint(a.Stderr, a.tableHelp(r.table, r.group))
		return UsageError(ErrShown)
	}
	c := r.command
	inv, opts, err := a.parse(c, r.rest)
	if errors.Is(err, flag.ErrHelp) {
		return a.printHelp(r)
	}
	if err != nil {
		return err
	}
	ctx := context.Background()
	if c.Interrupt && a.Context != nil {
		var stop context.CancelFunc
		ctx, stop = a.Context()
		defer stop()
	}
	return interrupted(ctx, c.run(ctx, inv, opts))
}

// Parse finds the command args name, binds its flags, parses the rest of
// args into them and checks the result: everything Dispatch does short of
// running the command. It returns the invocation and options to run it
// with; flag.ErrHelp means help was asked for.
func (a *App[I]) Parse(args []string) (*Command[I], I, any, error) {
	var zero I
	r, err := a.route(args)
	if err != nil {
		return nil, zero, nil, err
	}
	if r.help {
		return r.command, zero, nil, flag.ErrHelp
	}
	if r.command == nil {
		return nil, zero, nil, UsageError(errors.New("no command"))
	}
	inv, opts, err := a.parse(r.command, r.rest)
	return r.command, inv, opts, err
}

// Check reports mistakes in the program itself that would otherwise only
// show once someone runs the affected command, such as options that can't
// be bound. It also wants a top-level guide command, for the AI agents that
// run the program (see package guide), unless NoGuide says why there is none
// or it's a NewSingle program. Dispatch doesn't call it, so it costs nothing
// at startup: call it from a test.
func (a *App[I]) Check() error {
	if a.Table == nil {
		return errors.New("App needs a Table")
	}
	var errs []error
	for _, c := range a.Table.All() {
		_, err := a.Flags(c)
		errs = append(errs, err)
	}
	if a.Table.single == nil && a.NoGuide == "" && a.guide() == nil {
		errs = append(errs, WithHint(fmt.Errorf("%s has no guide command", a.Table.Program),
			"add guide.Command to its table, or say why not in App.NoGuide"))
	}
	return errors.Join(errs...)
}

func (a *App[I]) guide() *Command[I] {
	if c, ok := a.Table.Lookup("guide"); ok && c.subs == nil {
		return c
	}
	return nil
}

// route is where the words at the front of args lead.
type route[I any] struct {
	// command is the command they name, nil if they stop at a group.
	command *Command[I]
	// table is the last table reached, and group whose it is (nil for the
	// program's own).
	table *Table[I]
	group *Command[I]
	rest  []string
	help  bool
}

func (a *App[I]) route(args []string) (route[I], error) {
	r := route[I]{table: a.Table, command: a.Table.single, rest: args}
	if r.command != nil {
		return r, nil
	}
	for r.command == nil && len(r.rest) > 0 {
		word := r.rest[0]
		if isHelpWord(word) {
			r.help, r.rest = true, r.rest[1:]
			continue
		}
		c, ok := r.table.Lookup(word)
		if !ok {
			return r, a.unknownCommand(r.table, r.rest)
		}
		r.rest = r.rest[1:]
		if c.table != nil {
			r.table, r.group = c.table, c
		} else {
			r.command = c
		}
	}
	if r.help && len(r.rest) > 0 && !isHelpWord(r.rest[0]) {
		return r, UsageError(fmt.Errorf("unexpected %q (usage: %s help [command])", r.rest[0], a.Table.Program))
	}
	return r, nil
}

var errMissingArgument = errors.New("missing argument")

// maxElsewhere is how many commands in other groups an error suggests; a
// word like "add" can be in all of them, which is no help.
const maxElsewhere = 3

func (a *App[I]) unknownCommand(t *Table[I], words []string) error {
	word := words[0]
	if len(word) > 1 && word[0] == '-' && word != "--version" && word != "-version" {
		// Not the value: it may be a secret.
		name, _, _ := strings.Cut(word, "=")
		return WithHint(UsageError(fmt.Errorf("flag %s comes before a command; flags go after it", name)),
			fmt.Sprintf("usage: %s <command> [arguments] [flags]", join(a.Table.Program, t.path)))
	}
	msg := fmt.Sprintf("unknown command %q", join(t.path, word))
	var similar []string
	if found := a.Table.elsewhere(words); len(found) <= maxElsewhere {
		similar = found
	}
	if len(similar) == 0 {
		if s := t.Suggest(word); s != "" {
			similar = []string{join(t.path, s)}
		}
	}
	for i, s := range similar {
		similar[i] = strconv.Quote(s)
	}
	if len(similar) > 0 {
		msg += "; did you mean " + strings.Join(similar, " or ") + "?"
	}
	return WithHint(UsageError(errors.New(msg)), fmt.Sprintf("run %q for the list", join(a.Table.Program, "help", t.path)))
}

func (a *App[I]) parse(c *Command[I], args []string) (I, any, error) {
	call := &Call{Program: a.Table.Program, Command: c.Path(), Stdout: a.Stdout, Stderr: a.Stderr, reference: a.Reference}
	b, err := a.bind(c, call)
	if err != nil {
		// A table that can't bind is a bug in the binary, not in how
		// it was invoked. Check finds it in a test.
		return b.inv, nil, err
	}
	fail := func(parsed bool, err error) (I, any, error) {
		// An error that already says how to exit keeps its code.
		if ExitCode(err) == ExitFailure {
			err = UsageError(err)
		}
		if a.UsageFailed != nil {
			a.UsageFailed(b.inv, args, parsed, err)
		}
		return b.inv, nil, err
	}

	switch {
	case c.WrapsProgram:
		call.Args, err = flags.ParseProgram(b.fs, args, c.TextAfter)
	case c.TextAfter > 0:
		call.Args, err = flags.ParseText(b.fs, args, c.TextAfter)
	default:
		call.Args, err = flags.Parse(b.fs, args)
	}
	if errors.Is(err, flag.ErrHelp) {
		return b.inv, nil, err
	}
	if err != nil {
		return fail(false, a.withFlagHint(c, b.flags, err))
	}
	call.isSet = map[string]bool{}
	b.fs.Visit(func(f *flag.Flag) { call.isSet[f.Name] = true })
	for _, f := range b.flags {
		if slices.ContainsFunc(f.Names, call.IsSet) {
			for _, n := range f.Names {
				call.isSet[n] = true
			}
		}
	}

	if err := flags.ApplyEnv(b.fs, b.flags, a.lookupEnv); err != nil {
		return fail(true, ConfigError(err))
	}

	usage := "usage: " + synopsis(a.Table.Program, c, len(b.flags) > 0)
	if n := len(call.Args); n < c.MinArgs {
		return fail(true, WithHint(errMissingArgument, usage))
	} else if n > c.MaxArgs {
		return fail(true, WithHint(fmt.Errorf("unexpected argument %q", call.Args[c.MaxArgs]), usage))
	}

	if a.Validate != nil {
		if err := a.Validate(b.inv); err != nil {
			return fail(true, err)
		}
	}
	if v, ok := b.opts.(Validator[I]); ok {
		if err := v.Validate(b.inv); err != nil {
			return fail(true, err)
		}
	}
	return b.inv, b.opts, nil
}

func (a *App[I]) withFlagHint(c *Command[I], bound []flags.Flag, err error) error {
	hint := fmt.Sprintf("run %q for usage", join(a.Table.Program, c.Path(), "-h"))
	var unknown *flags.UnknownError
	if errors.As(err, &unknown) {
		var names [][]string
		for _, f := range bound {
			for _, n := range f.Names {
				names = append(names, []string{n})
			}
		}
		if s := suggest.Closest(unknown.Name, names); s != "" {
			err = fmt.Errorf("%w; did you mean %s?", err, flags.Dashed(s))
		}
		if c.MaxArgs > 0 {
			hint += ", or put -- before text that isn't a flag"
		}
	}
	return WithHint(err, hint)
}

type binding[I any] struct {
	fs    *flag.FlagSet
	inv   I
	opts  any
	flags []flags.Flag
}

func (a *App[I]) bind(c *Command[I], call *Call) (binding[I], error) {
	b := binding[I]{fs: flag.NewFlagSet(c.Name, flag.ContinueOnError), opts: c.newOpts()}
	var shared []any
	if a.Shared != nil {
		b.inv, shared = a.Shared(c, call)
	} else if inv, ok := any(call).(I); ok {
		b.inv = inv
	}
	// The command's own first: help lists what's particular to it
	// before what every similar command takes.
	for _, o := range append([]any{b.opts}, shared...) {
		f, err := flags.Bind(b.fs, o)
		if err != nil {
			return b, fmt.Errorf("%s %s: %w", a.Table.Program, c.Path(), err)
		}
		b.flags = append(b.flags, f...)
	}
	return b, nil
}

// Flags are the flags c takes, its own and the shared ones, as help
// lists them. An error means the command's options can't be bound.
func (a *App[I]) Flags(c *Command[I]) ([]flags.Flag, error) {
	if c.subs != nil {
		return nil, nil
	}
	b, err := a.bind(c, a.discardCall(c))
	return b.flags, err
}

func (a *App[I]) discardCall(c *Command[I]) *Call {
	return &Call{Program: a.Table.Program, Command: c.Path(), Stdout: io.Discard, Stderr: io.Discard, reference: a.Reference}
}

func (a *App[I]) lookupEnv(name string) (string, bool) {
	if a.LookupEnv != nil {
		return a.LookupEnv(name)
	}
	return os.LookupEnv(name)
}

func (a *App[I]) printHelp(r route[I]) error {
	text := ""
	if r.command == nil {
		text = a.tableHelp(r.table, r.group)
	} else {
		var err error
		if text, err = a.CommandHelp(r.command); err != nil {
			return err
		}
	}
	_, err := fmt.Fprint(a.Stdout, text)
	return err
}
