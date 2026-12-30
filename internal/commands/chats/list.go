package chats

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
)

// kinds are the values of --kind.
var kinds = []string{"channel", "direct", "group", "topic"}

// listed is a chat of bp chats ls, with what the user has not read there.
type listed struct {
	api.ChatsChatOutput

	// Unread counts the messages not read, Mentions those naming the user,
	// Threads the threads followed with replies not read.
	Unread   int64 `json:"unread"`
	Mentions int64 `json:"mentions"`
	Threads  int64 `json:"threads"`
	// Label names the chat, direct ones by the other person.
	Label string `json:"label"`
}

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    verbList,
		Aliases: []string{"ls"},
		Usage:   loc.Get("List my chats, the latest active first"),
		Description: loc.Get(
			"In interactive mode, a view: Enter or o shows a chat, r marks it read, m mutes or unmutes it, w opens it in the browser.",
		),
		Flags:  listFlags(st),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runList(ctx, st, cmd) },
	}, listCompletion())
}

// listFlags are the flags of bp chats and bp chats ls.
func listFlags(st *app.State) []cli.Flag {
	loc := st.Locale
	return append([]cli.Flag{
		&cli.BoolFlag{
			Name:    flagUnread,
			Aliases: []string{"u"},
			Usage:   loc.Get("only the chats with something to read"),
		},
		&cli.StringFlag{
			Name: flagKind, Aliases: []string{"k"},
			Usage: loc.Get("only the chats of this `kind`: channel, direct, group or topic"),
		},
		&cli.BoolFlag{Name: flagHidden, Usage: loc.Get("the chats I hid too")},
		&cli.BoolFlag{Name: flagArchived, Usage: loc.Get("the archived chats too")},
	}, app.ListFlags(loc)...)
}

func listCompletion() complete.Spec {
	return complete.Spec{Flags: map[string]complete.Func{flagKind: complete.Words(kinds...)}}
}

func runList(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() != 0 {
		return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
	}
	opts, err := app.ListOptionsOf(loc, cmd)
	if err != nil {
		return err
	}
	params := api.ChatsGetParams{}
	if cmd.IsSet(flagKind) {
		kind, errKind := oneOf(st, cmd, flagKind, kinds...)
		if errKind != nil {
			return errKind
		}
		params.Kind = new(api.ChatsGetParamsKind(kind))
	}
	if cmd.Bool(flagHidden) {
		params.WithHidden = new(true)
	}
	if cmd.Bool(flagArchived) {
		params.WithArchived = new(true)
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	list := func(ctx context.Context) ([]listed, error) {
		found, errList := o.list(ctx, params, cmd.Bool(flagUnread))
		if !opts.All && len(found) > opts.Limit {
			found = found[:opts.Limit]
		}
		return found, errList
	}
	chats, err := list(ctx)
	if err != nil {
		return err
	}
	if env, views := st.Printer.Views(); views {
		return o.view(ctx, env, chats, list)
	}
	w := st.Printer.List(append([]string{loc.Get("ID")}, columns(st)...)...).Empty(loc.Get("No chat."))
	for _, c := range chats {
		if err = w.Add(c, append([]string{c.Id.String()}, row(loc, &c)...)...); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

// list are the user's chats params picks, only those with something to
// read when unread.
func (o *opened) list(ctx context.Context, params api.ChatsGetParams, unread bool) ([]listed, error) {
	chats, err := o.r.Chats(ctx, params)
	if err != nil {
		return nil, err
	}
	reads, err := o.r.Unread(ctx)
	if err != nil {
		return nil, err
	}
	names := o.r.ChatNames(ctx, chats...)
	list := make([]listed, 0, len(chats))
	for _, c := range chats {
		e := reads[c.Id]
		if unread && e.Unread+e.Mentions+e.Threads == 0 {
			continue
		}
		list = append(list, listed{
			ChatsChatOutput: c, Unread: e.Unread, Mentions: e.Mentions, Threads: e.Threads, Label: names[c.Id],
		})
	}
	return list, nil
}

// columns are the labels of a list of chats, but its ids.
func columns(st *app.State) []string {
	loc := st.Locale
	return []string{
		loc.Get("NAME"), loc.Get("KIND"), loc.Get("VISIBILITY"), loc.Get("UNREAD"), loc.Get("MENTIONS"),
		loc.Get("MEMBERS"), loc.Get("LAST MESSAGE"),
	}
}

// row is a chat in a list, but its id.
func row(loc i18n.Locale, c *listed) []string {
	return []string{
		c.Label, string(c.Kind), string(c.Visibility), count(c.Unread), count(c.Mentions), count(c.MembersCount),
		moment(loc, c.LastMessageAt),
	}
}

func directoryCommand(st *app.State) *cli.Command {
	loc := st.Locale
	const flagSort, byMembers = "sort", "members"
	return complete.Set(&cli.Command{
		Name:        "directory",
		Aliases:     []string{"dir"},
		Usage:       loc.Get("List the public channels, those I am not in too"),
		Description: loc.Get("Sorted by name, the default channel first, or by members, the largest first."),
		Flags: append([]cli.Flag{
			&cli.StringFlag{Name: flagName, Usage: loc.Get("only the channels whose name has this `text`")},
			&cli.StringFlag{Name: flagSort, Usage: loc.Get("sorts by this `field`: %s", "name, members")},
		}, app.ListFlags(loc)...),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 0 {
				return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
			}
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			params := api.ChatsDirectoryGetParams{}
			if name := cmd.String(flagName); name != "" {
				params.Name = &name
			}
			if cmd.IsSet(flagSort) {
				order, errSort := oneOf(st, cmd, flagSort, flagName, byMembers)
				if errSort != nil {
					return errSort
				}
				params.Order = new(api.ChatsDirectoryGetParamsOrder(order))
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.r.Directory(ctx, opts.Options, params)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("JOINED"), loc.Get("MEMBERS"), loc.Get("DESCRIPTION")).
				Empty(loc.Get("No public channel."))
			for _, c := range list {
				if err = w.Add(c, c.Id.String(), "#"+deref(c.Name), yesNo(st, c.IsMember),
					count(c.MembersCount), deref(c.Description)); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagSort: complete.Words(flagName, byMembers)}})
}
