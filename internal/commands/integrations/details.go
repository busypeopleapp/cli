package integrations

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/output"
)

// listing is what the manifest of an integration says of it, before and
// after it is added.
type listing = api.IntegrationsPreviewOutput

func listingOf(i integration) *listing {
	l := &listing{
		Name:             i.Name,
		Description:      i.Description,
		Summary:          i.Summary,
		Publisher:        i.Publisher,
		Support:          i.Support,
		License:          i.License,
		SourceUrl:        i.SourceUrl,
		DataLocation:     i.DataLocation,
		HomepageUrl:      i.HomepageUrl,
		DocumentationUrl: i.DocumentationUrl,
		PrivacyUrl:       i.PrivacyUrl,
		TermsUrl:         i.TermsUrl,
		ChangelogUrl:     i.ChangelogUrl,
		SetupUrl:         i.SetupUrl,
		SettingsUrl:      i.SettingsUrl,
		WebhookUrl:       i.WebhookUrl,
		Scopes:           i.Scopes,
		Events:           i.Events,
		Categories:       make([]api.IntegrationsPreviewOutputCategories, len(i.Categories)),
	}
	for n, c := range i.Categories {
		l.Categories[n] = api.IntegrationsPreviewOutputCategories(c)
	}
	if i.Pricing != nil {
		l.Pricing = new(api.IntegrationsPreviewOutputPricing(*i.Pricing))
	}
	return l
}

// publisher is who publishes an integration; empty when it doesn't tell.
func publisher(l *listing) string {
	if l.Publisher == nil {
		return ""
	}
	return contact(l.Publisher.Name, l.Publisher.Email, l.Publisher.Url)
}

func support(l *listing) string {
	if l.Support == nil {
		return ""
	}
	return contact("", deref(l.Support.Email), l.Support.Url)
}

func categories(l *listing) string {
	names := make([]string, len(l.Categories))
	for i, c := range l.Categories {
		names[i] = strings.ReplaceAll(string(c), "_", " ")
	}
	return strings.Join(names, ", ")
}

// known are the fields that have a value.
func known(fields ...output.Field) []output.Field {
	var kept []output.Field
	for _, f := range fields {
		if f.Value != "" {
			kept = append(kept, f)
		}
	}
	return kept
}

// about are the fields of l, with what each scope allows.
func (o *opened) about(ctx context.Context, l *listing) ([]output.Field, error) {
	loc := o.st.Locale
	scopes, err := o.described(ctx, l.Scopes)
	if err != nil {
		return nil, err
	}
	return known(
		output.Field{Label: loc.Get("Name"), Value: l.Name},
		output.Field{Label: loc.Get("Summary"), Value: deref(l.Summary)},
		output.Field{Label: loc.Get("Description"), Value: deref(l.Description)},
		output.Field{Label: loc.Get("Publisher"), Value: publisher(l)},
		output.Field{Label: loc.Get("Categories"), Value: categories(l)},
		output.Field{Label: loc.Get("Allowed to"), Value: lines(scopes)},
		output.Field{Label: loc.Get("Receives"), Value: lines(l.Events)},
		output.Field{Label: loc.Get("Keeps data in"), Value: strings.Join(l.DataLocation, ", ")},
		output.Field{Label: loc.Get("Price"), Value: string(deref(l.Pricing))},
		output.Field{Label: loc.Get("License"), Value: deref(l.License)},
		output.Field{Label: loc.Get("Source code"), Value: deref(l.SourceUrl)},
		output.Field{Label: loc.Get("Site"), Value: deref(l.HomepageUrl)},
		output.Field{Label: loc.Get("Documentation"), Value: deref(l.DocumentationUrl)},
		output.Field{Label: loc.Get("Support"), Value: support(l)},
		output.Field{Label: loc.Get("Privacy policy"), Value: deref(l.PrivacyUrl)},
		output.Field{Label: loc.Get("Terms of service"), Value: deref(l.TermsUrl)},
		output.Field{Label: loc.Get("Changes"), Value: deref(l.ChangelogUrl)},
		output.Field{Label: loc.Get("Setup page"), Value: l.SetupUrl},
		output.Field{Label: loc.Get("Settings page"), Value: deref(l.SettingsUrl)},
		output.Field{Label: loc.Get("Webhook"), Value: deref(l.WebhookUrl)},
	), nil
}

// fields are the details of an integration added.
func (o *opened) fields(ctx context.Context, i integration) ([]output.Field, error) {
	loc := o.st.Locale
	about, err := o.about(ctx, listingOf(i))
	if err != nil {
		return nil, err
	}
	by := ""
	if i.AddedBy != nil {
		names, errNames := o.r.MemberNames(ctx, nil, []uuid.UUID{*i.AddedBy}...)
		if errNames != nil {
			return nil, errNames
		}
		by = names[*i.AddedBy]
	}
	fields := known(
		output.Field{Label: loc.Get("ID"), Value: i.Id.String()},
		output.Field{Label: loc.Get("Handle"), Value: handle(i)},
		output.Field{Label: loc.Get("State"), Value: o.state(i)},
	)
	if i.Update != nil {
		added, errAdded := o.described(ctx, i.Update.AddedScopes)
		if errAdded != nil {
			return nil, errAdded
		}
		fields = append(fields, output.Field{
			Label: loc.Get("Its update adds"), Value: lines(append(added, i.Update.AddedEvents...)),
		})
	}
	if i.Webhook != nil {
		fields = append(fields, output.Field{Label: loc.Get("Webhook state"), Value: o.health(i)})
	}
	if i.ManifestWarning != nil {
		fields = append(fields, output.Field{
			Label: loc.Get("Manifest problem"),
			Value: loc.Get(
				"%s, since %s",
				i.ManifestWarning.Message,
				conversation.Moment(loc, i.ManifestWarning.Since),
			),
		})
	}
	fields = append(fields, about...)
	return append(fields, known(
		output.Field{Label: loc.Get("Manifest"), Value: i.ManifestUrl},
		output.Field{Label: loc.Get("Added"), Value: day(loc, i.AddedAt)},
		output.Field{Label: loc.Get("Added by"), Value: by},
	)...), nil
}

// health says how the webhook of i fares.
func (o *opened) health(i integration) string {
	loc := o.st.Locale
	w := i.Webhook
	text := loc.Get("working")
	switch {
	case w.PausedAt != nil:
		text = loc.Get("paused since %s: resume it with bp int webhook resume", conversation.Moment(loc, *w.PausedAt))
	case w.FailingSince != nil:
		text = loc.Get("failing since %s", conversation.Moment(loc, *w.FailingSince))
	}
	return strings.Join([]string{
		text,
		loc.GetN("%d event waiting", "%d events waiting", int(w.Pending), w.Pending),
		loc.GetN("%d event dropped in 7 days", "%d events dropped in 7 days", int(w.Dropped), w.Dropped),
	}, ", ")
}

// described are scopes, each with what it allows.
func (o *opened) described(ctx context.Context, scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return nil, nil
	}
	if o.scopes == nil {
		list, err := o.allScopes(ctx)
		if err != nil {
			return nil, err
		}
		o.scopes = make(map[string]string, len(list))
		for _, s := range list {
			o.scopes[s.Scope] = s.Description
		}
	}
	out := make([]string, len(scopes))
	for i, s := range scopes {
		out[i] = strings.Join(nonEmpty(s, o.scopes[s]), ": ")
	}
	return out, nil
}

func (o *opened) allScopes(ctx context.Context) ([]api.IntegrationsScopeOutput, error) {
	res, err := o.c.IntegrationsScopesGetWithResponse(ctx,
		&api.IntegrationsScopesGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200.List, nil
}
