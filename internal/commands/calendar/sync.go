package calendar

import (
	"context"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
)

func feedCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "feed",
		Usage: loc.Get("Manage the iCal feed of a calendar"),
		Description: loc.Get(
			"A calendar app subscribes to the feed's secret URL, given only when the feed is made: create makes a new one and ends the previous URL; revoke ends it.",
		),
		Commands: []*cli.Command{feedShowCommand(st), feedCreateCommand(st), feedRevokeCommand(st)},
	}
}

func feedShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onCalendar(st, &cli.Command{
		Name:  verbShow,
		Usage: loc.Get("Say whether the calendar has a feed, and when an app last read it"),
	}, refs.CompleteCalendars(st),
		func(ctx context.Context, _ *cli.Command, o *opened, c *api.CalendarsCalendarOutput) error {
			res, err := o.r.Client().CalendarsIdFeedGetWithResponse(ctx, c.Id,
				&api.CalendarsIdFeedGetParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Object(res.JSON200, []output.Field{
				{Label: loc.Get("Made"), Value: i18n.Moment(loc, res.JSON200.CreatedAt.Local())},
				{Label: loc.Get("Last read"), Value: moment(st, res.JSON200.LastUsedAt)},
			})
		})
}

func feedCreateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onCalendar(st, &cli.Command{
		Name:  verbCreate,
		Usage: loc.Get("Make a feed and print its secret URL, which ends the previous one"),
	}, refs.CompleteCalendars(st),
		func(ctx context.Context, _ *cli.Command, o *opened, c *api.CalendarsCalendarOutput) error {
			res, err := o.r.Client().CalendarsIdFeedPostWithResponse(ctx, c.Id,
				&api.CalendarsIdFeedPostParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Value(res.JSON201, deref(res.JSON201.Url))
		})
}

func feedRevokeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onCalendar(st, &cli.Command{
		Name:  "revoke",
		Usage: loc.Get("End the feed: apps subscribed to it stop getting the calendar"),
	}, refs.CompleteCalendars(st),
		func(ctx context.Context, _ *cli.Command, o *opened, c *api.CalendarsCalendarOutput) error {
			name := o.r.CalendarName(*c)
			if err := st.Confirm(ctx, loc.Get("End the calendar feed of %s?", name)); err != nil {
				return err
			}
			if _, err := o.r.Client().CalendarsIdFeedDeleteWithResponse(ctx, c.Id,
				&api.CalendarsIdFeedDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(c, loc.Get("calendar feed of %s ended", name))
		})
}

func passwordsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "app-passwords",
		Usage: loc.Get("Manage the passwords of the calendar apps that read my calendars (CalDAV)"),
		Description: loc.Get(
			"An app signs in with my email and one of these passwords, and reads, without changing them, my calendars, the shared ones in my list and my projects'. 20 at most.",
		),
		Commands: []*cli.Command{passwordsListCommand(st), passwordsAddCommand(st), passwordsRevokeCommand(st)},
	}
}

func passwordsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    verbList,
		Aliases: []string{"ls"},
		Usage:   loc.Get("List my app passwords, the oldest first, without the passwords"),
		Action: func(ctx context.Context, _ *cli.Command) error {
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.passwords(ctx)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("MADE"), loc.Get("LAST USED")).
				Empty(loc.Get("No app password."))
			for _, p := range list {
				if err = w.Add(p, p.Id.String(), p.Name, i18n.Moment(loc, p.CreatedAt.Local()),
					moment(st, p.LastUsedAt)); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func passwordsAddCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        "add",
		Usage:       loc.Get("Make an app password, and print it with what the app asks for"),
		ArgsUsage:   loc.Get("<name>"),
		Description: loc.Get("Name it after the app or device. The password is shown only now."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, app.Field{Title: loc.Get("App or device"), Required: true})
			if err != nil {
				return err
			}
			if len(args) != 1 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.r.Client().CalendarsAppPasswordsPostWithResponse(ctx,
				&api.CalendarsAppPasswordsPostParams{XBusypeopleWorkspace: o.r.Workspace()},
				api.CalendarsPostAppPasswordInput{Name: args[0]})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			p := res.JSON201
			return st.Printer.Object(p, []output.Field{
				{Label: loc.Get("Server"), Value: deref(p.ServerUrl)},
				{Label: loc.Get("User name"), Value: deref(p.Username)},
				{Label: loc.Get("Password"), Value: deref(p.Password)},
			})
		},
	}
}

func passwordsRevokeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	values := completePasswords(st)
	return complete.Set(&cli.Command{
		Name:        "revoke",
		Aliases:     []string{aliasRm},
		Usage:       loc.Get("Revoke an app password: the apps using it can't sign in any more"),
		ArgsUsage:   loc.Get("<name>"),
		Description: loc.Get("By its name or its id. Asks first (--yes in scripts)."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, app.Field{Title: loc.Get("App or device"), Required: true, Complete: values})
			if err != nil {
				return err
			}
			if len(args) != 1 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.passwords(ctx)
			if err != nil {
				return err
			}
			p, err := refs.Pick(loc, args[0], list,
				func(p api.CalendarsAppPasswordOutput) (uuid.UUID, []string) { return p.Id, []string{p.Name} },
				loc.Errorf("no app password %s: see bp calendar app-passwords ls", args[0]))
			if err != nil {
				return err
			}
			if err = st.Confirm(ctx, loc.Get("Revoke the app password %s?", p.Name)); err != nil {
				return err
			}
			if _, err = o.r.Client().CalendarsAppPasswordsIdDeleteWithResponse(ctx, p.Id,
				&api.CalendarsAppPasswordsIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(p, loc.Get("app password %s revoked", p.Name))
		},
	}, complete.Spec{Args: []complete.Func{values}})
}

func (o *opened) passwords(ctx context.Context) ([]api.CalendarsAppPasswordOutput, error) {
	res, err := o.r.Client().CalendarsAppPasswordsGetWithResponse(ctx,
		&api.CalendarsAppPasswordsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.st.APIError(o.ws, err)
	}
	return res.JSON200.List, nil
}

func completePasswords(st *app.State) complete.Func {
	return func(ctx context.Context, _ *cli.Command) ([]complete.Value, error) {
		o, err := open(ctx, st)
		if err != nil {
			return nil, err
		}
		list, err := o.passwords(ctx)
		if err != nil {
			return nil, err
		}
		values := make([]complete.Value, len(list))
		for i, p := range list {
			values[i] = refs.Named(p.Id, p.Name, "")
		}
		return values, nil
	}
}

// moment is a date and time, never without one.
func moment(st *app.State, t *time.Time) string {
	if t == nil {
		return st.Locale.Get("never")
	}
	return i18n.Moment(st.Locale, t.Local())
}
