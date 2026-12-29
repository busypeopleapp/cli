package integrations

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
)

const (
	flagDigest    = "digest"
	flagNoBrowser = "no-browser"
)

func previewCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "preview",
		Usage:     loc.Get("Show what an integration is and asks for, without adding it"),
		ArgsUsage: loc.Get("<manifest URL>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, manifest, err := openManifest(ctx, st, cmd)
			if err != nil {
				return err
			}
			p, err := o.preview(ctx, manifest)
			if err != nil {
				return err
			}
			fields, err := o.about(ctx, p)
			if err != nil {
				return err
			}
			return st.Printer.Object(p, append(fields, output.Field{Label: loc.Get("Digest"), Value: p.ManifestDigest}))
		},
	}
}

func addCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "add",
		Usage:     loc.Get("Add an integration to the workspace, by the URL of its manifest"),
		ArgsUsage: loc.Get("<manifest URL>"),
		Description: loc.Get(
			"Shows what it asks for first, and adds it once you agree: its bot joins the workspace, and the browser opens on the site of the integration to finish its setup, within 5 minutes (bp int setup opens it again). An integration removed comes back with the same bot.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name: flagDigest,
				Usage: loc.Get(
					"adds it only if its manifest is still the one of this `digest`, which bp int preview shows",
				),
			},
			noBrowserFlag(st),
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, manifest, err := openManifest(ctx, st, cmd)
			if err != nil {
				return err
			}
			p, err := o.preview(ctx, manifest)
			if err != nil {
				return err
			}
			if digest := cmd.String(flagDigest); digest != "" && digest != p.ManifestDigest {
				return exitcode.New(exitcode.Conflict,
					loc.Errorf("the manifest changed since that digest: see bp int preview"))
			}
			question, err := o.addQuestion(ctx, p)
			if err != nil {
				return err
			}
			if err = st.Confirm(ctx, question); err != nil {
				return err
			}
			added, err := o.add(ctx, manifest, p.ManifestDigest)
			if err != nil {
				return err
			}
			return o.goSetup(added, loc.Get("%s added", added.Integration.Name), added.SetupRedirect,
				cmd.Bool(flagNoBrowser))
		},
	}
}

func noBrowserFlag(st *app.State) cli.Flag {
	return &cli.BoolFlag{
		Name: flagNoBrowser, Usage: st.Locale.Get("prints the link of the setup instead of opening it"),
	}
}

// openManifest opens the session, for the manifest URL of the only
// argument.
func openManifest(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, string, error) {
	args, err := st.Args(ctx, cmd,
		app.Field{Title: st.Locale.Get("URL of the manifest, as its developer gives it"), Required: true})
	if err != nil {
		return nil, "", err
	}
	if len(args) != 1 || args[0] == "" {
		return nil, "", wrongArgs(st, cmd)
	}
	if err = checkManifest(st, args[0]); err != nil {
		return nil, "", app.UsageError{Err: err}
	}
	o, err := open(ctx, st)
	return o, args[0], err
}

func (o *opened) preview(ctx context.Context, manifest string) (*api.IntegrationsPreviewOutput, error) {
	res, err := o.c.IntegrationsPreviewPostWithResponse(ctx,
		&api.IntegrationsPreviewPostParams{XBusypeopleWorkspace: o.r.Workspace()},
		api.IntegrationsPreviewInput{ManifestUrl: manifest})
	if err != nil {
		return nil, o.refused(err)
	}
	return res.JSON200, nil
}

func (o *opened) add(ctx context.Context, manifest, digest string) (*api.IntegrationsAddOutput, error) {
	res, err := o.c.IntegrationsPostWithResponse(ctx,
		&api.IntegrationsPostParams{XBusypeopleWorkspace: o.r.Workspace()},
		api.IntegrationsAddInput{ManifestUrl: manifest, ManifestDigest: digest})
	if err != nil {
		return nil, o.refused(err)
	}
	return res.JSON201, nil
}

// refused is the API's error with its details: the problems of a
// manifest, which switch is off.
func (o *opened) refused(err error) error {
	told := o.r.APIError(err)
	apiErr, ok := errors.AsType[*api.APIError](err)
	if !ok || len(apiErr.Details) == 0 {
		return told
	}
	return exitcode.New(exitcode.ForStatus(apiErr.Status),
		fmt.Errorf("%w\n- %s", told, strings.Join(apiErr.Details, "\n- ")))
}

// addQuestion shows what an integration asks for, and asks to add it.
func (o *opened) addQuestion(ctx context.Context, l *listing) (string, error) {
	loc := o.st.Locale
	question := loc.Get("Add %s to the workspace?", l.Name)
	if by := publisher(l); by != "" {
		question = loc.Get("Add %s, by %s, to the workspace?", l.Name, by)
	}
	asks, err := o.asks(ctx, l.Scopes, l.Events)
	return lines(nonEmpty(question, deref(l.Summary), asks)), err
}

// asks says what scopes allow and which events are received.
func (o *opened) asks(ctx context.Context, scopes, events []string) (string, error) {
	loc := o.st.Locale
	allowed, err := o.described(ctx, scopes)
	if err != nil {
		return "", err
	}
	var parts []string
	if len(allowed) > 0 {
		parts = append(parts, "", loc.Get("It may, where its bot is let in:"), bullets(allowed))
	}
	if len(events) > 0 {
		parts = append(parts, "", loc.Get("It receives:"), bullets(events))
	}
	return lines(parts), nil
}

func bullets(list []string) string {
	return strings.Join([]string{"- ", strings.Join(list, "\n- ")}, "")
}

// goSetup says done, and opens the setup of an integration in the
// browser: its link is printed when printOnly, or when no browser opens.
// The code in it works once, for 5 minutes.
func (o *opened) goSetup(raw any, done, link string, printOnly bool) error {
	loc := o.st.Locale
	return o.follow(raw, link, printOnly,
		loc.Get("%s: finish its setup in the browser", done),
		loc.Get("%s: finish its setup at this link, within 5 minutes", done))
}

// follow opens link in the browser and says opened, or prints it after
// printed when printOnly, or when no browser opens.
func (o *opened) follow(raw any, link string, printOnly bool, opened, printed string) error {
	loc := o.st.Locale
	if !printOnly {
		err := o.browse(link)
		if err == nil {
			return o.st.Printer.Message(raw, opened)
		}
		if err = o.st.Printer.Notice(loc.Get("Can't open the browser (%v): open the link below.", err)); err != nil {
			return err
		}
	}
	if err := o.st.Printer.Notice(printed); err != nil {
		return err
	}
	return o.st.Printer.Value(raw, link)
}

// browse opens a link of an integration, whose address is the integration's choice:
// a web page and nothing else.
func (o *opened) browse(link string) error {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" {
		return o.st.Locale.Errorf("not a web page")
	}
	if o.st.OpenURL == nil {
		return o.st.Locale.Errorf("no browser")
	}
	return o.st.OpenURL(link)
}

func setupCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onOne(st, &cli.Command{
		Name:  "setup",
		Usage: loc.Get("Finish the setup of an integration, or run it again"),
		Description: loc.Get(
			"Opens the browser on the site of the integration, with a code that works once, for 5 minutes. A setup run again replaces its secret.",
		),
		Flags: []cli.Flag{noBrowserFlag(st)},
	}, nil, func(ctx context.Context, cmd *cli.Command, o *opened, i integration) error {
		redirect, err := o.setup(ctx, i)
		if err != nil {
			return err
		}
		return o.goSetup(redirect, i.Name, redirect.SetupRedirect, cmd.Bool(flagNoBrowser))
	})
}

func (o *opened) setup(ctx context.Context, i integration) (*api.IntegrationsSetupRedirectOutput, error) {
	res, err := o.c.IntegrationsIdSetupPostWithResponse(ctx, i.Id,
		&api.IntegrationsIdSetupPostParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.refused(err)
	}
	return res.JSON200, nil
}

// configurable tells whether the settings of i, on its site, open now.
func configurable(i integration) bool { return i.CanOpenSettings }

func settingsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onOne(st, &cli.Command{
		Name:  "settings",
		Usage: loc.Get("Open an integration's own settings, on its site"),
		Description: loc.Get(
			"Opens the browser with a code that tells the integration who you are, which works once, for 5 minutes. Its secret and its access stay as they are.",
		),
		Flags: []cli.Flag{&cli.BoolFlag{
			Name: flagNoBrowser, Usage: loc.Get("prints the link of the settings instead of opening it"),
		}},
	}, configurable, func(ctx context.Context, cmd *cli.Command, o *opened, i integration) error {
		if i.SettingsUrl == nil {
			return exitcode.New(exitcode.NotFound, loc.Errorf("%s has no settings of its own", i.Name))
		}
		redirect, err := o.settings(ctx, i)
		if err != nil {
			return err
		}
		return o.follow(redirect, redirect.SettingsRedirect, cmd.Bool(flagNoBrowser),
			loc.Get("the settings of %s are open in the browser", i.Name),
			loc.Get("The settings of %s are at this link, for 5 minutes", i.Name))
	})
}

func (o *opened) settings(ctx context.Context, i integration) (*api.IntegrationsSettingsRedirectOutput, error) {
	res, err := o.c.IntegrationsIdSettingsPostWithResponse(ctx, i.Id,
		&api.IntegrationsIdSettingsPostParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.refused(err)
	}
	return res.JSON200, nil
}

func hasUpdate(i integration) bool { return i.Update != nil }

func approveCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onOne(st, &cli.Command{
		Name:  "approve",
		Usage: loc.Get("Approve the update of an integration, which asks for more"),
		Description: loc.Get(
			"Shows the scopes and the events it adds first. Until then, the integration works as it was approved.",
		),
	}, hasUpdate, func(ctx context.Context, _ *cli.Command, o *opened, i integration) error {
		if !hasUpdate(i) {
			return st.Printer.Message(i, loc.Get("%s has no update to approve", i.Name))
		}
		question, err := o.approveQuestion(ctx, i)
		if err != nil {
			return err
		}
		if err = st.Confirm(ctx, question); err != nil {
			return err
		}
		now, err := o.approve(ctx, i)
		if err != nil {
			return err
		}
		return st.Printer.Message(now, approved(st, i))
	})
}

func (o *opened) approveQuestion(ctx context.Context, i integration) (string, error) {
	asks, err := o.asks(ctx, i.Update.AddedScopes, i.Update.AddedEvents)
	return lines(nonEmpty(o.st.Locale.Get("Approve the update of %s? It adds what follows.", i.Name), asks)), err
}

// approve approves the update as it was read with i: the server refuses it
// when it changed since.
func (o *opened) approve(ctx context.Context, i integration) (*integration, error) {
	res, err := o.c.IntegrationsIdApprovePostWithResponse(ctx, i.Id,
		&api.IntegrationsIdApprovePostParams{XBusypeopleWorkspace: o.r.Workspace()},
		api.IntegrationsApproveInput{ManifestDigest: i.Update.ManifestDigest})
	if err != nil {
		return nil, o.refused(err)
	}
	return res.JSON200, nil
}

func approved(st *app.State, i integration) string {
	return st.Locale.Get("update of %s approved", i.Name)
}

func removeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	completion := completeIntegrations(st, "all", nil)
	return complete.Set(&cli.Command{
		Name:      "remove",
		Aliases:   []string{"rm"},
		Usage:     loc.Get("Remove integrations from the workspace"),
		ArgsUsage: loc.Get("<integration>..."),
		Description: loc.Get(
			"They stop working at once and their bots leave; what the bots wrote stays. Adding the manifest again brings both back.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(
				ctx,
				cmd,
				app.Field{Title: loc.Get("Integration"), Required: true, Complete: completion},
			)
			if err != nil {
				return err
			}
			if len(args) == 0 || args[0] == "" {
				return wrongArgs(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			found := make([]integration, len(args))
			names := make([]string, len(args))
			for n, ref := range args {
				i, errFind := o.find(ctx, ref)
				if errFind != nil {
					return errFind
				}
				found[n], names[n] = *i, i.Name
			}
			if err = st.Confirm(ctx, removeQuestion(st, strings.Join(names, ", "))); err != nil {
				return err
			}
			return app.Each(ctx, st, found, func(ctx context.Context, i integration) (any, string, error) {
				text, errRemove := o.remove(ctx, i)
				return i, text, errRemove
			})
		},
	}, complete.Spec{Rest: completion})
}

func removeQuestion(st *app.State, names string) string {
	return st.Locale.Get(
		"Remove %s from the workspace? It stops at once and its bot leaves; what it wrote stays.",
		names,
	)
}

func (o *opened) remove(ctx context.Context, i integration) (string, error) {
	if _, err := o.c.IntegrationsIdDeleteWithResponse(ctx, i.Id,
		&api.IntegrationsIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
		return "", o.r.APIError(err)
	}
	return o.st.Locale.Get("%s removed from the workspace", i.Name), nil
}

func secretCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "secret",
		Usage: loc.Get("Replace the secret of an integration"),
		Commands: []*cli.Command{onOne(st, &cli.Command{
			Name:  "rotate",
			Usage: loc.Get("Drop the secret and tokens of an integration, and set it up again"),
			Description: loc.Get(
				"For a secret that leaked: the integration stops at once, until its setup, which opens in the browser, is finished.",
			),
			Flags: []cli.Flag{noBrowserFlag(st)},
		}, nil, func(ctx context.Context, cmd *cli.Command, o *opened, i integration) error {
			if err := st.Confirm(ctx,
				loc.Get("Drop the secret of %s? It stops until its setup is finished again.", i.Name)); err != nil {
				return err
			}
			res, err := o.c.IntegrationsIdSecretPostWithResponse(ctx, i.Id,
				&api.IntegrationsIdSecretPostParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return o.refused(err)
			}
			return o.goSetup(res.JSON200, loc.Get("secret of %s dropped", i.Name), res.JSON200.SetupRedirect,
				cmd.Bool(flagNoBrowser))
		})},
	}
}

func paused(i integration) bool { return i.Webhook != nil && i.Webhook.PausedAt != nil }

func webhookCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "webhook",
		Usage: loc.Get("Resume the webhook of an integration"),
		Commands: []*cli.Command{onOne(st, &cli.Command{
			Name:  "resume",
			Usage: loc.Get("Resume the webhook of an integration, paused after failing for a day"),
			Description: loc.Get(
				"The events waiting are sent again right away. bp int deliveries --failed shows why it failed.",
			),
		}, paused, func(ctx context.Context, _ *cli.Command, o *opened, i integration) error {
			now, err := o.resume(ctx, i)
			if err != nil {
				return err
			}
			return st.Printer.Message(now, resumed(st, i))
		})},
	}
}

func (o *opened) resume(ctx context.Context, i integration) (*integration, error) {
	res, err := o.c.IntegrationsIdWebhooksResumePostWithResponse(ctx, i.Id,
		&api.IntegrationsIdWebhooksResumePostParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.refused(err)
	}
	return res.JSON200, nil
}

func resumed(st *app.State, i integration) string {
	return st.Locale.Get("webhook of %s resumed", i.Name)
}
