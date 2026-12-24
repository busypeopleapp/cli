package app

import (
	"context"

	"github.com/urfave/cli/v3"
)

// nameUnknown gives cmd and its subcommands, those that only group others,
// an action that shows their help, or names the command that doesn't exist:
// urfave/cli's own exits with 3, which is "not signed in" here.
func nameUnknown(st *State, cmd *cli.Command) {
	if cmd.Action == nil && len(cmd.Commands) > 0 {
		if cmd.Metadata == nil {
			cmd.Metadata = map[string]any{}
		}
		cmd.Metadata[metaGroup] = true
		cmd.Action = func(_ context.Context, cmd *cli.Command) error { return groupAction(st, cmd) }
	}
	for _, sub := range cmd.Commands {
		nameUnknown(st, sub)
	}
}

// groupAction shows the help of cmd, which only groups others, or of the
// command that "help" names after it; any other argument is a command that
// doesn't exist.
func groupAction(st *State, cmd *cli.Command) error {
	args := cmd.Args().Slice()
	if len(args) > 0 && args[0] == helpName {
		for _, name := range args[1:] {
			sub := cmd.Command(name)
			if sub == nil {
				return unknownCommand(st, cmd, name)
			}
			cmd = sub
		}
		args = nil
	}
	if len(args) > 0 {
		return unknownCommand(st, cmd, args[0])
	}
	if cmd.Root() == cmd {
		return cli.ShowRootCommandHelp(cmd)
	}
	return cli.ShowSubcommandHelp(cmd)
}

// unknownCommand is the error of name, which is no command of cmd. It
// suggests the closest one, when there is one close enough.
func unknownCommand(st *State, cmd *cli.Command, name string) error {
	loc, group := st.Locale, cmd.FullName()
	if closest := cli.SuggestCommand(cmd.VisibleCommands(), name); edits(name, closest) <= (len(name)+1)/3 {
		return UsageError{
			Err: loc.Errorf("%[1]s has no command %[2]s: did you mean %[1]s %[3]s?", group, name, closest),
		}
	}
	return UsageError{Err: loc.Errorf("%[1]s has no command %[2]s: %[1]s --help lists them", group, name)}
}

// wrongFlag is the error of a flag of cmd that can't be read. When cmd only
// groups others, what comes before the flag is a command that doesn't
// exist: it is what is wrong, not the flag it would have.
func wrongFlag(st *State, cmd *cli.Command, err error) error {
	group, _ := cmd.Metadata[metaGroup].(bool)
	if name := cmd.Args().First(); group && name != "" && cmd.Command(name) == nil {
		return unknownCommand(st, cmd, name)
	}
	return UsageError{Err: err}
}

// metaGroup is the key of the Metadata of a command that only groups others.
const metaGroup = "group"

// edits is how many letters to add, remove or replace to make b of a.
func edits(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diagonal := row[0]
		row[0] = i + 1
		for j := range len(b) {
			replaced := diagonal
			if a[i] != b[j] {
				replaced++
			}
			diagonal = row[j+1]
			row[j+1] = min(replaced, diagonal+1, row[j]+1)
		}
	}
	return row[len(b)]
}
