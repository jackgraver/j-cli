package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/jackgraver/j-cli/flags"
	"github.com/jackgraver/j-cli/internal/bash"
)

// Word is the word a Command.Complete looks up values for.
type Word struct {
	// Flag is the first name of the flag it's the value of. "" means it's an
	// argument, the one after those in Call.Args.
	Flag string
	// Typed is what's there so far, without the finished items of a
	// comma-separated list.
	Typed string
	given map[string]string
}

// Given is the value typed for another flag of the command, by any of its
// names, or else its environment variable's. It's "" for one that isn't set,
// whatever its default, and for a secret.
func (w Word) Given(flag string) string { return w.given[flag] }

// Suggestions are what a word could be.
type Suggestions struct {
	// Values are whole words that start with what was typed.
	Values []string
	// Files says that file names fit too.
	Files bool
	// More says that a value can be continued, so no space goes after it.
	More bool
}

// Complete suggests what the last of words could be, given those before it.
// words are what follows the program's name. The shells' completion scripts
// use it (see package completion), and a program can to test its lookups.
//
// It never runs a command. An error is from the command's Complete, a panic
// included, or from words that lead to no command, and comes with no
// suggestions; at the prompt it isn't shown.
func (a *App[I]) Complete(words []string) (s Suggestions, err error) {
	defer func() {
		if p := recover(); p != nil {
			s, err = Suggestions{}, fmt.Errorf("completion panicked: %v", p)
		}
	}()
	if len(words) == 0 {
		words = []string{""}
	}
	before, typed := words[:len(words)-1], words[len(words)-1]
	r, err := a.route(before)
	if err != nil {
		return Suggestions{}, err
	}
	if r.command == nil {
		return Suggestions{Values: commandNames(r, typed)}, nil
	}
	if r.help {
		return Suggestions{}, nil
	}
	return a.completeWord(r.command, r.rest, typed)
}

func commandNames[I any](r route[I], typed string) []string {
	var names []string
	for _, c := range r.table.Commands {
		names = appendMatch(names, typed, c.names()...)
	}
	if !r.help {
		if r.group == nil {
			names = appendMatch(names, typed, "help")
		}
		if typed != "" {
			names = appendMatch(names, typed, "--help", "-h")
		}
		if _, ok := r.table.Lookup("--version"); ok && typed != "" {
			names = appendMatch(names, typed, "--version")
		}
	}
	return names
}

// appendMatch adds the first of spellings that starts with typed: an alias is
// only worth suggesting to someone who is typing it.
func appendMatch(to []string, typed string, spellings ...string) []string {
	for _, s := range spellings {
		if strings.HasPrefix(s, typed) {
			return append(to, s)
		}
	}
	return to
}

func (a *App[I]) completeWord(c *Command[I], before []string, typed string) (Suggestions, error) {
	call := a.discardCall(c)
	b, err := a.bind(c, call)
	if err != nil {
		return Suggestions{}, err
	}
	b.fs.SetOutput(io.Discard)
	line := flags.ParsePartial(b.fs, before, c.TextAfter)
	call.Args, call.isSet = line.Args, map[string]bool{}
	for _, f := range b.flags {
		set := slices.ContainsFunc(f.Names, func(n string) bool { _, ok := line.Given[n]; return ok })
		for _, n := range f.Names {
			call.isSet[n] = set
		}
	}
	// A bad variable is for the command itself to report.
	_ = flags.ApplyEnv(b.fs, b.flags, a.lookupEnv)
	lookup := func(w Word) ([]string, error) {
		if c.Complete == nil {
			return nil, nil
		}
		w.given = a.byEveryName(b.flags, line.Given)
		return c.Complete(b.inv, w)
	}

	name, assigned := line.Awaits, ""
	if line.AwaitsOptional && strings.HasPrefix(typed, "-") {
		name = ""
	}
	if name == "" && !line.NoFlags && strings.HasPrefix(typed, "-") {
		var hasValue bool
		if name, _, hasValue = strings.Cut(strings.TrimLeft(typed, "-"), "="); !hasValue {
			return Suggestions{Values: flagNames(b.flags, call, typed)}, nil
		}
		assigned = typed[:strings.Index(typed, "=")+1]
	}
	if name != "" || assigned != "" {
		i := slices.IndexFunc(b.flags, func(f flags.Flag) bool { return slices.Contains(f.Names, name) })
		if i < 0 {
			return Suggestions{}, nil
		}
		return completeFlag(b.flags[i], assigned, typed[len(assigned):], lookup)
	}

	n := len(call.Args)
	if n >= c.MaxArgs || c.TextAfter > 0 && n >= c.TextAfter {
		return Suggestions{}, nil
	}
	values, err := lookup(Word{Typed: typed})
	if err != nil {
		return Suggestions{}, err
	}
	return Suggestions{Values: matching(values, "", typed), Files: flags.IsPath(argName(c.Args, n))}, nil
}

func flagNames(bound []flags.Flag, call *Call, typed string) []string {
	var names []string
	for _, f := range bound {
		if call.IsSet(f.Names[0]) && !f.Repeatable {
			continue
		}
		byLength := slices.SortedStableFunc(slices.Values(f.Names), func(a, b string) int { return cmp.Compare(len(b), len(a)) })
		var spellings []string
		for _, n := range byLength {
			spellings = append(spellings, flags.Dashed(n), "-"+n)
		}
		names = appendMatch(names, typed, spellings...)
	}
	return appendMatch(names, typed, "--help", "-h")
}

// completeFlag suggests values for f. before is what precedes the value in
// the same word: "--type=" or nothing.
func completeFlag(f flags.Flag, before, typed string, lookup func(Word) ([]string, error)) (Suggestions, error) {
	if f.Secret || f.Value == "" {
		return Suggestions{}, nil
	}
	s := Suggestions{Files: flags.IsPath(f.Value), More: strings.HasSuffix(f.Value, ",...")}
	var chosen []string
	if s.More {
		done := typed[:strings.LastIndex(typed, ",")+1]
		for item := range strings.SplitSeq(done, ",") {
			chosen = append(chosen, strings.TrimPrefix(item, "!"))
		}
		if strings.HasPrefix(typed[len(done):], "!") {
			done += "!"
		}
		before, typed = before+done, typed[len(done):]
	}
	values := f.Choices
	if len(values) == 0 {
		var err error
		if values, err = lookup(Word{Flag: f.Names[0], Typed: typed}); err != nil {
			return Suggestions{}, err
		}
	}
	values = slices.DeleteFunc(slices.Clone(values), func(v string) bool { return slices.Contains(chosen, v) })
	s.Values = matching(values, before, typed)
	return s, nil
}

// matching is the values that start with typed, each after before. A value
// with a control character can't be typed, and would garble the terminal.
func matching(values []string, before, typed string) []string {
	var match []string
	for _, v := range values {
		if v != "" && strings.HasPrefix(v, typed) && !strings.ContainsFunc(v, unicode.IsControl) {
			match = append(match, before+v)
		}
	}
	return match
}

// argName is what a synopsis like "<id> [path]..." calls argument n.
func argName(synopsis string, n int) string {
	names := strings.Fields(synopsis)
	if n >= len(names) {
		if !strings.Contains(synopsis, "...") {
			return ""
		}
		n = len(names) - 1
	}
	return strings.Trim(names[n], "<>[].")
}

// answer replies to a completion script. args are the shell and what its
// script passes. A failed lookup is an answer without suggestions.
func (a *App[I]) answer(args []string) error {
	if len(args) != 3 || args[0] != "bash" {
		return UsageError(errors.New("bad completion query"))
	}
	q := bash.Parse(args[1], args[2])
	s := Suggestions{Files: true}
	if !q.Redirect {
		s, _ = a.Complete(q.Words)
	}
	_, err := io.WriteString(a.Stdout, q.Reply(s.Values, s.Files, s.More))
	return err
}
