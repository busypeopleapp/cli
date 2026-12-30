package workspace

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/upload"
)

// maxEmoji is the most bytes of the picture of an emoji.
const maxEmoji = 256 << 10

// emojiPicture is the column of the pictures of bp wsp emoji ls.
const emojiPicture = 3

func emojiCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "emoji",
		Usage: loc.Get("Manage the custom emoji, written :shortcode:"),
		Description: loc.Get(
			"For the admins of the workspace; members too, for theirs, when its settings let them (workspace.custom_emoji_members).",
		),
		Commands: []*cli.Command{emojiListCommand(st), emojiAddCommand(st), emojiDeleteCommand(st)},
	}
}

func emojiListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    verbList,
		Aliases: []string{aliasList},
		Usage:   loc.Get("List the custom emoji, with their pictures"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.emoji(ctx)
			if err != nil {
				return err
			}
			var ids []uuid.UUID
			for _, e := range list {
				if e.CreatedBy != nil {
					ids = append(ids, *e.CreatedBy)
				}
			}
			// Without their names, the emoji are still worth listing.
			names, _ := o.r.MemberNames(ctx, nil, ids...)
			w := st.Printer.List(loc.Get("SHORTCODE"), loc.Get("ADDED BY"), loc.Get("ADDED"), loc.Get("PICTURE")).
				Empty(loc.Get("No custom emoji.")).
				Pictures(emojiPicture, o.r.SmallPicture)
			for _, e := range list {
				by := ""
				if e.CreatedBy != nil {
					by = names[*e.CreatedBy]
				}
				if err = w.Add(e, e.Shortcode, by, conversation.Moment(loc, e.CreatedAt), e.File.String()); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func emojiAddCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      verbAdd,
		Usage:     loc.Get("Add a custom emoji"),
		ArgsUsage: loc.Get("<shortcode> <file>"),
		Description: loc.Get(
			"The shortcode has 2 to 32 lowercase letters, digits, _ or -. The picture is a square JPEG, PNG, WebP or GIF that doesn't move, of 32 to 512 pixels a side, up to 256 KB; - reads it from stdin. An emoji is never changed, only deleted.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Shortcode"), Required: true},
				app.Field{Title: loc.Get("Path of the picture"), Required: true, Path: true},
			)
			if err != nil {
				return err
			}
			if err = exactly(st, cmd, args, 2); err != nil {
				return err
			}
			data, err := upload.Picture(st, args[1], maxEmoji)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.c.WorkspacesEmojiShortcodePutWithResponse(ctx, shortcode(args[0]),
				&api.WorkspacesEmojiShortcodePutParams{XBusypeopleWorkspace: o.r.Workspace()}, upload.Body(data))
			if err != nil {
				return o.r.APIError(err)
			}
			return st.Printer.Message(res.JSON201, loc.Get("emoji :%s: added", res.JSON201.Shortcode))
		},
	}
}

func emojiDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        verbDelete,
		Aliases:     []string{aliasDelete},
		Usage:       loc.Get("Delete a custom emoji"),
		ArgsUsage:   loc.Get("<shortcode>"),
		Description: loc.Get("The reactions with it go too, and its shortcode can never be used again."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Shortcode"), Required: true, Complete: completeEmoji(st)})
			if err != nil {
				return err
			}
			if err = exactly(st, cmd, args, 1); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.emoji(ctx)
			if err != nil {
				return err
			}
			code := shortcode(args[0])
			var e *api.WorkspacesEmojiOutput
			for i := range list {
				if list[i].Shortcode == code {
					e = &list[i]
				}
			}
			if e == nil {
				return exitcode.New(exitcode.NotFound, loc.Errorf("no custom emoji :%s:, see bp wsp emoji ls", code))
			}
			if err = st.Confirm(ctx, loc.Get(
				"Delete :%s: for good? The reactions with it go too, and nobody can use this shortcode again.", code,
			)); err != nil {
				return err
			}
			if _, err = o.c.WorkspacesEmojiShortcodeDeleteWithResponse(ctx, code,
				&api.WorkspacesEmojiShortcodeDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
				return o.r.APIError(err)
			}
			return st.Printer.Message(e, loc.Get("emoji :%s: deleted", code))
		},
	}, complete.Spec{Args: []complete.Func{completeEmoji(st)}})
}

func (o *opened) emoji(ctx context.Context) ([]api.WorkspacesEmojiOutput, error) {
	res, err := o.c.WorkspacesEmojiGetWithResponse(ctx,
		&api.WorkspacesEmojiGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	list := make([]api.WorkspacesEmojiOutput, 0, len(res.JSON200.List))
	for _, e := range res.JSON200.List {
		if e != nil {
			list = append(list, api.WorkspacesEmojiOutput(*e))
		}
	}
	return list, nil
}

// shortcode is the shortcode of :shortcode:, with or without its colons.
func shortcode(text string) string { return strings.Trim(text, ":") }

func completeEmoji(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "wsp-emoji" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			o := &opened{st: st, r: r, c: r.Client()}
			list, err := o.emoji(ctx)
			values := make([]complete.Value, len(list))
			for i, e := range list {
				values[i] = complete.Value{Value: e.Shortcode}
			}
			return values, err
		})
}
