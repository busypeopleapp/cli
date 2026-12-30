package me

import (
	"cmp"
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// ended is what bp me sessions end-others did, for the JSON modes.
type ended struct {
	Ended int64 `json:"ended"`
}

func sessionsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        "sessions",
		Aliases:     []string{"ss"},
		Usage:       loc.Get("See where I am signed in, and end sessions"),
		Description: loc.Get("In every workspace. bp auth logout ends the one of this bp."),
		Commands:    []*cli.Command{sessionsListCommand(st), sessionsEndCommand(st), sessionsEndOthersCommand(st)},
	}
}

func sessionsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    verbList,
		Aliases: []string{aliasList},
		Usage:   loc.Get("List my sessions: this one first, then the last used"),
		Flags:   app.ListFlags(loc),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("APP"), loc.Get("ON"), loc.Get("WORKSPACE"), loc.Get("FROM"),
				loc.Get("SIGNED IN"), loc.Get("LAST USED"), loc.Get("CURRENT"))
			if err = o.sessions(ctx, opts.Options, func(s api.UsersUserSessionOutput) error {
				workspace, mark := "", ""
				if s.Workspace != nil {
					workspace = s.Workspace.Name
				}
				if s.Current {
					mark = "*"
				}
				return w.Add(s, s.Id.String(), appOf(s), device(s), workspace, from(s),
					conversation.Moment(loc, s.Created), conversation.Moment(loc, s.LastUsedAt), mark)
			}); err != nil {
				return err
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Flags: app.ListCompletions()})
}

func sessionsEndCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "end",
		Usage:     loc.Get("End one of my sessions: it is signed out at once"),
		ArgsUsage: loc.Get("<session>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Session"), Required: true, Complete: completeSessions(st)})
			if err != nil {
				return err
			}
			ref, err := oneArg(st, cmd, args)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.allSessions(ctx)
			if err != nil {
				return err
			}
			s, err := refs.Pick(loc, ref, list, func(s api.UsersUserSessionOutput) (uuid.UUID, []string) {
				return byName(s.Id, deref(s.Name))
			}, loc.Errorf("no session %s: see bp me sessions ls", ref))
			if err != nil {
				return err
			}
			if s.Current {
				return app.UsageError{Err: loc.Errorf("this is the session of this bp: end it with bp auth logout")}
			}
			if err = st.Confirm(ctx, loc.Get("End the session of %s?", describe(*s))); err != nil {
				return err
			}
			if _, err = o.c.UsersMeSessionsSessionIdDeleteWithResponse(ctx, s.Id); err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(s, loc.Get("session of %s ended", describe(*s)))
		},
	}, complete.Spec{Args: []complete.Func{completeSessions(st)}})
}

func sessionsEndOthersCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        "end-others",
		Usage:       loc.Get("End all my sessions but this one, in every workspace"),
		Description: loc.Get("Needs a recent sign-in: see bp me confirm."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			if err := st.Confirm(ctx, loc.Get("End all my other sessions, in every workspace?")); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			var out ended
			if err = o.recently(ctx, func() error {
				res, errEnd := o.c.UsersMeSessionsDeleteWithResponse(ctx)
				if errEnd == nil && res.JSON200 != nil {
					out.Ended = res.JSON200.Ended
				}
				return errEnd //nolint:wrapcheck // recently explains it.
			}); err != nil {
				return err
			}
			return st.Printer.Message(out, loc.GetN("%d session ended", "%d sessions ended", int(out.Ended), out.Ended))
		},
	}
}

func (o *opened) sessions(ctx context.Context, opts paging.Options, add func(api.UsersUserSessionOutput) error) error {
	return paging.Fetch(
		ctx,
		opts,
		func(ctx context.Context, rng string) (paging.Page[api.UsersUserSessionOutput], error) {
			res, err := o.c.UsersMeSessionsGetWithResponse(ctx, &api.UsersMeSessionsGetParams{Range: &rng})
			if err != nil {
				return paging.Page[api.UsersUserSessionOutput]{}, o.r.APIError(err)
			}
			return paging.Page[api.UsersUserSessionOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		add,
	)
}

func (o *opened) allSessions(ctx context.Context) ([]api.UsersUserSessionOutput, error) {
	var list []api.UsersUserSessionOutput
	err := o.sessions(ctx, paging.Options{All: true}, func(s api.UsersUserSessionOutput) error {
		list = append(list, s)
		return nil
	})
	return list, err
}

// describe tells a session from the others, in a sentence.
func describe(s api.UsersUserSessionOutput) string {
	return joined(", ", cmp.Or(deref(s.Name), appOf(s)), device(s), from(s))
}

func appOf(s api.UsersUserSessionOutput) string {
	return joined(" ", s.Client.Name, deref(s.Client.Version))
}

// device is what a session runs on: its browser, its system, and the name
// its app gave the machine.
func device(s api.UsersUserSessionOutput) string {
	return joined(" · ", joined(", ", deref(s.Browser), deref(s.Os)), deref(s.DeviceName))
}

// from is where a session was opened: its place, else its address.
func from(s api.UsersUserSessionOutput) string {
	if s.Location == nil {
		return deref(s.Ip)
	}
	return joined(", ", deref(s.Location.City), s.Location.Country)
}

// joined are the parts that are not empty.
func joined(separator string, parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, separator)
}

func completeSessions(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "me-sessions" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			o := &opened{st: st, r: r, c: r.Client()}
			list, err := o.allSessions(ctx)
			var values []complete.Value
			for _, s := range list {
				if !s.Current {
					values = append(values, complete.Value{Value: s.Id.String(), Description: describe(s)})
				}
			}
			return values, err
		})
}
