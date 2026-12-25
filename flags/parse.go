package flags

import (
	"flag"
	"io"
	"strings"
)

// Parse parses args against fs, allowing flags on either side
// of (and between) positional arguments, and returns the positionals in
// order. Everything after a "--" is positional, whatever it looks like.
// flag.ErrHelp is returned as-is so the caller can print usage.
//
// Go's flag package stops parsing at the first non-flag argument, so a
// single Parse of the raw argv would leave every flag after a positional
// unconsumed and silently discarded: `prog run . --no-push` would push.
// Parsing repeatedly, peeling off one positional each time it stops, makes
// flag position irrelevant.
func Parse(fs *flag.FlagSet, args []string) ([]string, error) {
	// The caller reports the error, so don't let fs format its own usage.
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	// Cut at the terminator first: fs.Parse consumes a "--" without saying
	// so, and the next round would go back to parsing flags.
	rest, literal := splitTerminator(fs, args)
	var positional []string
	for {
		if err := fs.Parse(rest); err != nil {
			return nil, err
		}
		rest = fs.Args()
		if len(rest) == 0 {
			return append(positional, literal...), nil
		}
		positional, rest = append(positional, rest[0]), rest[1:]
	}
}

// splitTerminator splits args around the "--" that ends flag parsing. A
// "--" that is the value of the flag before it ("--sep --") doesn't count,
// so it steps over flags the way fs.Parse does.
func splitTerminator(fs *flag.FlagSet, args []string) (before, after []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return args[:i], args[i+1:]
		}
		if len(arg) < 2 || arg[0] != '-' || strings.Contains(arg, "=") {
			continue
		}
		f := fs.Lookup(strings.TrimPrefix(arg[1:], "-"))
		if f == nil {
			// Unknown flag or -h: fs.Parse stops here with an error.
			return args, nil
		}
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !b.IsBoolFlag() {
			i++
		}
	}
	return args, nil
}
