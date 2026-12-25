# j-cli

The command-line library shared by my Go tools (j-cicd, j-task, vpsm).

```go
import cli "github.com/jackgraver/j-cli"
```

Status: scaffold only. The first version will be extracted from j-cicd's
`internal/cli`.

## Scope

In: command table and nesting, flag and argument parsing, validation,
generated help and command reference, output and error conventions, exit
codes, signal handling, shell completion, test helpers.

Out: config file loading, TUIs, logging, and anything specific to one tool.
