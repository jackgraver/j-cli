package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackgraver/j-cli/flags"
)

// Main runs the command the process was started with and exits with its
// status. It fills in what a leaves nil: Stdout and Stderr with the
// process's own, and Context with SignalContext.
//
// It's the only function here that touches os.Args, os.Stdout or os.Exit. A
// program that needs something else around its commands calls Run or Dispatch
// instead.
func (a *App[I]) Main() {
	if a.Stdout == nil {
		a.Stdout = os.Stdout
	}
	if a.Stderr == nil {
		a.Stderr = os.Stderr
	}
	if a.Context == nil {
		a.Context = SignalContext
	}
	os.Exit(a.Run(os.Args[1:]))
}

// Run is Dispatch, then reporting the error through OnError. It returns the
// status to exit with.
func (a *App[I]) Run(args []string) int {
	err := a.Dispatch(args)
	if err != nil && !errors.Is(err, ErrShown) {
		report := a.OnError
		if report == nil {
			report = PrintError
		}
		report(Failure{Program: a.Table.Program, Flags: a.given(args), Err: err, Help: a.bareHelp(args, err), Stdout: a.Stdout, Stderr: a.Stderr})
	}
	return ExitCode(err)
}

// Failure is a command that returned an error, or never ran because of one.
type Failure struct {
	Program string
	// Flags are the flags given, by every name each has, for deciding how to
	// report the error: did the caller ask for JSON? They include those after
	// a flag that didn't parse, and those set by an environment variable, but
	// no secrets. A bool flag's value is "true" if it had none.
	Flags map[string]string
	Err   error
	// Help is the command's help if it needs arguments and was given nothing
	// after its name, not even a flag; otherwise "".
	Help           string
	Stdout, Stderr io.Writer
}

// PrintError reports f as one line on Stderr, "prog: message", below f.Help
// if there is any.
func PrintError(f Failure) {
	if f.Help != "" {
		fmt.Fprintln(f.Stderr, f.Help)
	}
	fmt.Fprintf(f.Stderr, "%s: %v\n", f.Program, f.Err)
}

func (a *App[I]) bareHelp(args []string, err error) string {
	if !errors.Is(err, errMissingArgument) {
		return ""
	}
	r, err := a.route(args)
	if err != nil || r.command == nil || len(r.rest) > 0 {
		return ""
	}
	help, _ := a.CommandHelp(r.command)
	return help
}

func (a *App[I]) given(args []string) map[string]string {
	r, err := a.route(args)
	if err != nil || r.command == nil {
		return flags.Scan(nil, args, 0)
	}
	b, err := a.bind(r.command, a.discardCall(r.command))
	if err != nil {
		return nil
	}
	return a.byEveryName(b.flags, flags.Scan(b.fs, r.rest, r.command.TextAfter))
}

// byEveryName completes given, flag values by the name typed: under each name
// a flag has, from the environment too, and without secrets.
func (a *App[I]) byEveryName(bound []flags.Flag, given map[string]string) map[string]string {
	for _, f := range bound {
		val, ok := "", false
		for _, n := range f.Names {
			if v, given := given[n]; given {
				val, ok = v, true
			}
		}
		if !ok && f.Env != "" {
			val, _ = a.lookupEnv(f.Env)
			ok = val != ""
		}
		for _, n := range f.Names {
			delete(given, n)
			if ok && !f.Secret {
				given[n] = val
			}
		}
	}
	return given
}

// ErrInterrupted is in the error of a command that a signal stopped.
var ErrInterrupted = errors.New("interrupted")

// SignalContext returns a context that the first Ctrl-C or SIGTERM cancels,
// for App.Context. A second one kills the process as usual, so a command
// stuck cleaning up can still be stopped.
//
// A command that returns an error after that exits with 128 plus the
// signal's number (130 for Ctrl-C, 143 for SIGTERM), unless its error is an
// ExitError.
func SignalContext() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(context.Background())
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case s := <-signals:
			signal.Stop(signals)
			cancel(&signalError{s})
		case <-ctx.Done():
			signal.Stop(signals)
		}
	}()
	return ctx, func() { cancel(nil) }
}

type signalError struct{ signal os.Signal }

func (e *signalError) Error() string { return e.signal.String() }

// interrupted gives err the exit status of the signal that canceled ctx, if
// one did.
func interrupted(ctx context.Context, err error) error {
	var stopped *signalError
	var exit *ExitError
	if err == nil || !errors.As(context.Cause(ctx), &stopped) || errors.As(err, &exit) {
		return err
	}
	code := ExitFailure
	if s, ok := stopped.signal.(syscall.Signal); ok {
		code = 128 + int(s)
	}
	return &ExitError{Code: code, Err: fmt.Errorf("%w: %w", ErrInterrupted, err)}
}
