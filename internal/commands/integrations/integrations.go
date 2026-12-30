// Package integrations is bp integrations: the integrations of the
// workspace, for its admins: adding them, approving what they ask for,
// and following their webhooks and calls.
package integrations

import (
	"cmp"
	"context"
	"image"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
)

// logoPrefix starts the URL of a logo in the Markdown of an integration.
const logoPrefix = "logo:"

// Command is bp integrations.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "integrations",
		Aliases: []string{"int"},
		Usage:   loc.Get("List the integrations of the workspace, add and manage them"),
		Description: loc.Get(
			"For the admins of the workspace. An integration is named by its name, its handle (@acme) or its id. It is a bot, member of the workspace, which reads and writes only what its scopes allow and what it can see.",
		),
		Commands: []*cli.Command{
			listCommand(st),
			showCommand(st),
			previewCommand(st),
			addCommand(st),
			setupCommand(st),
			settingsCommand(st),
			approveCommand(
				st,
			),
			removeCommand(st),
			secretCommand(st),
			webhookCommand(st),
			deliveriesCommand(st),
			callsCommand(st),
			scopesCommand(st),
		},
	}
}

type integration = api.IntegrationsIntegrationOutput

// opened is a session on the workspace.
type opened struct {
	st *app.State
	r  *refs.Resolver
	c  *api.ClientWithResponses
	// scopes says what each scope allows, once read.
	scopes map[string]string
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{st: st, r: refs.New(st, ws, c), c: c}, nil
}

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "list",
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the integrations, the first added first"),
		Description: loc.Get(
			"In the interactive mode, a view: Enter or o shows an integration, n adds one, s opens its setup, w its own settings, a approves its update, l lists its webhook deliveries, c its calls, r resumes its webhook, d removes it.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 0 {
				return app.UsageError{Err: loc.Errorf("this command takes no argument")}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			found, err := o.list(ctx)
			if err != nil {
				return err
			}
			if env, ok := st.Printer.Views(); ok && len(found) > 0 {
				return o.view(ctx, env, found)
			}
			w := st.Printer.List(append([]string{loc.Get("ID")}, columns(st)...)...).
				Empty(loc.Get("No integration: add one with bp int add."))
			for _, i := range found {
				if err = w.Add(i, append([]string{i.Id.String()}, o.row(i)...)...); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func columns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("NAME"), loc.Get("HANDLE"), loc.Get("STATE"), loc.Get("ADDED"), loc.Get("WHAT")}
}

func (o *opened) row(i integration) []string {
	return []string{i.Name, handle(i), o.state(i), day(o.st.Locale, i.AddedAt), deref(i.Summary)}
}

// list reads the integrations of the workspace.
func (o *opened) list(ctx context.Context) ([]integration, error) {
	res, err := o.c.IntegrationsGetWithResponse(ctx,
		&api.IntegrationsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200.List, nil
}

// find is the integration ref names.
func (o *opened) find(ctx context.Context, ref string) (*integration, error) {
	list, err := o.list(ctx)
	if err != nil {
		return nil, err
	}
	return refs.Pick(o.st.Locale, ref, list,
		func(i integration) (uuid.UUID, []string) { return i.Id, []string{i.Name, i.Handle, handle(i)} },
		o.st.Locale.Errorf("no integration %s: see bp int ls", ref))
}

// onOne sets the action and the completion of a command about one
// integration, those that fit when it is set.
func onOne(
	st *app.State, cmd *cli.Command, fits func(i integration) bool,
	do func(ctx context.Context, cmd *cli.Command, o *opened, i integration) error,
) *cli.Command {
	cmd.ArgsUsage = st.Locale.Get("<integration>")
	completion := completeIntegrations(st, cmd.Name, fits)
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		args, err := st.Args(ctx, cmd,
			app.Field{Title: st.Locale.Get("Integration"), Required: true, Complete: completion})
		if err != nil {
			return err
		}
		if len(args) != 1 || args[0] == "" {
			return wrongArgs(st, cmd)
		}
		o, err := open(ctx, st)
		if err != nil {
			return err
		}
		i, err := o.find(ctx, args[0])
		if err != nil {
			return err
		}
		return do(ctx, cmd, o, *i)
	}
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{completion}})
}

func wrongArgs(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

// completeIntegrations completes the integrations, those that fit when it
// is set; kind tells its answers from the others' in the cache.
func completeIntegrations(st *app.State, kind string, fits func(i integration) bool) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return strings.Join([]string{"integrations", kind}, " ") },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			list, err := (&opened{st: st, r: r, c: r.Client()}).list(ctx)
			if err != nil {
				return nil, err
			}
			var values []complete.Value
			for _, i := range list {
				if fits == nil || fits(i) {
					values = append(values, refs.Named(i.Id, i.Name, deref(i.Summary)))
				}
			}
			return values, nil
		})
}

func showCommand(st *app.State) *cli.Command {
	return onOne(st, &cli.Command{
		Name:  "show",
		Usage: st.Locale.Get("Show an integration: what it is, what it may do, and how it fares"),
	}, nil, func(ctx context.Context, _ *cli.Command, o *opened, i integration) error {
		fields, err := o.fields(ctx, i)
		if err != nil {
			return err
		}
		if err = st.Printer.Object(i, fields); err != nil {
			return err
		}
		if st.Printer.Mode() != output.Interactive || st.Printer.IsInside() || i.LogoUrl == nil {
			return nil // Inside a view, the logo would be a screen of its own.
		}
		return st.Printer.MarkdownPictures(ctx, nil, logo(i), []string{logoPrefix}, o.picture)
	})
}

// logo is the Markdown showing the logo of i; empty without one.
func logo(i integration) string {
	if i.LogoUrl == nil {
		return ""
	}
	return strings.Join([]string{"![](", logoPrefix, i.Id.String(), "){width=128}\n"}, "")
}

// picture fetches the logo ref names (output.Pictures).
func (o *opened) picture(ctx context.Context, ref string, _ int) (image.Image, error) {
	id, err := uuid.Parse(strings.TrimPrefix(ref, logoPrefix))
	if err != nil {
		return nil, refs.ErrNotPicture
	}
	res, err := o.c.IntegrationsIdLogoGetWithResponse(ctx, id, &api.IntegrationsIdLogoGetParams{})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return images.Decode(res.Body) //nolint:wrapcheck // Told as it is.
}

func handle(i integration) string { return strings.Join([]string{"@", i.Handle}, "") }

func (o *opened) state(i integration) string {
	loc := o.st.Locale
	switch i.State {
	case api.IntegrationsIntegrationOutputStateSetupPending:
		return loc.Get("setup to finish")
	case api.IntegrationsIntegrationOutputStateUpdatePending:
		return loc.Get("update to approve")
	case api.IntegrationsIntegrationOutputStateWebhooksPaused:
		return loc.Get("webhook paused")
	case api.IntegrationsIntegrationOutputStateStopped:
		switch deref(i.StoppedBy) {
		case "instance":
			return loc.Get("stopped by the instance")
		case "workspace":
			return loc.Get("stopped by the workspace")
		}
		return loc.Get("stopped")
	case api.IntegrationsIntegrationOutputStateActive:
		return loc.Get("active")
	}
	return string(i.State)
}

func day(loc i18n.Locale, t time.Time) string { return i18n.Day(loc, t.Local()) }

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

func lines(list []string) string { return strings.Join(list, "\n") }

// contact is a name with its email and site.
func contact(name, email string, url *string) string {
	about := strings.Join(nonEmpty(email, deref(url)), ", ")
	if name == "" || about == "" {
		return cmp.Or(name, about)
	}
	return strings.Join([]string{name, " (", about, ")"}, "")
}

func nonEmpty(list ...string) []string {
	var kept []string
	for _, s := range list {
		if s != "" {
			kept = append(kept, s)
		}
	}
	return kept
}
