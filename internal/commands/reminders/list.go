package reminders

import (
	"context"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
)

// verbList is the name of bp rem ls, and of the commands that list comments.
const verbList = "list"

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        verbList,
		Aliases:     []string{"ls"},
		Usage:       loc.Get("List my reminders, by when they are due"),
		Description: listDescription(st),
		Flags:       listFlags(st),
		Action:      func(ctx context.Context, cmd *cli.Command) error { return runList(ctx, st, cmd, false) },
	}, complete.Spec{Flags: map[string]complete.Func{flagState: completeState(st)}})
}

// listFlags are the flags of bp reminders and bp rem ls.
func listFlags(st *app.State) []cli.Flag {
	return append([]cli.Flag{stateFlag(st)}, app.ListFlags(st.Locale)...)
}

// listDescription describes bp reminders and bp rem ls.
func listDescription(st *app.State) string {
	return st.Locale.Get(
		"Dates of the pages I see asking to be reminded, first dates of my to-dos, reminders set from chats (/remindme, or by others for me) and those set alone. In interactive mode, a view of the overdue and upcoming ones (or the --state given): f picks the states, d marks done or not, x turns off or back on, Enter shows the details, from which to open the page or the chat, edit it, mark it done or turn it off.",
	)
}

func othersCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:   "others",
		Usage:  loc.Get("List the reminders I set for others, by when they are due"),
		Flags:  app.ListFlags(loc),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runList(ctx, st, cmd, true) },
	}
}

func runList(ctx context.Context, st *app.State, cmd *cli.Command, others bool) error {
	loc := st.Locale
	if cmd.Args().Len() != 0 {
		return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
	}
	opts, err := app.ListOptionsOf(loc, cmd)
	if err != nil {
		return err
	}
	var picked []string
	if !others {
		if picked, err = statesOf(st, cmd); err != nil {
			return err
		}
	}
	if env, views := st.Printer.Views(); views && !others {
		return showView(ctx, st, env, opts.Options, picked)
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	var list []api.DocumentsReminderOutput
	if others {
		list, err = o.fetch(ctx, st, opts.Options, nil, true)
	} else {
		list, err = o.fetchStates(ctx, st, opts.Options, picked)
	}
	if err != nil {
		return err
	}
	return o.printList(ctx, st, list, others)
}

// printList prints the reminders listed, with whom they are for when
// they are set for others.
func (o *opened) printList(ctx context.Context, st *app.State, list []api.DocumentsReminderOutput, others bool) error {
	loc := st.Locale
	columns := []string{loc.Get("ID"), loc.Get("WHEN"), loc.Get("WHAT"), loc.Get("FROM"), loc.Get("STATE")}
	if others {
		columns = []string{loc.Get("ID"), loc.Get("FOR"), loc.Get("WHEN"), loc.Get("WHAT"), loc.Get("STATE")}
		users := make([]uuid.UUID, len(list))
		for i, r := range list {
			users[i] = r.User
		}
		if _, err := o.r.MemberNames(ctx, o.names, users...); err != nil {
			return err
		}
	}
	w := st.Printer.List(columns...).Empty(loc.Get("No reminder."))
	now := time.Now()
	for _, r := range list {
		row := []string{r.Id.String(), due(loc, r), o.what(st, r), o.source(st, r), stateOf(st, r, now)}
		if others {
			row = []string{r.Id.String(), o.name(st, r.User), due(loc, r), o.what(st, r), stateOf(st, r, now)}
		}
		if err := w.Add(r, row...); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

// name is the name of a member read, "Former member" for one gone.
func (o *opened) name(st *app.State, id uuid.UUID) string {
	if name, ok := o.names[id]; ok {
		return name
	}
	return st.Locale.Get("Former member")
}

// completeReminders completes the ids of the user's reminders not done
// yet, or with others of those they set for others, with when and what.
func completeReminders(st *app.State, others bool) complete.Func {
	return completeKept(st, !others, others, func(api.DocumentsReminderOutput) bool { return true })
}

// completeShown completes all of them: the user's, then those they set for
// others.
func completeShown(st *app.State) complete.Func {
	return completeKept(st, true, true, func(api.DocumentsReminderOutput) bool { return true })
}

// completeEditable completes the user's reminders set from a chat or alone,
// and not sent. Who set them is left to the server.
func completeEditable(st *app.State) complete.Func {
	return completeKept(st, true, false, func(r api.DocumentsReminderOutput) bool {
		return !r.Sent && (r.Source == sourceChat || r.Source == sourceNote)
	})
}

// kept is a list completion reads: the user's reminders in a state, or
// those they set for others.
type kept struct {
	state  *string
	others bool
}

// completeKept completes the ids of the reminders that keep takes: the
// user's, upcoming then overdue, when mine, and those they set for others
// when others.
func completeKept(
	st *app.State,
	mine, others bool,
	keep func(r api.DocumentsReminderOutput) bool,
) complete.Func {
	return func(ctx context.Context, _ *cli.Command) ([]complete.Value, error) {
		o, err := open(ctx, st)
		if err != nil {
			return nil, err
		}
		var lists []kept
		if mine {
			lists = append(lists,
				kept{state: new(string(api.DocumentsRemindersGetParamsStateUpcoming))},
				kept{state: new(string(api.DocumentsRemindersGetParamsStateOverdue))},
			)
		}
		if others {
			lists = append(lists, kept{others: true})
		}
		var values []complete.Value
		for _, l := range lists {
			list, errFetch := o.fetch(ctx, st, pagingAll, l.state, l.others)
			if errFetch != nil {
				return nil, errFetch
			}
			for _, r := range list {
				if keep(r) {
					values = append(
						values,
						complete.Value{Value: r.Id.String(), Description: due(st.Locale, r) + " " + o.what(st, r)},
					)
				}
			}
		}
		return values, nil
	}
}
