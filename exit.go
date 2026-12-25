package cli

import (
	"errors"
	"fmt"
)

// Exit codes, the same for every program. They're distinct so a caller can
// tell an invocation or config it needs to fix from a command that genuinely
// failed.
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
	ExitConfig  = 3
)

// ExitError pairs an error with the exit code it should produce. Returning
// one lets a subcommand pick its exit status without calling os.Exit from
// deep in the call stack, which would skip every deferred cleanup on the
// way out (held locks among them).
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("exit status %d", ExitCode(e))
	}
	return e.Err.Error()
}

func (e *ExitError) Unwrap() error { return e.Err }

// UsageError marks err as a mistake in how the command was invoked. A nil
// err stays nil.
func UsageError(err error) error { return withCode(ExitUsage, err) }

// ConfigError marks err as a config that couldn't be loaded. A nil err stays
// nil.
func ConfigError(err error) error { return withCode(ExitConfig, err) }

func withCode(code int, err error) error {
	if err == nil {
		return nil
	}
	return &ExitError{Code: code, Err: err}
}

// WithHint adds to err what the caller could do next, shown in brackets
// after its message: a command to run, the usage line. A nil err stays nil.
func WithHint(err error, hint string) error {
	if err == nil {
		return nil
	}
	return &hintError{err: err, hint: hint}
}

type hintError struct {
	err  error
	hint string
}

func (e *hintError) Error() string { return e.err.Error() + " (" + e.hint + ")" }
func (e *hintError) Unwrap() error { return e.err }

// Hint is the hint err carries, or "".
func Hint(err error) string {
	var h *hintError
	if errors.As(err, &h) {
		return h.hint
	}
	return ""
}

// ErrShown marks an error that has already been reported, by the dispatcher
// or the command: the program should exit with its code and print nothing.
var ErrShown = errors.New("already reported")

// ExitCode is the status a command returning err exits with: ExitOK for
// nil, the code of an ExitError, else ExitFailure.
//
// An error never exits 0: a code outside 1-255 becomes ExitFailure, since
// the system keeps only the low 8 bits and 256 would read as success.
func ExitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	var exit *ExitError
	if errors.As(err, &exit) && exit.Code > 0 && exit.Code <= 255 {
		return exit.Code
	}
	return ExitFailure
}
