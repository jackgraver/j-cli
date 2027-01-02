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
- `bare:"known"` makes the value optional: `--pull` at the end or before another
  flag means `--pull=known`. Any other word after it is still its value, so
  arguments go before it: `prog host web-01 --pull`. A value that starts with
  `-` needs `=`.
- `Call.IsSet` is true only for flags given on the command line.
- `Command.TextAfter: 1` keeps everything after the first argument as text, so
  `prog note 12 drop the --force flag` works without quoting. Flags go before it.
- Add `Command.WrapsProgram` if that first argument is a program to run:
  `prog run cat -- -file` then keeps the `--`, which is dropped before text.

## Guide for agents

Every program with commands has a `guide` command, which tells AI agents how to
use the version that is installed. `guide.Command` makes one from embedded
Markdown:

```go
//go:embed guide.md
var guideText string

var doc = guide.Doc{Text: guideText, Version: version}

// in the table:
guide.Command(cli.Command[*cli.Call]{Group: "Help"}, doc),
```

- It adds a reference of every command and flag, generated from the table.
  `--short` prints only the start of the guide, to the end of its
  `## Short version` section, and `--json` only the reference, as JSON.
- `app.Check()` fails without a top-level `guide`. A handwritten one counts too.
  A program agents don't run sets `App.NoGuide` to the reason. `cli.NewSingle`
  programs are exempt.
- `doc.Check()`, also for a test, fails if the guide is empty or has no short
  version.
- The program's help ends by sending agents to the guide.

## Optional conventions

These packages hold conventions a program can take or leave:

- `completion`: `completion.Command` makes a command that sets up Tab
  completion (see below).
- `output`: a `-o text|json` flag, and `output.Errors` for `App.OnError`, which
  reports errors as one JSON object when the caller asked for JSON, usage errors
  included. For a different flag, pass `output.Errors` your own test:

```go
app.OnError = output.Errors(func(flags map[string]string) bool { return flags["json"] == "true" })
```

```json
{"status":"error","kind":"usage","error":"unknown flag --nope (...)","hint":"...","exit_code":2}
```

## Shell completion

For bash. A program opts in with a line in its table, naming every command it's
installed as (none: the program's name):

```go
completion.Command(command{Group: "Help"}, "j-task", "jt"),
```

Its user then runs `j-task completion install` once. That writes a small script
for each name where the bash-completion package loads it on demand, so `.bashrc`
stays as it is. The script asks the program for suggestions, so it doesn't go
stale. `j-task completion bash` prints it instead.

Commands, aliases, `help` and flag names complete from the table. Values come
from what a flag already says about itself:

```go
type listOpts struct {
	Format string `flag:"o" value:"text|json" help:"output"`           // one of these
	Type   Type   `flag:"type" help:"only this type"`                  // Type's Choices() []string
	Status Match  `flag:"status" value:"status,..." help:"only these"` // a list: ready,!triage
	Body   string `flag:"body-file" value:"path" help:"read it from a file"`
}
```

`path`, `file` and `dir` mean a file name, in `Command.Args` too
(`"<name> [path]"`), and bash completes those itself. Anything else, such as
ids, comes from `Command.Complete`:

```go
Complete: func(inv *invocation, w cli.Word) ([]string, error) {
	switch {
	case w.Flag == "p":
		return projectNames()
	case w.Flag == "area":
		return areaNames(w.Given("p"))
	case w.Flag == "" && len(inv.Args) == 0: // the first argument
		return ticketIDs()
	}
	return nil, nil
},
```

It runs on each Tab, without the command, `Validate` or a complete command line,
so keep it local and quick. An error or panic means no suggestions. To see it,
call `app.Complete` from a test: `app.Complete([]string{"show", "api-"})`. The
values of `secret` flags are never looked up or suggested.

A `cli.NewSingle` program has no commands to add this to, but can call
`completion.Script` or `completion.Install` itself.

## Agents and people

The tools are run by AI agents as much as by people, so for both:

- Errors name the next command to run, and never exit 0.
- Data goes to stdout and prose to stderr.
- The library never prompts, pages, or adds colour.
- One look at a program's help shows every command, those in groups included.

## Layout

- `.` (package `cli`): command table, dispatch, help, exit codes, signals,
  version.
- `guide/`: the guide command.
- `completion/`, `output/`: the optional conventions above.
- `flags/`: flags from tagged structs, and flag and argument parsing.
- `internal/bash/`: the completion script and its side of the conversation. The
  suggestions themselves are `App.Complete`'s, for any shell.
- `internal/suggest/`: "did you mean" matching.

## Scope

In: command table and nesting, flag and argument parsing, validation,
generated help and command reference, output and error conventions, exit
codes, signal handling, shell completion, test helpers.

Out: config file loading, TUIs, logging, and anything specific to one tool.
