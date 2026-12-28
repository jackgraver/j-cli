package flags

import (
	"encoding"
	"errors"
	"flag"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type value struct {
	set          func(string) error
	get          func() string
	defaultLabel string
	isBool       bool
	bare         string // the value when given without one; "" if it needs one
	list         bool
	secret       bool
}

func (v *value) Set(s string) error { return v.set(s) }

// String is the current value, or "" for a secret: the flag package copies
// it into the flag's printable default.
func (v *value) String() string {
	if v.get == nil || v.secret {
		return ""
	}
	return v.get()
}

func (v *value) IsBoolFlag() bool { return v.isBool }

// newValue makes the value for the field ptr points to, or returns nil if
// its type isn't supported.
func newValue(ptr any) *value {
	switch p := ptr.(type) {
	case flag.Value:
		b, ok := p.(interface{ IsBoolFlag() bool })
		return &value{set: p.Set, get: p.String, defaultLabel: "value", isBool: ok && b.IsBoolFlag()}
	case encoding.TextUnmarshaler:
		return &value{
			set:          func(s string) error { return p.UnmarshalText([]byte(s)) },
			get:          func() string { return textOf(p) },
			defaultLabel: "value",
		}
	case *bool:
		return &value{
			set:    func(s string) error { return parseInto(p, s, strconv.ParseBool, "want true or false") },
			get:    func() string { return strconv.FormatBool(*p) },
			isBool: true,
		}
	case *string:
		return &value{
			set:          func(s string) error { *p = s; return nil },
			get:          func() string { return strconv.Quote(*p) },
			defaultLabel: "string",
		}
	case *int:
		// Not flag.IntVar, which takes Go's prefixes: it silently
		// reads "010" as 8.
		return &value{
			set:          func(s string) error { return parseInto(p, s, strconv.Atoi, "want a whole number") },
			get:          func() string { return strconv.Itoa(*p) },
			defaultLabel: "int",
		}
	case *time.Duration:
		return &value{
			set:          func(s string) error { return parseInto(p, s, time.ParseDuration, "want a duration like 90s or 1h30m") },
			get:          func() string { return shortDuration(*p) },
			defaultLabel: "duration",
		}
	case *[]string:
		given := false
		return &value{
			set: func(s string) error {
				if !given {
					// A new slice: the default's array is shared by
					// every run of the command.
					*p, given = nil, true
				}
				*p = append(*p, s)
				return nil
			},
			get:          func() string { return strings.Join(*p, ",") },
			defaultLabel: "string",
			list:         true,
		}
	}
	return nil
}

func parseInto[T any](p *T, s string, parse func(string) (T, error), want string) error {
	v, err := parse(s)
	if err != nil {
		return errors.New(want)
	}
	*p = v
	return nil
}

func textOf(p any) string {
	switch p := p.(type) {
	case encoding.TextMarshaler:
		if b, err := p.MarshalText(); err == nil {
			return string(b)
		}
	case fmt.Stringer:
		return p.String()
	}
	return ""
}

// shortDuration is d without the zero units String adds: "168h", not
// "168h0m0s".
func shortDuration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
