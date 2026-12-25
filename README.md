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
app := &cli.App[*cli.Call]{
	Table: table, Stdout: os.Stdout, Stderr: os.Stderr,
	Shared: func(_ *cli.Command[*cli.Call], c *cli.Call) (*cli.Call, []any) { return c, nil },
}
err = app.Dispatch(os.Args[1:])
if err != nil && !errors.Is(err, cli.ErrShown) {
	fmt.Fprintln(os.Stderr, err)
}
os.Exit(cli.ExitCode(err))
```

- Flags may come before, after or between arguments, with one dash or two.
  `--` ends them: everything after it is an argument.
- `-h`/`--help` and `help [command]` print help to stdout and exit 0. Help for
  an unknown command is a usage error.
- A program with a `version` command also answers to `--version`.
- Exit status: 0 success, 1 failure, 2 usage error, 3 config error. An error
  never exits 0.
- Call `app.Check()` from a test in each program. It catches options that can't
  be bound, which otherwise only show when that command is run.

## Layout

- `.` (package `cli`): command table, dispatch, help, exit codes, version.
- `flags/`: flags from tagged structs, and flag and argument parsing.
- `internal/suggest/`: "did you mean" matching.

## Scope

In: command table and nesting, flag and argument parsing, validation,
generated help and command reference, output and error conventions, exit
codes, signal handling, shell completion, test helpers.

Out: config file loading, TUIs, logging, and anything specific to one tool.
