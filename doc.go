// Package cli is the command boundary shared by the j-* tools: the command
// table (Table, Command, NewCommand, NewGroup), the dispatcher that parses an
// invocation and runs its command (App), generated help, the exit codes and
// ExitError. Package flags binds each command's options.
//
// It writes only to the io.Writers it is given; reaching for os.Stdout,
// logging and calling os.Exit stay in each program's package main.
package cli
