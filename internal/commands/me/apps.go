package me

import (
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

func identitiesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        "identities",
		Aliases:     []string{"id"},
		Usage:       loc.Get("Manage the sign-in providers linked to my account"),
		Description: loc.Get("A provider is linked in the web app, in my preferences, or by signing in with it."),
		Commands:    []*cli.Command{identitiesListCommand(st), identitiesUnlinkCommand(st)},
	}
}

func identitiesListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    verbList,
		Aliases: []string{aliasList},
		Usage:   loc.Get("List the providers linked to my account"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.c.UsersMeIdentitiesGetWithResponse(ctx)
			if err != nil {
				return st.APIError(o.ws, err)
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("PROVIDER"), loc.Get("EMAIL"), loc.Get("LINKED"),
				loc.Get("LAST USED")).Empty(loc.Get("No provider linked."))
			for _, i := range res.JSON200.List {
				if err = w.Add(i, i.Id.String(), i.Name, i.Email, conversation.Moment(loc, i.Created),
					moment(st, i.LastUsed)); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func identitiesUnlinkCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "unlink",
		Usage:     loc.Get("Unlink a provider: it no longer signs me in"),
		ArgsUsage: loc.Get("<provider>"),
		Description: loc.Get(
			"By its name, or the id of the link. My last way to sign in can't go: set a password first.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Provider"), Required: true, Complete: completeIdentities(st)})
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
			res, err := o.c.UsersMeIdentitiesGetWithResponse(ctx)
			if err != nil {
				return st.APIError(o.ws, err)
			}
			i, err := refs.Pick(loc, ref, res.JSON200.List, func(i api.IdentitiesIdentityOutput) (uuid.UUID, []string) {
				return byName(i.Id, i.Name, i.Provider, i.Email)
			}, loc.Errorf("no provider %s linked: see bp me identities ls", ref))
			if err != nil {
				return err
			}
			if err = st.Confirm(
				ctx,
				loc.Get("Unlink %s (%s)? It no longer signs me in.", i.Name, i.Email),
			); err != nil {
				return err
			}
			if err = o.recently(ctx, func() error {
				_, errUnlink := o.c.UsersMeIdentitiesIdentityIdDeleteWithResponse(ctx, i.Id)
				return errUnlink //nolint:wrapcheck // recently explains it.
			}); err != nil {
				return err
			}
			return st.Printer.Message(i, loc.Get("%s unlinked", i.Name))
		},
	}, complete.Spec{Args: []complete.Func{completeIdentities(st)}})
}

func completeIdentities(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "me-identities" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			res, err := r.Client().UsersMeIdentitiesGetWithResponse(ctx)
			if err != nil {
				return nil, err //nolint:wrapcheck // Completion says nothing of errors.
			}
			var values []complete.Value
			for _, i := range res.JSON200.List {
				values = append(values, refs.Named(i.Id, i.Name, i.Email))
			}
			return values, nil
		})
}

func appsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "apps",
		Usage: loc.Get("Manage the apps I connected to this workspace"),
		Description: loc.Get(
			"An app, such as an assistant, acts as me with the access I gave it. It is named by its name, or its id.",
		),
		Commands: []*cli.Command{appsListCommand(st), appsCallsCommand(st), appsDisconnectCommand(st)},
	}
}

func appsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    verbList,
		Aliases: []string{aliasList},
		Usage:   loc.Get("List my connected apps, the latest first"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.apps(ctx)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("ACCESS"), loc.Get("CONNECTED"),
				loc.Get("LAST USED"), loc.Get("CALLS IN 30 DAYS")).Empty(loc.Get("No connected app."))
			for _, a := range list {
				if err = w.Add(a, a.Id.String(), a.Client.Name, strings.Join(a.Scopes, " "),
					conversation.Moment(loc, a.CreatedAt), moment(st, a.LastUsedAt), count(a.Calls30d)); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func appsCallsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "calls",
		Usage:     loc.Get("List what an app did as me, the latest first"),
		ArgsUsage: loc.Get("<app>"),
		Flags:     app.ListFlags(loc),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			o, a, err := openApp(ctx, st, cmd)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("DATE"), loc.Get("TOOL"), loc.Get("ON"), loc.Get("RESULT"),
				loc.Get("ERROR")).Empty(loc.Get("No call."))
			if err = paging.Fetch(ctx, opts.Options,
				func(ctx context.Context, rng string) (paging.Page[api.OauthCallOutput], error) {
					res, errCalls := o.c.OauthGrantsIdCallsGetWithResponse(ctx, a.Id,
						&api.OauthGrantsIdCallsGetParams{XBusypeopleWorkspace: o.r.Workspace(), Range: &rng})
					if errCalls != nil {
						return paging.Page[api.OauthCallOutput]{}, st.APIError(o.ws, errCalls)
					}
					return paging.Page[api.OauthCallOutput]{
						Items:        paging.Body(res.JSON200, res.JSON206).List,
						ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
					}, nil
				}, func(c api.OauthCallOutput) error {
					target := ""
					if c.Target != nil {
						target = c.Target.Label
					}
					return w.Add(
						c,
						c.Id.String(),
						conversation.Moment(loc, c.CreatedAt),
						c.Tool,
						target,
						string(c.Outcome),
						deref(c.ErrorMessage),
					)
				}); err != nil {
				return err
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Args: []complete.Func{completeApps(st)}, Flags: app.ListCompletions()})
}

func appsDisconnectCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "disconnect",
		Aliases:   []string{"rm"},
		Usage:     loc.Get("Disconnect an app: it loses its access at once"),
		ArgsUsage: loc.Get("<app>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, a, err := openApp(ctx, st, cmd)
			if err != nil {
				return err
			}
			if err = st.Confirm(ctx, loc.Get("Disconnect %s?", a.Client.Name)); err != nil {
				return err
			}
			if _, err = o.c.OauthGrantsIdDeleteWithResponse(ctx, a.Id,
				&api.OauthGrantsIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(a, loc.Get("%s disconnected", a.Client.Name))
		},
	}, complete.Spec{Args: []complete.Func{completeApps(st)}})
}

// openApp opens the session, and finds the app the argument names.
func openApp(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *api.OauthGrantOutput, error) {
	loc := st.Locale
	args, err := st.Args(ctx, cmd, app.Field{Title: loc.Get("App"), Required: true, Complete: completeApps(st)})
	if err != nil {
		return nil, nil, err
	}
	ref, err := oneArg(st, cmd, args)
	if err != nil {
		return nil, nil, err
	}
	o, err := open(ctx, st)
	if err != nil {
		return nil, nil, err
	}
	list, err := o.apps(ctx)
	if err != nil {
		return nil, nil, err
	}
	a, err := refs.Pick(loc, ref, list, func(a api.OauthGrantOutput) (uuid.UUID, []string) {
		return byName(a.Id, a.Client.Name)
	}, loc.Errorf("no connected app %s: see bp me apps ls", ref))
	return o, a, err
}

func (o *opened) apps(ctx context.Context) ([]api.OauthGrantOutput, error) {
	res, err := o.c.OauthGrantsGetWithResponse(ctx, &api.OauthGrantsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200.List, nil
}

func completeApps(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "me-apps" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			o := &opened{st: st, r: r, c: r.Client()}
			list, err := o.apps(ctx)
			var values []complete.Value
			for _, a := range list {
				values = append(values, refs.Named(a.Id, a.Client.Name,
					st.Locale.Get("connected on %s", conversation.Moment(st.Locale, a.CreatedAt))))
			}
			return values, err
		})
}
