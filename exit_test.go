package cli

import (
	"errors"
	"fmt"
	"testing"
)

func TestExitCode(t *testing.T) {
	boom := errors.New("boom")
	for name, tc := range map[string]struct {
		err  error
		want int
	}{
		"nil":            {nil, ExitOK},
		"plain":          {boom, ExitFailure},
		"usage":          {UsageError(boom), ExitUsage},
		"config":         {ConfigError(boom), ExitConfig},
		"wrapped":        {fmt.Errorf("while x: %w", ConfigError(boom)), ExitConfig},
		"code forgotten": {&ExitError{Err: boom}, ExitFailure},
		"wraps to 0":     {&ExitError{Code: 256, Err: boom}, ExitFailure},
		"negative":       {&ExitError{Code: -1, Err: boom}, ExitFailure},
		"nil usage":      {UsageError(nil), ExitOK},
		"nil config":     {ConfigError(nil), ExitOK},
	} {
		if got := ExitCode(tc.err); got != tc.want {
			t.Errorf("%s: ExitCode = %d, want %d", name, got, tc.want)
		}
	}
}

func TestExitErrorWithoutCause(t *testing.T) {
	if got := (&ExitError{Code: 4}).Error(); got != "exit status 4" {
		t.Errorf("Error() = %q", got)
	}
}

func TestHintSurvivesWrapping(t *testing.T) {
	err := fmt.Errorf("while x: %w", WithHint(UsageError(errors.New("boom")), "run y"))
	if err.Error() != "while x: boom (run y)" || Hint(err) != "run y" || ExitCode(err) != ExitUsage {
		t.Errorf("%v, hint %q, exit %d", err, Hint(err), ExitCode(err))
	}
	if WithHint(nil, "run y") != nil || Hint(errors.New("boom")) != "" {
		t.Error("nil should stay nil, and a plain error has no hint")
	}
}
