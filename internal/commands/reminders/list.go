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

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        "list",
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
		"Dates of the pages I see asking to be reminded, first dates of my to-dos, reminders set from chats (/remindme, or by others for me) and those set alone. In interactive mode, a view of the overdue and upcoming ones (or the --state given): f picks the states, d marks done or not, o turns off or back on, Enter opens the page.",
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
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	if env, views := st.Printer.Views(); views && !others {
		if len(picked) == 0 {
			picked = viewStates
		}
		return o.view(ctx, st, env, opts.Options, picked)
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
		row := []string{r.Id.String(), due(loc, r), what(st, r), source(st, r), stateOf(st, r, now)}
		if others {
			row = []string{r.Id.String(), o.name(st, r.User), due(loc, r), what(st, r), stateOf(st, r, now)}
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
	return func(ctx context.Context, _ *cli.Command) ([]complete.Value, error) {
		o, err := open(ctx, st)
		if err != nil {
			return nil, err
		}
		var s *string
		if !others {
			s = new(string(api.DocumentsRemindersGetParamsStateUpcoming))
		}
		list, err := o.fetch(ctx, st, pagingAll, s, others)
		if err != nil {
			return nil, err
		}
		values := make([]complete.Value, 0, len(list))
		for _, r := range list {
			values = append(
				values,
				complete.Value{Value: r.Id.String(), Description: due(st.Locale, r) + " " + what(st, r)},
			)
		}
		if !others {
			overdue, errOverdue := o.fetch(ctx, st, pagingAll,
				new(string(api.DocumentsRemindersGetParamsStateOverdue)), false)
			if errOverdue != nil {
				return nil, errOverdue
			}
			for _, r := range overdue {
				values = append(
					values,
					complete.Value{Value: r.Id.String(), Description: due(st.Locale, r) + " " + what(st, r)},
				)
			}
		}
		return values, nil
	}
}
