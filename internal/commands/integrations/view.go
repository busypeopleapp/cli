package integrations

import (
	"context"
	"net/url"
	"strings"

	tea "charm.land/bubbletea/v2"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/tui"
)

// logView is how many lines the view reads of the deliveries and calls of
// an integration.
var logView = paging.Options{Limit: 200}

type action = func(ctx context.Context, env tui.Env, i integration) (string, error)

// view opens the interactive list of integrations: Enter shows one, and a
// key for each thing to do.
func (o *opened) view(ctx context.Context, env tui.Env, found []integration) error {
	loc := o.st.Locale
	// links are the setups and settings no browser opened, printed once the view closes.
	var links []string
	// toSetup opens a setup, and says what was done before it.
	toSetup := func(done, link string) string {
		if err := o.browse(link); err != nil {
			links = append(links, link)
			return loc.Get("%s: its setup link is shown when this list closes", done)
		}
		return loc.Get("%s: finish its setup in the browser", done)
	}
	toSettings := func(name, link string) string {
		if err := o.browse(link); err != nil {
			links = append(links, link)
			return loc.Get("%s: the link of its settings is shown when this list closes", name)
		}
		return loc.Get("the settings of %s are open in the browser", name)
	}
	err := tui.Records[integration]{
		Title: loc.Get("Integrations"), Columns: columns(o.st), Row: o.row, List: o.list,
		Open: func(i integration) tea.Cmd {
			return o.st.Printer.OpenMarkdown(ctx, env, i.Name, func(ctx context.Context) (string, error) {
				fields, err := o.fields(ctx, i)
				return lines([]string{output.FieldsMarkdown(fields), logo(i)}), err
			}, []string{logoPrefix}, o.picture)
		},
		Actions: []tui.RecordAction[integration]{
			{Key: "n", Help: loc.Get("new"), Always: true, Run: o.addIn(toSetup)},
			{
				Key:  "s",
				Help: loc.Get("setup"),
				Run: func(ctx context.Context, _ tui.Env, i integration) (string, error) {
					redirect, err := o.setup(ctx, i)
					if err != nil {
						return "", err
					}
					return toSetup(i.Name, redirect.SetupRedirect), nil
				},
			},
			{
				Key:     "o",
				Help:    loc.Get("settings"),
				Enabled: configurable,
				Run: func(ctx context.Context, _ tui.Env, i integration) (string, error) {
					redirect, err := o.settings(ctx, i)
					if err != nil {
						return "", err
					}
					return toSettings(i.Name, redirect.SettingsRedirect), nil
				},
			},
			{Key: "a", Help: loc.Get("approve"), Enabled: hasUpdate, Run: o.approveIn},
			{Key: "l", Help: loc.Get("deliveries"), Enabled: webhooked, Run: o.deliveriesIn},
			{Key: "c", Help: loc.Get("calls"), Run: o.callsIn},
			{Key: "r", Help: loc.Get("resume"), Enabled: paused, Run: func(
				ctx context.Context, _ tui.Env, i integration,
			) (string, error) {
				_, err := o.resume(ctx, i)
				return resumed(o.st, i), err
			}},
			{
				Key:  "d",
				Help: loc.Get("remove"),
				Run: func(ctx context.Context, env tui.Env, i integration) (string, error) {
					if err := o.st.ConfirmIn(ctx, env, removeQuestion(o.st, i.Name)); err != nil {
						return "", err //nolint:wrapcheck // An aborted form, as is.
					}
					return o.remove(ctx, i)
				},
			},
		},
	}.Show(ctx, env, found)
	for _, link := range links {
		if errNotice := o.st.Printer.Notice(link); errNotice != nil {
			return errNotice
		}
	}
	return err //nolint:wrapcheck // The view's own error.
}

// addIn asks for a manifest, shows what it asks for and adds it.
func (o *opened) addIn(toSetup func(done, link string) string) action {
	return func(ctx context.Context, env tui.Env, _ integration) (string, error) {
		loc := o.st.Locale
		manifest := ""
		if err := tui.Form(ctx, env, []tui.FormField{{
			Title: loc.Get("URL of the manifest, as its developer gives it"), Value: &manifest, Required: true,
			Check: func(text string) error { return checkManifest(o.st, strings.TrimSpace(text)) },
		}}); err != nil {
			return "", err //nolint:wrapcheck // An aborted form, as is.
		}
		manifest = strings.TrimSpace(manifest)
		p, err := o.preview(ctx, manifest)
		if err != nil {
			return "", err
		}
		question, err := o.addQuestion(ctx, p)
		if err != nil {
			return "", err
		}
		if err = o.st.ConfirmIn(ctx, env, question); err != nil {
			return "", err //nolint:wrapcheck // An aborted form, as is.
		}
		added, err := o.add(ctx, manifest, p.ManifestDigest)
		if err != nil {
			return "", err
		}
		return toSetup(loc.Get("%s added", added.Integration.Name), added.SetupRedirect), nil
	}
}

// checkManifest refuses what isn't the URL of a manifest.
func checkManifest(st *app.State, text string) error {
	if u, err := url.Parse(text); err != nil || u.Scheme != "https" || u.Host == "" {
		return st.Locale.Errorf("%s isn't an https URL", text)
	}
	return nil
}

func (o *opened) approveIn(ctx context.Context, env tui.Env, i integration) (string, error) {
	question, err := o.approveQuestion(ctx, i)
	if err != nil {
		return "", err
	}
	if err = o.st.ConfirmIn(ctx, env, question); err != nil {
		return "", err //nolint:wrapcheck // An aborted form, as is.
	}
	_, err = o.approve(ctx, i)
	return approved(o.st, i), err
}

func (o *opened) deliveriesIn(ctx context.Context, env tui.Env, i integration) (string, error) {
	list, err := o.deliveries(ctx, i, false, logView)
	if err != nil {
		return "", err
	}
	return "", tui.Records[delivery]{ //nolint:wrapcheck // The view's own error.
		Title: o.st.Locale.Get("Deliveries of %s", i.Name), Columns: deliveryColumns(o.st), Row: o.deliveryRow,
	}.Show(ctx, env, list)
}

func (o *opened) callsIn(ctx context.Context, env tui.Env, i integration) (string, error) {
	list, err := o.calls(ctx, i, false, logView)
	if err != nil {
		return "", err
	}
	return "", tui.Records[call]{ //nolint:wrapcheck // The view's own error.
		Title: o.st.Locale.Get("Calls of %s", i.Name), Columns: callColumns(o.st), Row: o.callRow,
	}.Show(ctx, env, list)
}
