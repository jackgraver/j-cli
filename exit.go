package cli

import "errors"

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

func (e *ExitError) Error() string { return e.Err.Error() }
func (e *ExitError) Unwrap() error { return e.Err }

// UsageError marks err as a mistake in how the command was invoked.
func UsageError(err error) error { return &ExitError{Code: ExitUsage, Err: err} }

// ExitCode is the status a command returning err exits with: ExitOK for
// nil, the code of an ExitError, else ExitFailure.
func ExitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	var exit *ExitError
	if errors.As(err, &exit) {
		return exit.Code
	}
	return ExitFailure
}
