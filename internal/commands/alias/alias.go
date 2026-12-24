// Package alias is bp alias: the user's shortcuts, saved in config.toml
// and expanded by internal/aliases when bp starts.
package alias

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/aliases"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/config"
)

// Alias is an alias of bp alias ls, set and rm, in the JSON modes.
type Alias struct {
	Name      string `json:"name"`
	Expansion string `json:"expansion,omitempty"`
}

// Command returns bp alias.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "alias",
		Usage: loc.Get("Manage your shortcuts of bp commands"),
		Description: loc.Get(
			`An alias stands for the start of a command: with bp alias set mine "tasks ls --assignee me", bp mine runs bp tasks ls --assignee me, followed by the words typed after mine. An alias can't have the name of a command, and its expansion is not expanded again.`,
		),
		Commands: []*cli.Command{
			setCommand(st),
			listCommand(st),
			removeCommand(st),
		},
	}
}

func setCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "set",
		Usage:     loc.Get("Create or change an alias"),
		ArgsUsage: loc.Get("<name> <expansion>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Name"), Required: true},
				app.Field{Title: loc.Get("What it stands for, such as tasks ls --assignee me"), Required: true},
			)
			if err != nil {
				return err
			}
			if len(args) < 2 {
				return app.UsageError{
					Err: loc.Errorf(
						`give a name and what it stands for, such as bp alias set mine "tasks ls --assignee me"`,
					),
				}
			}
			name := args[0]
			if !aliases.ValidName(name) {
				return app.UsageError{Err: loc.Errorf("%s can't be an alias: use letters, digits, - and _", name)}
			}
			if app.IsCommand(cmd.Root(), name) {
				return app.UsageError{Err: loc.Errorf("%s is a command of bp: pick another name", name)}
			}
			expansion := join(args[1:])
			words, err := aliases.Split(expansion)
			if err != nil || len(words) == 0 {
				return app.UsageError{Err: loc.Errorf("the expansion %s is not a command line", expansion)}
			}
			cfg, err := config.Load(st.ConfigDir)
			if err != nil {
				return err
			}
			if cfg.Aliases == nil {
				cfg.Aliases = map[string]string{}
			}
			cfg.Aliases[name] = expansion
			if err = config.Save(st.ConfigDir, cfg); err != nil {
				return err
			}
			return st.Printer.Message(
				Alias{Name: name, Expansion: expansion},
				loc.Get("bp %s now runs bp %s", name, expansion),
			)
		},
	}
}

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "list",
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the aliases"),
		Action: func(ctx context.Context, _ *cli.Command) error {
			cfg, err := config.Load(st.ConfigDir)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("NAME"), loc.Get("EXPANSION"))
			for _, name := range slices.Sorted(maps.Keys(cfg.Aliases)) {
				expansion := cfg.Aliases[name]
				if err = w.Add(Alias{Name: name, Expansion: expansion}, name, expansion); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func removeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "rm",
		Aliases:   []string{"remove"},
		Usage:     loc.Get("Remove an alias"),
		ArgsUsage: loc.Get("<name>"),
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 1 {
				return app.UsageError{Err: loc.Errorf("give the name of an alias: see bp alias ls")}
			}
			name := cmd.Args().First()
			cfg, err := config.Load(st.ConfigDir)
			if err != nil {
				return err
			}
			if _, ok := cfg.Aliases[name]; !ok {
				return app.UsageError{Err: loc.Errorf("no alias %s: see bp alias ls", name)}
			}
			delete(cfg.Aliases, name)
			if err = config.Save(st.ConfigDir, cfg); err != nil {
				return err
			}
			return st.Printer.Message(Alias{Name: name}, loc.Get("alias %s removed", name))
		},
	}, complete.Spec{Args: []complete.Func{completeNames(st)}})
}

// join makes one expansion of words given apart (bp alias set mine tasks
// ls), quoting those that Split would cut or change. One word is kept as
// the user wrote it.
func join(words []string) string {
	if len(words) == 1 {
		return words[0]
	}
	quoted := make([]string, len(words))
	for i, w := range words {
		if w != "" && !strings.ContainsAny(w, " \t\n'\"\\") {
			quoted[i] = w
			continue
		}
		quoted[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

// completeNames completes the names of the aliases.
func completeNames(st *app.State) complete.Func {
	return func(context.Context, *cli.Command) ([]complete.Value, error) {
		cfg, err := config.Load(st.ConfigDir)
		if err != nil {
			return nil, nil //nolint:nilerr // Nothing to complete from a broken config.toml.
		}
		values := make([]complete.Value, 0, len(cfg.Aliases))
		for _, name := range slices.Sorted(maps.Keys(cfg.Aliases)) {
			values = append(values, complete.Value{Value: name, Description: cfg.Aliases[name]})
		}
		return values, nil
	}
}
