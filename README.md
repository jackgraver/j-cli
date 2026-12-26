# j-cli

The command-line library shared by my Go tools (j-cicd, j-task, vpsm).

```go
import cli "github.com/jackgraver/j-cli"
```

Status: pre-1.0, so a new `v0.x` minor version may break the API.

## Example

```go
type greetOpts struct {
	Loud bool `flag:"loud,l" help:"shout"`
}

table, err := cli.NewTable("hello", []string{"Commands"},
	cli.NewCommand(cli.Command[*cli.Call]{
		Name: "greet", Group: "Commands", Summary: "greet someone",
		Args: "<name>", MinArgs: 1, MaxArgs: 1,
	}, greetOpts{}, func(_ context.Context, c *cli.Call, o *greetOpts) error {
		msg := "hello " + c.Args[0]
		if o.Loud {
			msg = strings.ToUpper(msg)
		}
		_, err := fmt.Fprintln(c.Stdout, msg)
		return err
	}))
// handle err
app := &cli.App[*cli.Call]{Table: table}
app.Main()
```

- Flags may come before, after or between arguments, with one dash or two.
  `--` ends them: everything after it is an argument.
- `cli.NewGroup` nests commands (`prog project area add`), to any depth, with
  help, aliases and suggestions at each level.
- `cli.NewSingle` makes the table of a program that is one command, run without
  naming it: `prog [path...] [flags]`.
- `Command.Details` adds text, such as examples, to a command's own help.
- `-h`/`--help` and `help [command]` print help to stdout and exit 0. Help for
  an unknown command is a usage error.
- A command that needs arguments but is given nothing at all prints its help to
  stderr, then the error, and exits 2. An `App.OnError` of your own gets that
  help as `Failure.Help`. A group, or a program with commands, also prints its
  help.
- A program with a `version` command also answers to `--version`.
- `App.Main` runs the command, prints an error as `prog: message` and exits.
  `App.Run` returns the exit status, and `App.Dispatch` the error.
- A command with `Interrupt` set gets a context that Ctrl-C or SIGTERM cancels.
  A second one kills the process.
- Exit status: 0 success, 1 failure, 2 usage error, 3 config error, 130 or 143
  stopped by Ctrl-C or SIGTERM. An error never exits 0.
- Usage errors say what to do next: the nearest command or flag, or the usage
  line. `cli.WithHint` does the same for a program's own errors.
- Call `app.Check()` from a test in each program. It catches options that can't
  be bound, which otherwise only show when that command is run.

## Flags

```go
type serveOpts struct {
	Level slog.Level    `flag:"level,l" help:"log level"`
	Keep  time.Duration `flag:"keep" env:"APP_KEEP" help:"how long to keep samples"`
	Pull  []string      `flag:"pull" env:"APP_PULL" help:"host to pull from"`
	Token string        `flag:"token" env:"APP_TOKEN" secret:"true" help:"bearer token"`
}
```

- Types: `bool`, `string`, `int`, `time.Duration`, `[]string` (repeatable), and
  anything whose pointer implements `flag.Value` or `encoding.TextUnmarshaler`.
- `env` names a variable to use when the flag isn't given. An empty variable
  counts as unset, one for a `[]string` is split at commas, and a bad value is a
  config error (exit 3).
- `secret:"true"` keeps the value out of help and errors.
- `Call.IsSet` is true only for flags given on the command line.
- `Command.TextAfter: 1` keeps everything after the first argument as text, so
  `prog note 12 drop the --force flag` works without quoting. Flags go before it.

## Optional conventions

Two packages hold conventions a program can take or leave:

- `guide`: `guide.Command` makes a `guide` command from embedded Markdown. It
  adds a reference of every command and flag, generated from the table.
  `--short` prints only the summary, and `--json` only the reference, as JSON.
- `output`: a `-o text|json` flag, and `output.Errors` for `App.OnError`, which
  reports errors as one JSON object when the caller asked for JSON, usage errors
  included. For a different flag, pass `output.Errors` your own test:

```go
app.OnError = output.Errors(func(flags map[string]string) bool { return flags["json"] == "true" })
```

```json
{"status":"error","kind":"usage","error":"unknown flag --nope (...)","hint":"...","exit_code":2}
```

## Agents and people

The tools are run by AI agents as much as by people, so for both:

- Errors name the next command to run, and never exit 0.
- Data goes to stdout and prose to stderr.
- The library never prompts, pages, or adds colour.
- One look at a program's help shows every command, those in groups included.

## Layout

- `.` (package `cli`): command table, dispatch, help, exit codes, signals,
  version.
- `guide/`, `output/`: the optional conventions above.
- `flags/`: flags from tagged structs, and flag and argument parsing.
- `internal/suggest/`: "did you mean" matching.

## Scope

In: command table and nesting, flag and argument parsing, validation,
generated help and command reference, output and error conventions, exit
codes, signal handling, shell completion, test helpers.

Out: config file loading, TUIs, logging, and anything specific to one tool.
