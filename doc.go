// Package cli is the command boundary shared by the j-* tools: the command
// table (Table, Command, NewCommand, NewGroup), the dispatcher that parses an
// invocation and runs its command (App), generated help, the exit codes and
// ExitError. Package flags binds each command's options.
//
// It writes only to the io.Writers it is given. App.Main is the exception:
// it connects a program to the process's arguments, streams and exit status.
//
// Package guide makes the guide for AI agents that App.Check wants every
// program to have. Packages completion and output are optional conventions.
package cli
