package me

import (
	"bytes"
	"context"
	"encoding/json"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/tui"
	"busypeople.tech/cli/internal/upload"
)

const (
	flagPosition = "position"
	flagLocale   = "locale"
	flagTimezone = "timezone"

	contentJSON = "application/json"
)

// changed is what bp me update changed, for the JSON modes.
type changed struct {
	User   *api.UsersUserOutput                 `json:"user,omitempty"`
	Member *api.WorkspacesWorkspaceMemberOutput `json:"member,omitempty"`
}

func updateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:  "update",
		Usage: loc.Get("Change my position in the workspace, my language and my time zone"),
		Description: loc.Get(
			`The position is the workspace's; the language, that of the mails and calendar feeds, and the time zone follow me in all my workspaces. An empty value clears the position, or takes the time zone of the device: --position "". My name is changed by the admins of the workspace.`,
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagPosition, Usage: loc.Get("what I do in the workspace, such as Designer")},
			&cli.StringFlag{
				Name:  flagLocale,
				Usage: loc.Get("the `language` BusyPeople writes to me in, such as fr_FR"),
			},
			&cli.StringFlag{Name: flagTimezone, Usage: loc.Get("my time `zone`, such as Europe/Paris")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return update(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{
		flagLocale: complete.Words(i18n.Supported()...),
		flagTimezone: func(context.Context, *cli.Command) ([]complete.Value, error) {
			if st.Zone == "" {
				return nil, nil
			}
			return []complete.Value{{Value: st.Zone, Description: loc.Get("the one of this computer")}}, nil
		},
	}})
}

func update(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if err := noArgs(st, cmd); err != nil {
		return err
	}
	if err := askChanges(ctx, st, cmd); err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	var out changed
	// Only what is given: a null time zone clears it.
	fields := map[string]any{}
	if cmd.IsSet(flagLocale) {
		fields["locale"] = cmd.String(flagLocale)
	}
	if cmd.IsSet(flagTimezone) {
		fields["time_zone"] = nil
		if zone := cmd.String(flagTimezone); zone != "" {
			fields["time_zone"] = zone
		}
	}
	if len(fields) > 0 {
		body, errBody := json.Marshal(fields)
		if errBody != nil {
			return loc.Errorf("can't write the request: %v", errBody)
		}
		res, errPatch := o.c.UsersMePatchWithBodyWithResponse(ctx, contentJSON, bytes.NewReader(body))
		if errPatch != nil {
			return st.APIError(o.ws, errPatch)
		}
		out.User = res.JSON200
	}
	if cmd.IsSet(flagPosition) {
		res, errPatch := o.c.WorkspacesMembersMePatchWithResponse(ctx,
			&api.WorkspacesMembersMePatchParams{XBusypeopleWorkspace: o.r.Workspace()},
			api.WorkspacesPatchMyMemberInput{Position: new(cmd.String(flagPosition))})
		if errPatch != nil {
			return st.APIError(o.ws, errPatch)
		}
		out.Member = res.JSON200
	}
	return st.Printer.Message(out, loc.Get("profile updated"))
}

// askChanges asks what to change when no flag says it.
func askChanges(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	given := func() bool { return cmd.IsSet(flagPosition) || cmd.IsSet(flagLocale) || cmd.IsSet(flagTimezone) }
	if !given() {
		languages := []tui.Option[string]{{Label: loc.Get("(no change)"), Value: ""}}
		for _, code := range i18n.Supported() {
			languages = append(languages, tui.Option[string]{Label: code, Value: code})
		}
		if _, err := st.Args(ctx, cmd,
			app.Field{Title: loc.Get("Position (optional)"), Flag: flagPosition},
			app.Field{Title: loc.Get("Language (optional)"), Flag: flagLocale, Choices: languages},
			app.Field{Title: loc.Get("Time zone, such as Europe/Paris (optional)"), Flag: flagTimezone},
		); err != nil {
			return err
		}
	}
	if !given() {
		return app.UsageError{Err: loc.Errorf("nothing to change: give --position, --locale or --timezone")}
	}
	return nil
}

func pictureCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:     "picture",
		Aliases:  []string{"pic"},
		Usage:    loc.Get("Set or remove my picture in this workspace"),
		Commands: []*cli.Command{pictureSetCommand(st), pictureDeleteCommand(st)},
	}
}

func pictureSetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "set",
		Usage:     loc.Get("Set my picture"),
		ArgsUsage: loc.Get("<file>"),
		Description: loc.Get(
			"A square JPEG, PNG, WebP or GIF, of 128 to 2048 pixels a side, up to 5 MB; - reads it from stdin.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, app.Field{Title: loc.Get("Path of the picture"), Required: true, Path: true})
			if err != nil {
				return err
			}
			path, err := oneArg(st, cmd, args)
			if err != nil {
				return err
			}
			data, err := upload.Picture(st, path, upload.MaxAvatar)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.c.WorkspacesMembersMePicturePutWithResponse(ctx,
				&api.WorkspacesMembersMePicturePutParams{XBusypeopleWorkspace: o.r.Workspace()}, upload.Body(data))
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("picture set"))
		},
	}
}

func pictureDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "delete",
		Aliases: []string{"rm"},
		Usage:   loc.Get("Remove my picture"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			if err := st.Confirm(ctx, loc.Get("Remove my picture?")); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			if _, err = o.c.WorkspacesMembersMePictureDeleteWithResponse(ctx,
				&api.WorkspacesMembersMePictureDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(nil, loc.Get("picture removed"))
		},
	}
}
