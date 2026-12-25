package flags

import (
	"errors"
	"flag"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type bindOpts struct {
	NoPush  bool   `flag:"no-push" help:"skip the push"`
	Verbose bool   `flag:"verbose,v" help:"say more"`
	Config  string `flag:"config" value:"path" help:"config file"`
	Method  string `flag:"method" help:"how"`
	Limit   int    `flag:"n,limit" help:"at most"`
	derived int    // untagged: not a flag
}

func TestBindParsesIntoTheStruct(t *testing.T) {
	o := bindOpts{Method: "merge", Limit: 20}
	fs := flag.NewFlagSet("x", flag.ContinueOnError)
	flags, err := Bind(fs, &o)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.Parse([]string{"--no-push", "-v", "--config=/c", "--limit", "5"}); err != nil {
		t.Fatal(err)
	}
	want := bindOpts{NoPush: true, Verbose: true, Config: "/c", Method: "merge", Limit: 5}
	if o != want {
		t.Errorf("parsed %+v, want %+v", o, want)
	}
	if fs.Lookup("derived") != nil {
		t.Error("an untagged field became a flag")
	}

	got := map[string]Flag{}
	for _, f := range flags {
		got[f.Names[0]] = f
	}
	for name, want := range map[string]struct{ synopsis, def string }{
		"no-push": {"--no-push", ""},
		"verbose": {"-v, --verbose", ""},
		"config":  {"--config path", ""},
		"method":  {"--method string", `"merge"`},
		"n":       {"-n, --limit int", "20"},
	} {
		if f := got[name]; f.Synopsis() != want.synopsis || f.Default != want.def {
			t.Errorf("%s: synopsis %q default %q, want %q %q", name, f.Synopsis(), f.Default, want.synopsis, want.def)
		}
	}
	if len(flags) != 5 {
		t.Errorf("got %d flags, want 5", len(flags))
	}
}

type badEmbed struct {
	F float64 `flag:"f"`
}

func TestBindRejects(t *testing.T) {
	cases := map[string]any{
		"not a pointer": bindOpts{},
		"not a struct":  new(int),
		"unsupported": &struct {
			D float64 `flag:"d"`
		}{},
		"in an embedded struct": &struct{ badEmbed }{},
		"empty env": &struct {
			S string `flag:"s" env:""`
		}{},
		"env with a dollar": &struct {
			S string `flag:"s" env:"$X"`
		}{},
		"secret not true": &struct {
			S string `flag:"s" secret:"yes"`
		}{},
		"unexported": &struct {
			x bool `flag:"x"`
		}{},
		"empty name": &struct {
			X bool `flag:"x,"`
		}{},
		"dashed name": &struct {
			X bool `flag:"-x"`
		}{},
		"bool with value": &struct {
			X bool `flag:"x" value:"v"`
		}{},
		"same name twice": &struct {
			A bool `flag:"a"`
			B bool `flag:"a"`
		}{},
	}
	for name, opts := range cases {
		fs := flag.NewFlagSet("x", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		if _, err := Bind(fs, opts); err == nil {
			t.Errorf("%s: Bind(%s) succeeded", name, reflect.TypeOf(opts))
		}
	}
}

func TestIntFlagsAreDecimal(t *testing.T) {
	for arg, want := range map[string]string{
		"010": "10", "-3": "-3",
		"0x10": "error", "1.5": "error", "": "error", "99999999999999999999": "error",
	} {
		var o struct {
			N int `flag:"n"`
		}
		fs := flag.NewFlagSet("x", flag.ContinueOnError)
		if _, err := Bind(fs, &o); err != nil {
			t.Fatal(err)
		}
		_, err := Parse(fs, []string{"-n", arg})
		got := strconv.Itoa(o.N)
		if err != nil {
			got = "error"
		}
		if got != want {
			t.Errorf("-n %q: got %s, want %s", arg, got, want)
		}
	}
}

// level is a TextUnmarshaler, as slog.Level is.
type level struct{ name string }

func (l *level) UnmarshalText(b []byte) error {
	if s := string(b); s == "warn" || s == "info" {
		l.name = s
		return nil
	}
	return errors.New("want info or warn")
}
func (l *level) MarshalText() ([]byte, error) { return []byte(l.name), nil }

// count is a flag.Value that takes no argument, like -vvv.
type count int

func (c *count) String() string   { return strconv.Itoa(int(*c)) }
func (c *count) Set(string) error { *c++; return nil }
func (c *count) IsBoolFlag() bool { return true }

type common struct {
	JSON bool `flag:"json"`
}

type typedOpts struct {
	common
	Keep  time.Duration `flag:"keep" env:"KEEP" help:"how long"`
	Pull  []string      `flag:"pull,p" env:"PULL" help:"hosts"`
	Level level         `flag:"level" env:"LEVEL" help:"log level"`
	Loud  count         `flag:"v" help:"louder"`
	Token string        `flag:"token" env:"TOKEN" secret:"true" help:"bearer token"`
	Port  int           `flag:"port" env:"PORT" secret:"true"`
}

func bindTyped(t *testing.T) (*typedOpts, *flag.FlagSet, []Flag) {
	t.Helper()
	o := &typedOpts{Keep: 168 * time.Hour, Pull: []string{"a", "b"}, Level: level{"info"}, Token: "hunter2"}
	fs := flag.NewFlagSet("x", flag.ContinueOnError)
	bound, err := Bind(fs, o)
	if err != nil {
		t.Fatal(err)
	}
	return o, fs, bound
}

func TestTypedFlags(t *testing.T) {
	o, fs, _ := bindTyped(t)
	defaults := o.Pull
	args := strings.Fields("-json -keep 90s --pull x,y -p z -level warn -v -v --token=t")
	if _, err := Parse(fs, args); err != nil {
		t.Fatal(err)
	}
	want := typedOpts{common: common{true}, Keep: 90 * time.Second, Pull: []string{"x,y", "z"}, Level: level{"warn"}, Loud: 2, Token: "t"}
	if !reflect.DeepEqual(*o, want) {
		t.Errorf("parsed %+v, want %+v", *o, want)
	}
	if !slices.Equal(defaults, []string{"a", "b"}) {
		t.Errorf("parsing wrote into the default's array: %q", defaults)
	}
}

func TestFlagDescriptions(t *testing.T) {
	_, fs, bound := bindTyped(t)
	for i, want := range []string{
		"--json: ",
		"--keep duration: how long (default 168h) [$KEEP]",
		"-p, --pull string: hosts (repeatable) (default a,b) [$PULL]",
		"--level value: log level (default info) [$LEVEL]",
		"-v: louder",
		"--token string: bearer token [$TOKEN]",
	} {
		if got := bound[i].Synopsis() + ": " + bound[i].Description(); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	if d := fs.Lookup("token").DefValue; d != "" {
		t.Errorf("the flag package was given the secret default %q to print", d)
	}
}

func TestShortDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		time.Hour: "1h", 90 * time.Minute: "1h30m", 10 * time.Minute: "10m", 90 * time.Second: "1m30s", 0: "0s", 10 * time.Second: "10s",
		time.Hour + time.Second: "1h0m1s",
	} {
		if got := shortDuration(d); got != want {
			t.Errorf("%v: got %s, want %s", d, got, want)
		}
	}
}

func TestApplyEnv(t *testing.T) {
	for _, tc := range []struct {
		name, args string
		env        map[string]string
		want       func(*typedOpts) bool
	}{
		{"env over default", "", map[string]string{"KEEP": "5m", "PULL": "x, y,", "TOKEN": "t"},
			func(o *typedOpts) bool {
				return o.Keep == 5*time.Minute && slices.Equal(o.Pull, []string{"x", "y"}) && o.Token == "t"
			}},
		{"flag over env", "-keep 1s -p z", map[string]string{"KEEP": "5m", "PULL": "x"},
			func(o *typedOpts) bool { return o.Keep == time.Second && slices.Equal(o.Pull, []string{"z"}) }},
		{"flag over a bad env", "-keep 1s", map[string]string{"KEEP": "soon"},
			func(o *typedOpts) bool { return o.Keep == time.Second }},
		{"empty is unset", "", map[string]string{"KEEP": "", "PULL": " , "},
			func(o *typedOpts) bool { return o.Keep == 168*time.Hour && slices.Equal(o.Pull, []string{"a", "b"}) }},
	} {
		o, fs, bound := bindTyped(t)
		if _, err := Parse(fs, strings.Fields(tc.args)); err != nil {
			t.Fatal(err)
		}
		err := ApplyEnv(fs, bound, func(n string) (string, bool) { v, ok := tc.env[n]; return v, ok })
		if err != nil || !tc.want(o) {
			t.Errorf("%s: %+v, %v", tc.name, *o, err)
		}
	}
}

func TestInvalidValuesAndSecrets(t *testing.T) {
	for _, tc := range []struct{ arg, env, want string }{
		{"--keep=soon", "", `invalid value "soon" for flag --keep: want a duration like 90s or 1h30m`},
		{"", "KEEP", `invalid value "hunter2" for $KEEP: want a duration like 90s or 1h30m`},
		{"--level=loud", "", `invalid value "loud" for flag --level: want info or warn`},
		{"--port=hunter2", "", "invalid value for flag --port"},
		{"", "PORT", "invalid value for $PORT"},
		{"---port=hunter2", "", `bad flag syntax "---port"`},
		{"--prot=hunter2", "", "unknown flag --prot"},
	} {
		_, fs, bound := bindTyped(t)
		var args []string
		if tc.arg != "" {
			args = []string{tc.arg}
		}
		_, err := Parse(fs, args)
		if err == nil {
			err = ApplyEnv(fs, bound, func(n string) (string, bool) { return "hunter2", n == tc.env })
		}
		if err == nil || err.Error() != tc.want {
			t.Errorf("%q $%s: got %v, want %s", tc.arg, tc.env, err, tc.want)
		}
	}
}
