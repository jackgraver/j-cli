package flags

import (
	"flag"
	"fmt"
	"strings"
)

// UnknownError is a flag the command doesn't have.
type UnknownError struct {
	// Name is the flag as typed, without its dashes or value.
	Name string
}

func (e *UnknownError) Error() string { return "unknown flag " + Dashed(e.Name) }

// Parse sets fs's flags from args, which may put them on either side of
// (and between) positional arguments, and returns the positionals in order.
// Everything after a "--" is positional, whatever it looks like.
// flag.ErrHelp means -h or --help was given.
//
// It replaces fs.Parse, which stops at the first positional: every flag
// after it would be silently discarded, so `prog run . --no-push` would
// push.
func Parse(fs *flag.FlagSet, args []string) ([]string, error) {
	return parse(fs, args, -1, false)
}

// ParseText is Parse for a command that ends in free text: once it has
// after positionals, the rest of args are positionals exactly as typed, -h
// included. One "--" right before the text is dropped, for callers who quote
// it out of habit.
func ParseText(fs *flag.FlagSet, args []string, after int) ([]string, error) {
	return parse(fs, args, after, false)
}

// ParseProgram is ParseText for a command that runs another program, where
// positional number after is that program and the rest its arguments. A "--"
// right after the program is kept too, as it may mean something to it.
func ParseProgram(fs *flag.FlagSet, args []string, after int) ([]string, error) {
	return parse(fs, args, after, true)
}

func parse(fs *flag.FlagSet, args []string, textAfter int, keepDashes bool) ([]string, error) {
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		inText := len(positional) == textAfter
		if arg == "--" && !(inText && keepDashes) {
			return append(positional, args[i+1:]...), nil
		}
		if inText {
			return append(positional, args[i:]...), nil
		}
		if !looksLikeFlag(arg) {
			positional = append(positional, arg)
			continue
		}
		name, val, hasVal := splitFlag(arg)
		if name == "" || name[0] == '-' {
			return nil, fmt.Errorf("bad flag syntax %q", strings.TrimSuffix(arg, "="+val))
		}
		f := fs.Lookup(name)
		if f == nil {
			if name == "h" || name == "help" {
				return nil, flag.ErrHelp
			}
			return nil, &UnknownError{Name: name}
		}
		if !hasVal {
			if implied, ok := impliedValue(f, args[i+1:]); ok {
				val = implied
			} else if i++; i < len(args) {
				val = args[i]
			} else {
				return nil, fmt.Errorf("flag %s needs a value", Dashed(name))
			}
		}
		if err := fs.Set(name, val); err != nil {
			return nil, invalid("flag "+Dashed(name), f, val, err)
		}
	}
	return positional, nil
}

// Scan reports which flags args give and their values, by the name typed,
// without setting any or minding mistakes. It's for reporting an error from
// Parse, which stops at the first bad flag though the caller may have asked
// for JSON errors after it. after is as for ParseText, 0 for no free text.
//
// With a nil fs, for args whose command isn't known, a word after a flag is
// taken as its value.
func Scan(fs *flag.FlagSet, args []string, after int) map[string]string {
	given := map[string]string{}
	positionals := 0
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || after > 0 && positionals == after {
			break
		}
		if !looksLikeFlag(arg) {
			positionals++
			continue
		}
		name, val, hasVal := splitFlag(arg)
		implied, takesNext := "true", i+1 < len(args) && !looksLikeFlag(args[i+1])
		if fs != nil {
			f := fs.Lookup(name)
			if f == nil {
				continue
			}
			if v, ok := impliedValue(f, args[i+1:]); ok {
				implied, takesNext = v, false
			} else {
				takesNext = i+1 < len(args)
			}
		}
		if !hasVal {
			val = implied
			if takesNext {
				i++
				val = args[i]
			}
		}
		given[name] = val
	}
	return given
}

// Partial is what ParsePartial made of a command line still being typed.
type Partial struct {
	Args []string
	// Given are the flags given and their values, by the name typed.
	Given map[string]string
	// Awaits is the flag whose value comes next, or "".
	Awaits string
	// AwaitsOptional says that Awaits can do without a value, so a flag may
	// come next instead. Until then Given has its bare value.
	AwaitsOptional bool
	// NoFlags says that what comes next is an argument even if it looks like
	// a flag.
	NoFlags bool
}

// ParsePartial is Parse for shell completion: it sets the flags it can and
// skips mistakes, as args may not be finished. after is as for Scan.
func ParsePartial(fs *flag.FlagSet, args []string, after int) Partial {
	p := Partial{Given: map[string]string{}}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !p.NoFlags && arg == "--" {
			p.NoFlags = true
			continue
		}
		if p.NoFlags || !looksLikeFlag(arg) {
			p.Args = append(p.Args, arg)
			p.NoFlags = p.NoFlags || after > 0 && len(p.Args) == after
			continue
		}
		name, val, hasVal := splitFlag(arg)
		f := fs.Lookup(name)
		if f == nil {
			continue
		}
		if !hasVal {
			if implied, ok := impliedValue(f, args[i+1:]); ok {
				val = implied
				if !isBool(f) && i+1 == len(args) {
					p.Awaits, p.AwaitsOptional = name, true
				}
			} else if i++; i < len(args) {
				val = args[i]
			} else {
				p.Awaits = name
				break
			}
		}
		p.Given[name] = val
		_ = fs.Set(name, val)
	}
	return p
}

// ApplyEnv sets each of bound's flags the command line left alone from its
// environment variable, if that has a value: an empty one counts as unset.
// The variable for a []string separates values with commas. Flags set this
// way don't show up in fs.Visit, so a caller can still tell what was typed.
func ApplyEnv(fs *flag.FlagSet, bound []Flag, lookup func(string) (string, bool)) error {
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	for _, b := range bound {
		if b.Env == "" || anyIn(given, b.Names) {
			continue
		}
		s, ok := lookup(b.Env)
		if !ok || s == "" {
			continue
		}
		vals := []string{s}
		if b.Repeatable {
			vals = strings.FieldsFunc(s, func(r rune) bool { return r == ',' })
		}
		f := fs.Lookup(b.Names[0])
		for _, v := range vals {
			if b.Repeatable {
				if v = strings.TrimSpace(v); v == "" {
					continue
				}
			}
			if err := f.Value.Set(v); err != nil {
				return invalid("$"+b.Env, f, v, err)
			}
		}
	}
	return nil
}

// invalid is the error for a value where wouldn't take. For a secret it
// leaves out both the value and err, which may quote it.
func invalid(where string, f *flag.Flag, val string, err error) error {
	if v, ok := f.Value.(*value); ok && v.secret {
		return fmt.Errorf("invalid value for %s", where)
	}
	return fmt.Errorf("invalid value %q for %s: %w", val, where, err)
}

func looksLikeFlag(arg string) bool { return len(arg) > 1 && arg[0] == '-' }

func splitFlag(arg string) (name, value string, hasValue bool) {
	return strings.Cut(strings.TrimPrefix(arg[1:], "-"), "=")
}

// impliedValue is the value of f when it's given without "=" before rest. It
// reports false if rest has to start with the value instead.
func impliedValue(f *flag.Flag, rest []string) (string, bool) {
	if isBool(f) {
		return "true", true
	}
	v, ok := f.Value.(*value)
	if !ok || v.bare == "" || len(rest) > 0 && !looksLikeFlag(rest[0]) {
		return "", false
	}
	return v.bare, true
}

func isBool(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

func anyIn(set map[string]bool, names []string) bool {
	for _, n := range names {
		if set[n] {
			return true
		}
	}
	return false
}
