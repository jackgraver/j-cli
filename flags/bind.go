package flags

import (
	"flag"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Flag describes one flag Bind registered, for help and for telling
// which flags an invocation set.
type Flag struct {
	// Names is the flag's name followed by its aliases ("verbose", "v").
	Names []string `json:"names"`
	// Value names the flag's argument in help ("path"); "" for a bool.
	Value string `json:"value,omitempty"`
	// Bare is the value the flag has when given without one, or "" if it
	// needs one.
	Bare string `json:"bare,omitempty"`
	Help string `json:"help,omitempty"`
	// Default is the preset value as help shows it; "" when it's the
	// zero value, which help doesn't mention, or a secret.
	Default string `json:"default,omitempty"`
	// Env is the environment variable that sets the flag when the command
	// line doesn't, or "".
	Env string `json:"env,omitempty"`
	// Secret flags never have a value printed, in help or in errors.
	Secret bool `json:"secret,omitempty"`
	// Repeatable flags collect every value they are given.
	Repeatable bool `json:"repeatable,omitempty"`
	// Choices are the values the flag takes, if they are fixed: those of a
	// Value like "text|json", or else of the field's type (see Chooser).
	Choices []string `json:"choices,omitempty"`
}

// Chooser is implemented by the type of a flag that takes one of a few
// values, or a comma-separated list of them, so completion and help know them.
type Chooser interface{ Choices() []string }

// Synopsis is how help spells the flag: "-v, --verbose", "--tail N", or
// "--pull [host]" if the value is optional.
// One-letter names take one dash and longer ones two, though Parse
// accepts either.
func (f Flag) Synopsis() string {
	names := make([]string, len(f.Names))
	for i, n := range f.Names {
		names[i] = Dashed(n)
	}
	// Short spellings first, the way most tools list them.
	if len(f.Names) > 1 && len(f.Names[0]) > 1 && len(f.Names[len(f.Names)-1]) == 1 {
		names = append(names[len(names)-1:], names[:len(names)-1]...)
	}
	s := strings.Join(names, ", ")
	if f.Bare != "" {
		s += " [" + f.Value + "]"
	} else if f.Value != "" {
		s += " " + f.Value
	}
	return s
}

// Description is what help says about the flag: its help text, then what
// else a caller needs to know, "at most this many (default 20) [$LIMIT]".
func (f Flag) Description() string {
	s := f.Help
	if len(f.Choices) > 0 && !strings.Contains(f.Value, "|") {
		s += " (values: " + strings.Join(f.Choices, ", ") + ")"
	}
	if f.Repeatable {
		s += " (repeatable)"
	}
	if f.Bare != "" {
		s += " (without a value: " + f.Bare + ")"
	}
	if f.Default != "" {
		s += " (default " + f.Default + ")"
	}
	if f.Env != "" {
		s += " [$" + f.Env + "]"
	}
	return strings.TrimSpace(s)
}

// Dashed is how help and errors spell a flag name: "-v", "--verbose".
func Dashed(name string) string {
	if len(name) == 1 {
		return "-" + name
	}
	return "--" + name
}

// Bind registers a flag on fs for every tagged field of the struct
// opts points to, so a command declares its flags as data:
//
//	type serveOpts struct {
//		Verbose bool          `flag:"verbose,v" help:"say more"`
//		Commit  string        `flag:"commit" value:"rev" help:"build this commit"`
//		Keep    time.Duration `flag:"keep" env:"APP_KEEP" help:"how long to keep samples"`
//		Token   string        `flag:"token" env:"APP_TOKEN" secret:"true" help:"bearer token"`
//		Pull    []string      `flag:"pull" help:"host to pull from"`
//	}
//
// The tag's first name is the flag, any others are aliases for it; value
// names the argument in help (default: the field's type), env the variable
// ApplyEnv reads, and secret keeps the value out of help and errors.
//
// bare makes the value optional, and is what the flag is set to without one:
//
//	Pull string `flag:"pull" value:"hosts" bare:"known" help:"hosts to pull from"`
//
// "--pull" means "known" when it comes last or before a word that starts with
// "-". Any other word after it is its value, even one meant as a positional,
// and a value that starts with "-" needs "=": "--pull=-x". A bool or secret
// flag can't have bare.
//
// Shell completion reads value too, so it's worth keeping to these forms:
//
//	value:"text|json"   one of these values
//	value:"path"        a file name, as are "file" and "dir"
//	value:"status,..."  a comma-separated list, where "!" may precede an item
//
// A field is a bool, string, int, time.Duration or []string, or its pointer
// implements flag.Value or encoding.TextUnmarshaler. Its value when Bind
// runs is the flag's default, and parsing writes straight into it. The first
// value given for a []string replaces the default, and later ones are added.
// As in the flag package, a bool flag takes a value only after "=": in
// "--push false", false is a positional.
//
// Fields of an embedded struct are bound too. Other untagged fields are left
// alone, so options can carry what validation works out. An unsupported
// type, an unexported tagged field or a name fs already has is an error
// rather than a flag that silently isn't there.
func Bind(fs *flag.FlagSet, opts any) ([]Flag, error) {
	v := reflect.ValueOf(opts)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return nil, fmt.Errorf("bind flags: want a pointer to a struct, got %T", opts)
	}
	return bindStruct(fs, v.Elem(), nil)
}

func bindStruct(fs *flag.FlagSet, v reflect.Value, flags []Flag) ([]Flag, error) {
	for i := range v.NumField() {
		field := v.Type().Field(i)
		if _, tagged := field.Tag.Lookup("flag"); !tagged {
			if field.Anonymous && field.Type.Kind() == reflect.Struct {
				var err error
				if flags, err = bindStruct(fs, v.Field(i), flags); err != nil {
					return nil, err
				}
			}
			continue
		}
		f, err := bindField(fs, field, v.Field(i))
		if err != nil {
			return nil, fmt.Errorf("bind flags: %s.%s: %w", v.Type().Name(), field.Name, err)
		}
		flags = append(flags, f)
	}
	return flags, nil
}

func bindField(fs *flag.FlagSet, field reflect.StructField, v reflect.Value) (Flag, error) {
	f := Flag{
		Names: strings.Split(field.Tag.Get("flag"), ","),
		Help:  field.Tag.Get("help"),
		Value: field.Tag.Get("value"),
	}
	if !field.IsExported() {
		return f, fmt.Errorf("tagged but unexported, so it can't be set")
	}
	val := newValue(v.Addr().Interface())
	if val == nil {
		return f, fmt.Errorf("unsupported type %s (use bool, string, int, time.Duration, []string, or implement flag.Value or encoding.TextUnmarshaler)", field.Type)
	}
	if val.isBool && f.Value != "" {
		return f, fmt.Errorf("a bool flag takes no value")
	}
	if f.Value == "" {
		f.Value = val.defaultLabel
	}
	if val.isBool {
		f.Value = ""
	}
	f.Repeatable = val.list
	if env, ok := field.Tag.Lookup("env"); ok {
		if env == "" || strings.ContainsAny(env, "$= ") {
			return f, fmt.Errorf("bad environment variable name %q", env)
		}
		f.Env = env
	}
	if secret, ok := field.Tag.Lookup("secret"); ok {
		if secret != "true" {
			return f, fmt.Errorf(`secret:%q: use secret:"true" or leave it out`, secret)
		}
		f.Secret, val.secret = true, true
	}
	if bare, ok := field.Tag.Lookup("bare"); ok {
		if err := checkBare(bare, val, field.Type); err != nil {
			return f, err
		}
		f.Bare, val.bare = bare, bare
	}
	if !f.Secret {
		f.Choices = choices(f.Value, v.Addr().Interface())
	}
	if !v.IsZero() {
		f.Default = val.String()
	}
	for _, n := range f.Names {
		if n == "" || strings.HasPrefix(n, "-") || strings.ContainsAny(n, " =") {
			return f, fmt.Errorf("bad flag name %q", n)
		}
		if fs.Lookup(n) != nil {
			return f, fmt.Errorf("flag %s is already defined", Dashed(n))
		}
		fs.Var(val, n, f.Help)
	}
	return f, nil
}

func checkBare(bare string, val *value, typ reflect.Type) error {
	switch {
	case val.isBool:
		return fmt.Errorf("a bool flag takes no bare value")
	case val.secret:
		return fmt.Errorf("a secret flag can't have a bare value, which help would show")
	case bare == "":
		return fmt.Errorf("empty bare value")
	}
	scratch := reflect.New(typ).Interface()
	if _, ok := scratch.(flag.Value); ok {
		// Its Set may need state that only the real field has.
		return nil
	}
	if err := newValue(scratch).Set(bare); err != nil {
		return fmt.Errorf("bad bare value %q: %w", bare, err)
	}
	return nil
}

func choices(value string, field any) []string {
	if c, ok := field.(Chooser); ok {
		return c.Choices()
	}
	if strings.Contains(value, "|") && !IsPath(value) {
		return strings.Split(value, "|")
	}
	return nil
}

// IsPath reports whether a value or argument with this name in help is a file
// name: "path", "file" or "dir", also as one of several ("name|dir").
func IsPath(name string) bool {
	return slices.ContainsFunc(strings.Split(name, "|"), func(n string) bool {
		return n == "path" || n == "file" || n == "dir"
	})
}
