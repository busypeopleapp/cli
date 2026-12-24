package workspace

import (
	"context"
	"strconv"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagPrivateChats = "private-chats"
	flagRecovery     = "recovery"
	flagMinEntropy   = "min-entropy"

	on  = "on"
	off = "off"
)

func encryptionCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "encryption",
		Aliases: []string{"enc"},
		Usage:   loc.Get("What the workspace allows of its private chats, end-to-end encrypted"),
		Commands: []*cli.Command{
			encryptionGetCommand(st),
			encryptionSetCommand(st),
		},
	}
}

func encryptionGetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  verbGet,
		Usage: loc.Get("Show whether there are private chats, and how their keys are recovered"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Present() {
				return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
			}
			ws, c, err := st.Session(ctx, "")
			if err != nil {
				return err
			}
			res, err := c.WorkspacesSettingsGetWithResponse(ctx, &api.WorkspacesSettingsGetParams{
				XBusypeopleWorkspace: refs.New(st, ws, c).Workspace(),
			})
			if err != nil {
				return st.APIError(ws, err)
			}
			p := private.PolicyOf(res.JSON200.List)
			return st.Printer.Object(p, []output.Field{
				{Label: loc.Get("Private chats"), Value: state(st, p.PrivateChats)},
				{Label: loc.Get("Restored from the key backup"), Value: state(st, p.Recovery)},
				{Label: loc.Get("Strength of the master password"), Value: loc.Get("%d bits at least", p.MinEntropy)},
			})
		},
	}
}

func encryptionSetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:  verbSet,
		Usage: loc.Get("Change what the workspace allows of its private chats"),
		Description: loc.Get(
			"For the admins of the workspace. Without private chats, none can be created, and those there are can't be used until they are allowed again; nothing is deleted. The strength of the master password counts for those chosen from then on.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  flagPrivateChats,
				Usage: loc.Get("allows direct chats, groups and private channels: `on or off`"),
			},
			&cli.StringFlag{
				Name: flagRecovery,
				Usage: loc.Get(
					"lets members get their private chats back from the key backup, without any of their devices: `on or off`",
				),
			},
			&cli.StringFlag{
				Name:  flagMinEntropy,
				Usage: loc.Get("how strong the master password of the key backups must be, in `bits`"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			changes, err := encryptionChanges(ctx, st, cmd)
			if err != nil {
				return err
			}
			ws, c, err := st.Session(ctx, "")
			if err != nil {
				return err
			}
			if v := changes[private.SettingEnabled]; v != nil && *v == strconv.FormatBool(false) {
				if err = st.Confirm(ctx, privateOff(st)); err != nil {
					return err
				}
			}
			res, err := c.WorkspacesSettingsPatchWithResponse(ctx, &api.WorkspacesSettingsPatchParams{
				XBusypeopleWorkspace: refs.New(st, ws, c).Workspace(),
			}, api.WorkspacesPatchSettingsInput{Settings: changes})
			if err != nil {
				return st.APIError(ws, err)
			}
			return st.Printer.Message(private.PolicyOf(res.JSON200.List), loc.Get("private chats settings changed"))
		},
	}, complete.Spec{Flags: map[string]complete.Func{
		flagPrivateChats: complete.Words(on, off),
		flagRecovery:     complete.Words(on, off),
	}})
}

// encryptionChanges are the settings the flags change, by key; a form asks
// for them without any.
func encryptionChanges(ctx context.Context, st *app.State, cmd *cli.Command) (map[string]*string, error) {
	loc := st.Locale
	if cmd.Args().Present() {
		return nil, app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
	}
	given := func() bool {
		return cmd.IsSet(flagPrivateChats) || cmd.IsSet(flagRecovery) || cmd.IsSet(flagMinEntropy)
	}
	if !given() {
		choices := []tui.Option[string]{{Label: loc.Get("on"), Value: on}, {Label: loc.Get("off"), Value: off}}
		if _, err := st.Args(ctx, cmd,
			app.Field{Title: loc.Get("Private chats (optional)"), Flag: flagPrivateChats, Choices: choices},
			app.Field{
				Title: loc.Get("Restored from the key backup (optional)"), Flag: flagRecovery, Choices: choices,
			},
			app.Field{
				Title: loc.Get("Strength of the master password, in bits (optional)"), Flag: flagMinEntropy,
				Check: func(v string) error {
					if v == "" {
						return nil
					}
					return checkBits(st, v)
				},
			},
		); err != nil {
			return nil, err
		}
	}
	if !given() {
		return nil, app.UsageError{
			Err: loc.Errorf("nothing to change: give --private-chats, --recovery or --min-entropy"),
		}
	}
	changes := map[string]*string{}
	for flag, key := range map[string]string{
		flagPrivateChats: private.SettingEnabled, flagRecovery: private.SettingRecovery,
	} {
		if !cmd.IsSet(flag) {
			continue
		}
		v := cmd.String(flag)
		if v != on && v != off {
			return nil, app.UsageError{Err: loc.Errorf("--%s takes one of: %s", flag, "on, off")}
		}
		changes[key] = new(strconv.FormatBool(v == on))
	}
	if cmd.IsSet(flagMinEntropy) {
		v := cmd.String(flagMinEntropy)
		if err := checkBits(st, v); err != nil {
			return nil, app.UsageError{Err: err}
		}
		changes[private.SettingMinEntropy] = &v
	}
	return changes, nil
}

// checkBits refuses what is not a number of bits; the server has the most
// it takes.
func checkBits(st *app.State, v string) error {
	if n, err := strconv.ParseUint(v, 10, 31); err != nil || n == 0 {
		return st.Locale.Errorf("%s is not a number of bits, such as 75", v)
	}
	return nil
}

// privateOff asks before turning private chats off.
func privateOff(st *app.State) string {
	return st.Locale.Get(
		"Turn private chats off? Nobody can read or write theirs until they are turned on again.",
	)
}

func state(st *app.State, enabled bool) string {
	if enabled {
		return st.Locale.Get("on")
	}
	return st.Locale.Get("off")
}
