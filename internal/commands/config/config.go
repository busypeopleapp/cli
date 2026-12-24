// Package config is bp config: the preferences of config.toml, listed,
// read, set and edited. It runs even when config.toml is wrong, so that
// it can be fixed.
package config

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	bpconfig "busypeople.tech/cli/internal/config"
	"busypeople.tech/cli/internal/editor"
	"busypeople.tech/cli/internal/refs"
)

// Preference is a preference of bp config list and get, in the JSON
// modes.
type Preference struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Command returns bp config.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return app.Lenient(&cli.Command{
		Name:    "config",
		Aliases: []string{"cfg"},
		Usage:   loc.Get("Read and change the preferences of config.toml"),
		Commands: []*cli.Command{
			listCommand(st),
			getCommand(st),
			setCommand(st),
			unsetCommand(st),
			pathCommand(st),
			editCommand(st),
		},
	})
}

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "list",
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the preferences and their values"),
		Action: func(ctx context.Context, _ *cli.Command) error {
			cfg, err := bpconfig.Load(st.ConfigDir)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("KEY"), loc.Get("VALUE"), loc.Get("DOES"))
			for _, k := range bpconfig.Keys() {
				value := k.Get(cfg)
				shown := value
				if shown == "" {
					shown = loc.Get("(default)")
				}
				if err = w.Add(Preference{Key: k.Name, Value: value}, k.Name, shown, describe(st, k)); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func getCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "get",
		Usage:     loc.Get("Print a preference's value, empty for the default"),
		ArgsUsage: loc.Get("<key>"),
		Action: func(_ context.Context, cmd *cli.Command) error {
			k, err := keyArg(st, cmd, 1)
			if err != nil {
				return err
			}
			cfg, err := bpconfig.Load(st.ConfigDir)
			if err != nil {
				return err
			}
			value := k.Get(cfg)
			return st.Printer.Value(Preference{Key: k.Name, Value: value}, value)
		},
	}, complete.Spec{Args: []complete.Func{completeKeys(st)}})
}

func setCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "set",
		Usage:     loc.Get("Set a preference"),
		ArgsUsage: loc.Get("<key> <value>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Preference"), Required: true, Complete: completeKeys(st)},
				app.Field{Title: loc.Get("Value"), Required: true, NewPage: true},
			)
			if err != nil {
				return err
			}
			k, err := keyOf(st, args, 2)
			if err != nil {
				return err
			}
			return change(st, k, args[1])
		},
	}, complete.Spec{Args: []complete.Func{completeKeys(st), completeValues(st)}})
}

func unsetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "unset",
		Usage:     loc.Get("Set a preference back to its default"),
		ArgsUsage: loc.Get("<key>"),
		Action: func(_ context.Context, cmd *cli.Command) error {
			k, err := keyArg(st, cmd, 1)
			if err != nil {
				return err
			}
			return change(st, k, "")
		},
	}, complete.Spec{Args: []complete.Func{completeKeys(st)}})
}

func pathCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "path",
		Usage: loc.Get("Print the config folder"),
		Action: func(context.Context, *cli.Command) error {
			return st.Printer.Value(map[string]string{"path": st.ConfigDir}, st.ConfigDir)
		},
	}
}

func editCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "edit",
		Usage: loc.Get("Open config.toml in the editor"),
		Description: loc.Get(
			`Opens config.toml in the editor: the editor preference, else $VISUAL, else $EDITOR, else vi (notepad on Windows). The file is created when there is none. bp tells what is wrong in it once the editor quits.`,
		),
		Action: func(ctx context.Context, _ *cli.Command) error {
			path := filepath.Join(st.ConfigDir, bpconfig.FileName)
			// Creates the file and its folder when missing; a broken file is
			// kept as it is, for the user to fix.
			if cfg, err := bpconfig.Load(st.ConfigDir); err == nil {
				if err = bpconfig.Save(st.ConfigDir, cfg); err != nil {
					return err
				}
			}
			line, _ := editor.Find(st.Config.Editor, st.Getenv)
			if err := editor.Run(ctx, line, path, st.Stdin, st.Stdout, st.Stderr); err != nil {
				if errors.Is(err, editor.ErrNoEditor) {
					return loc.Errorf("no editor %s: set $EDITOR, or the editor preference", line)
				}
				return err
			}
			return validate(st)
		},
	}
}

// change sets the preference k to value (empty: its default) in
// config.toml, which is loaded again so as to keep the rest as it is.
func change(st *app.State, k bpconfig.Key, value string) error {
	loc := st.Locale
	cfg, err := bpconfig.Load(st.ConfigDir)
	if err != nil {
		return loc.Errorf("%s: fix it with bp config edit", err)
	}
	if err = k.Set(cfg, value); err != nil {
		return app.UsageError{Err: loc.Errorf("%s takes %s", k.Name, strings.Join(k.Values, ", "))}
	}
	if err = bpconfig.Save(st.ConfigDir, cfg); err != nil {
		return err
	}
	raw := Preference{Key: k.Name, Value: value}
	if value == "" {
		return st.Printer.Message(raw, loc.Get("%s is back to its default", k.Name))
	}
	return st.Printer.Message(raw, loc.Get("%s set to %s", k.Name, value))
}

// validate checks config.toml after an edit.
func validate(st *app.State) error {
	if _, err := bpconfig.Load(st.ConfigDir); err != nil {
		return st.Locale.Errorf("%s: run bp config edit again to fix it", err)
	}
	return nil
}

// keyArg returns the key of the first argument, among n arguments.
func keyArg(st *app.State, cmd *cli.Command, n int) (bpconfig.Key, error) {
	return keyOf(st, cmd.Args().Slice(), n)
}

// keyOf is keyArg with the arguments of a form.
func keyOf(st *app.State, args []string, n int) (bpconfig.Key, error) {
	loc := st.Locale
	if len(args) != n {
		if n == 2 {
			return bpconfig.Key{}, app.UsageError{
				Err: loc.Errorf("give a key and its value, such as bp config set editor vim"),
			}
		}
		return bpconfig.Key{}, app.UsageError{Err: loc.Errorf("give a key, such as editor: see bp config list")}
	}
	k, ok := bpconfig.FindKey(args[0])
	if !ok {
		return bpconfig.Key{}, app.UsageError{
			Err: loc.Errorf("no preference %s: see bp config list", args[0]),
		}
	}
	return k, nil
}

// describe tells what a preference does.
func describe(st *app.State, k bpconfig.Key) string {
	loc := st.Locale
	switch k.Name {
	case "editor":
		return loc.Get("editor of pages, tasks, messages and request bodies; $VISUAL or $EDITOR otherwise")
	case "pager":
		return loc.Get("pager of long outputs; $PAGER or the built-in one otherwise")
	case "output":
		return loc.Get("default output: interactive, plain, json or jsonl; the flags win")
	case "theme":
		return loc.Get("light or dark colors; detected from the terminal otherwise")
	case "images":
		return loc.Get("image protocol: kitty, iterm, sixel or blocks; detected otherwise")
	case "device-name":
		return loc.Get("name of this machine in my sessions; its host name otherwise, none to send none")
	default:
		return ""
	}
}

func completeKeys(st *app.State) complete.Func {
	return func(context.Context, *cli.Command) ([]complete.Value, error) {
		keys := bpconfig.Keys()
		values := make([]complete.Value, len(keys))
		for i, k := range keys {
			values[i] = complete.Value{Value: k.Name, Description: describe(st, k)}
		}
		return values, nil
	}
}

// completeValues completes the value of the key given first.
// completeValues completes the value of the key given: its values, or
// the workspace's projects for default-project.
func completeValues(st *app.State) complete.Func {
	projects := refs.CompleteProjects(st)
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		if cmd.Args().First() == "default-project" {
			return projects(ctx, cmd)
		}
		return keyValues(cmd), nil
	}
}

func keyValues(cmd *cli.Command) []complete.Value {
	k, ok := bpconfig.FindKey(cmd.Args().First())
	if !ok {
		return nil
	}
	values := make([]complete.Value, len(k.Values))
	for i, v := range k.Values {
		values[i] = complete.Value{Value: v}
	}
	return values
}
