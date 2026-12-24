package calls

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/upload"
)

const flagShared = "shared"

func backgroundsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        "backgrounds",
		Aliases:     []string{"bg"},
		Usage:       loc.Get("Manage the images shown behind me in video calls"),
		Description: loc.Get("A background is named by its file's name, or its id."),
		Commands: []*cli.Command{
			backgroundsListCommand(st),
			backgroundsAddCommand(st),
			backgroundsDeleteCommand(st),
			backgroundsShareCommand(st, true),
			backgroundsShareCommand(st, false),
		},
	}
}

func backgroundsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    verbList,
		Aliases: []string{"ls"},
		Usage:   loc.Get("List my backgrounds and those shared with the workspace, the latest first"),
		Action: func(ctx context.Context, _ *cli.Command) error {
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.backgrounds(ctx)
			if err != nil {
				return err
			}
			owners := make([]uuid.UUID, len(list))
			for i := range list {
				owners[i] = list[i].Owner
			}
			// Without their names, people show as their ids.
			known, _ := o.r.MemberNames(ctx, nil, owners...)
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("SIZE"), loc.Get("PIXELS"), loc.Get("SHARED"),
				loc.Get("BY")).Empty(loc.Get("No background."))
			for _, b := range list {
				shared := loc.Get("no")
				if b.Shared {
					shared = loc.Get("yes")
				}
				if err = w.Add(b, b.Id.String(), b.Name, blocks.Size(loc, b.Size), pixels(b), shared,
					cmp.Or(known[b.Owner], b.Owner.String())); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func backgroundsAddCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        "add",
		Usage:       loc.Get("Add images to my backgrounds"),
		ArgsUsage:   loc.Get("<path>..."),
		Description: loc.Get("JPEG, PNG or WebP, up to 10 MB; 5 backgrounds at most, 3 of them shared."),
		Flags: []cli.Flag{&cli.BoolFlag{
			Name: flagShared, Usage: loc.Get("shares them with the workspace"),
		}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, app.Field{Title: loc.Get("Path of the file"), Required: true, Path: true})
			if err != nil {
				return err
			}
			if len(args) == 0 {
				return usage(st, cmd)
			}
			return addBackgrounds(ctx, st, args, cmd.Bool(flagShared))
		},
	}
}

func addBackgrounds(ctx context.Context, st *app.State, paths []string, shared bool) error {
	loc := st.Locale
	locals, clean, err := upload.Read(ctx, st, paths, "")
	defer clean()
	if err != nil {
		return err
	}
	for i := range locals {
		if !slices.Contains([]string{"image/jpeg", "image/png", "image/webp"}, locals[i].Mime) {
			return app.UsageError{Err: loc.Errorf("%s is not a JPEG, PNG or WebP image", locals[i].Name)}
		}
		locals[i].Background = true
	}
	ws, c, err := st.TransferSession(ctx, "")
	if err != nil {
		return err
	}
	r := refs.New(st, ws, c)
	var added []api.ChatsBackgroundOutput
	var lines []string
	for _, l := range locals {
		f, errUpload := upload.Send(ctx, st, ws, r, l, nil, loc.Get("Uploading %s", l.Name))
		if errUpload != nil {
			err = errUpload
			break
		}
		res, errAdd := c.ChatsBackgroundsPostWithResponse(ctx,
			&api.ChatsBackgroundsPostParams{XBusypeopleWorkspace: r.Workspace()},
			api.ChatsPostBackgroundInput{File: f.Id, Shared: shared})
		if errAdd != nil {
			upload.Discard(ctx, r, f.Id)
			err = st.APIError(ws, errAdd)
			break
		}
		added = append(added, *res.JSON201)
		lines = append(lines, loc.Get("%s added to your backgrounds", l.Name))
	}
	if len(added) == 0 {
		return err
	}
	// Those added before a failure are told.
	return errors.Join(err, st.Printer.Message(added, strings.Join(lines, "\n")))
}

func backgroundsDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onBackgrounds(st, &cli.Command{
		Name:        "delete",
		Aliases:     []string{"rm"},
		Usage:       loc.Get("Delete backgrounds, with their images"),
		Description: loc.Get("Yours, or a shared one for an admin of the workspace. Asks first (--yes in scripts)."),
	}, func(ctx context.Context, o *opened, list []api.ChatsBackgroundOutput) error {
		texts := make([]string, len(list))
		for i, b := range list {
			texts[i] = b.Name
		}
		if err := st.Confirm(ctx, loc.Get("Delete %s?", strings.Join(texts, ", "))); err != nil {
			return err
		}
		for _, b := range list {
			if _, err := o.r.Client().ChatsBackgroundsIdDeleteWithResponse(ctx, b.Id,
				&api.ChatsBackgroundsIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
				return st.APIError(o.ws, err)
			}
		}
		return st.Printer.Message(list, loc.Get("%s deleted", strings.Join(texts, ", ")))
	})
}

// backgroundsShareCommand is bp calls backgrounds share, or unshare when
// shared is false.
func backgroundsShareCommand(st *app.State, shared bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{Name: "share", Usage: loc.Get("Share backgrounds of mine with the workspace")}
	if !shared {
		cmd.Name, cmd.Usage = "unshare", loc.Get("Keep shared backgrounds to who added them again")
	}
	return onBackgrounds(st, cmd, func(ctx context.Context, o *opened, list []api.ChatsBackgroundOutput) error {
		lines := make([]string, len(list))
		for i, b := range list {
			res, err := o.r.Client().ChatsBackgroundsIdPatchWithResponse(ctx, b.Id,
				&api.ChatsBackgroundsIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()},
				api.ChatsPatchBackgroundInput{Shared: &shared})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			list[i] = *res.JSON200
			lines[i] = loc.Get("%s shared with the workspace", b.Name)
			if !shared {
				lines[i] = loc.Get("%s no longer shared", b.Name)
			}
		}
		return st.Printer.Message(list, strings.Join(lines, "\n"))
	})
}

// onBackgrounds completes cmd, whose arguments are backgrounds, and gives
// them to run, all found first.
func onBackgrounds(
	st *app.State,
	cmd *cli.Command,
	run func(ctx context.Context, o *opened, list []api.ChatsBackgroundOutput) error,
) *cli.Command {
	loc := st.Locale
	cmd.ArgsUsage = loc.Get("<background>...")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		args, err := st.Args(ctx, cmd,
			app.Field{Title: loc.Get("Background"), Required: true, Complete: completeBackgrounds(st)})
		if err != nil {
			return err
		}
		if len(args) == 0 {
			return usage(st, cmd)
		}
		o, err := open(ctx, st)
		if err != nil {
			return err
		}
		all, err := o.backgrounds(ctx)
		if err != nil {
			return err
		}
		list := make([]api.ChatsBackgroundOutput, len(args))
		for i, ref := range args {
			b, errPick := refs.Pick(loc, ref, all,
				func(b api.ChatsBackgroundOutput) (uuid.UUID, []string) { return b.Id, []string{b.Name} },
				loc.Errorf("no background %s: see bp calls backgrounds ls", ref))
			if errPick != nil {
				return errPick
			}
			list[i] = *b
		}
		return run(ctx, o, list)
	}
	return complete.Set(cmd, complete.Spec{Rest: completeBackgrounds(st)})
}

// backgrounds are the backgrounds the user sees.
func (o *opened) backgrounds(ctx context.Context) ([]api.ChatsBackgroundOutput, error) {
	res, err := o.r.Client().ChatsBackgroundsGetWithResponse(ctx,
		&api.ChatsBackgroundsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.st.APIError(o.ws, err)
	}
	return res.JSON200.List, nil
}

// pixels is the size of the image of b, empty when the server has none.
func pixels(b api.ChatsBackgroundOutput) string {
	if b.Width == nil || b.Height == nil {
		return ""
	}
	return strconv.FormatInt(*b.Width, 10) + "×" + strconv.FormatInt(*b.Height, 10)
}

func completeBackgrounds(st *app.State) complete.Func {
	return func(ctx context.Context, _ *cli.Command) ([]complete.Value, error) {
		o, err := open(ctx, st)
		if err != nil {
			return nil, err
		}
		list, err := o.backgrounds(ctx)
		if err != nil {
			return nil, err
		}
		values := make([]complete.Value, len(list))
		for i, b := range list {
			values[i] = refs.Named(b.Id, b.Name, blocks.Size(st.Locale, b.Size))
		}
		return values, nil
	}
}
