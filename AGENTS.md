# j-cli

Go library for the command boundary of the j-* tools. See README.md for scope.

- Standard library only, unless the user agrees to a dependency.
- Keep the `go` directive no newer than the oldest consumer's (1.25 today).
- Only the process entry-point helper may touch `os.Stdout`, `os.Args` or
  `os.Exit`; everything else takes writers and returns errors.
- Every parsing rule gets a test, including how it fails.
- Agents are the first users, people a close second: output is plain, compact
  and predictable, errors carry a hint with the next step, and nothing prompts,
  pages or adds colour. Never print a secret's value.
- Before 1.0, breaking changes are fine but go in a new `v0.x` minor tag.

Check: `gofmt -l .`, `go vet ./...`, `go test ./...`.

Commit messages: Conventional Commits (`feat:`, `fix:`, `refactor:`, `docs:`, `test:`, `chore:`).
