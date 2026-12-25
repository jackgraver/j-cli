// Package output is an optional convention for machine-readable output: a -o
// flag, one JSON value on stdout, and errors as JSON when the caller asked
// for it. A program with its own flags or error format can use the parts that
// fit, or none.
package output

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	cli "github.com/jackgraver/j-cli"
)

// JSON writes v to w as one line of JSON. Unlike json.Marshal it leaves <, >
// and & as they are, since the reader isn't a browser.
func JSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// Flag is -o text|json, to embed in a command's options or return from
// App.Shared. Call Check once it's parsed.
type Flag struct {
	Format string `flag:"o" value:"text|json" help:"what stdout carries: text, or json for programs (errors too)"`
}

// Check refuses a format other than text and json.
func (f Flag) Check() error {
	switch f.Format {
	case "", "text", "json":
		return nil
	}
	return fmt.Errorf("-o %q: use text or json", f.Format)
}

// IsJSON reports whether -o json was given.
func (f Flag) IsJSON() bool { return f.Format == "json" }

// AskedForJSON is Flag's want for Errors.
func AskedForJSON(flags map[string]string) bool { return flags["o"] == "json" }

// Error is a failure as JSON.
type Error struct {
	Status string `json:"status"` // always "error"
	// Kind is a stable word to branch on: "usage", "config", "interrupted"
	// or "failed", or what the error's own Kind() string method says.
	Kind    string `json:"kind"`
	Message string `json:"error"`
	// Hint is what to do next, if the error says (see cli.WithHint).
	Hint     string `json:"hint,omitempty"`
	ExitCode int    `json:"exit_code"`
}

// ErrorOf describes err, which must not be nil.
func ErrorOf(err error) Error {
	e := Error{Status: "error", Kind: "failed", Message: err.Error(), Hint: cli.Hint(err), ExitCode: cli.ExitCode(err)}
	var kinded interface {
		error
		Kind() string
	}
	switch {
	case errors.As(err, &kinded):
		e.Kind = kinded.Kind()
	case errors.Is(err, cli.ErrInterrupted):
		e.Kind = "interrupted"
	case e.ExitCode == cli.ExitUsage:
		e.Kind = "usage"
	case e.ExitCode == cli.ExitConfig:
		e.Kind = "config"
	}
	return e
}

// Errors is an App.OnError that reports a failure as an Error on stdout if
// want says the flags given ask for JSON, and otherwise like cli.PrintError.
// Only one of the two is written, so the JSON still parses when a caller
// captures both streams together.
func Errors(want func(flags map[string]string) bool) func(cli.Failure) {
	return func(f cli.Failure) {
		if want(f.Flags) {
			_ = JSON(f.Stdout, ErrorOf(f.Err))
			return
		}
		cli.PrintError(f)
	}
}
