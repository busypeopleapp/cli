package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/oapi-codegen/runtime/types"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/apicmd"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/editor"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagFile    = "file"
	flagEnabled = "enabled"
	flagEmail   = "email"

	idpOIDC = "oidc"
	idpSAML = "saml"
	idpLDAP = "ldap"

	contentJSON = "application/json"

	pathConnections = "/workspaces/connections"
	pathConnection  = "/workspaces/connections/id"
)

var idpKinds = []string{idpOIDC, idpSAML, idpLDAP}

func idpCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "idp",
		Usage: loc.Get("Manage the workspace's own identity providers (OpenID Connect, SAML, LDAP)"),
		Description: loc.Get(
			"For the admins of the workspace. They sign in the emails of its verified domains: see bp wsp domains. The configuration is JSON with comments, written in my editor, or given with --file (- for stdin): never as flags, since it has secrets.",
		),
		Commands: []*cli.Command{
			idpListCommand(st), idpShowCommand(st), idpAddCommand(st), idpUpdateCommand(st), idpTestCommand(st),
			idpDeleteCommand(st),
		},
	}
}

func idpListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    verbList,
		Aliases: []string{aliasList},
		Usage:   loc.Get("List the identity providers"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.connections(ctx)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("KIND"), loc.Get("STATUS")).
				Empty(loc.Get("No identity provider: add one with bp wsp idp add."))
			for _, c := range list {
				if err = w.Add(c, c.Id.String(), c.Name, c.Kind, idpStatus(st, c)); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func idpShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbShow,
		Usage:     loc.Get("Show an identity provider: its configuration, and the URLs to register there"),
		ArgsUsage: loc.Get("<idp>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			_, c, err := openConnection(ctx, st, cmd)
			if err != nil {
				return err
			}
			return st.Printer.Object(c, connectionFields(st, *c))
		},
	}, complete.Spec{Args: []complete.Func{completeConnections(st)}})
}

func idpAddCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:  verbAdd,
		Usage: loc.Get("Add an identity provider"),
		Description: loc.Get(
			"Opens my editor on the configuration to fill in; --file gives it already written, such as {\"kind\": \"oidc\", \"name\": \"Example\", \"oidc\": {\"issuer\": ..., \"client_id\": ..., \"client_secret\": ...}}. A flag replaces what it says. Register at the provider the URLs it then shows, and turn it on: bp wsp idp update <idp> --enabled on.",
		),
		Flags: append([]cli.Flag{
			&cli.StringFlag{Name: flagKind, Usage: loc.Get("the `kind` of provider: oidc, saml or ldap")},
		}, connectionFlags(st)...),
		Action: func(ctx context.Context, cmd *cli.Command) error { return addConnection(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{
		flagKind: complete.Words(idpKinds...), flagEnabled: complete.Words(on, off),
	}})
}

func idpUpdateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbUpdate,
		Usage:     loc.Get("Change an identity provider, turn it on or off"),
		ArgsUsage: loc.Get("<idp>"),
		Description: loc.Get(
			"With --name and --enabled alone, changes only them. Otherwise opens my editor on its configuration, or reads --file, with only what changes. The secrets aren't shown: those left out stay.",
		),
		Flags:  connectionFlags(st),
		Action: func(ctx context.Context, cmd *cli.Command) error { return updateConnection(ctx, st, cmd) },
	}, complete.Spec{
		Args:  []complete.Func{completeConnections(st)},
		Flags: map[string]complete.Func{flagEnabled: complete.Words(on, off)},
	})
}

func idpTestCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        "test",
		Usage:       loc.Get("Check that the server reaches an LDAP directory, and finds a user there"),
		ArgsUsage:   loc.Get("<idp>"),
		Description: loc.Get("Changes nothing, whether the provider is on or off. Only for LDAP."),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagEmail, Usage: loc.Get("looks for the user of this `email` too")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, c, err := openConnection(ctx, st, cmd)
			if err != nil {
				return err
			}
			if c.Kind != idpLDAP {
				return app.UsageError{Err: loc.Errorf("%s is not an LDAP directory: only those are tested", c.Name)}
			}
			var in api.WorkspacesPostConnectionTestInput
			if email := cmd.String(flagEmail); email != "" {
				in.Email = new(types.Email(email))
			}
			res, err := o.c.WorkspacesConnectionsConnectionIdTestPostWithResponse(ctx, c.Id,
				&api.WorkspacesConnectionsConnectionIdTestPostParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
			if err != nil {
				return o.r.APIError(err)
			}
			switch out := res.JSON200; {
			case !out.Ok:
				return exitcode.New(exitcode.Failure, testError(st, c.Name, deref(out.Error)))
			case out.User != nil:
				return st.Printer.Message(out,
					loc.Get("%s answers, and finds %s: %s", c.Name, out.User.Email, out.User.Dn))
			default:
				return st.Printer.Message(out, loc.Get("%s answers", c.Name))
			}
		},
	}, complete.Spec{Args: []complete.Func{completeConnections(st)}})
}

func idpDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbDelete,
		Aliases:   []string{aliasDelete},
		Usage:     loc.Get("Remove an identity provider"),
		ArgsUsage: loc.Get("<idp>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, c, err := openConnection(ctx, st, cmd)
			if err != nil {
				return err
			}
			return o.remove(ctx, c,
				loc.Get("Remove %s? Nobody signs in with it anymore, and the sessions opened with it end.", c.Name),
				loc.Get("%s removed", c.Name),
				func() error {
					_, errDelete := o.c.WorkspacesConnectionsConnectionIdDeleteWithResponse(ctx, c.Id,
						&api.WorkspacesConnectionsConnectionIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
					return errDelete //nolint:wrapcheck // remove explains it.
				})
		},
	}, complete.Spec{Args: []complete.Func{completeConnections(st)}})
}

func addConnection(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if err := noArgs(st, cmd); err != nil {
		return err
	}
	flags, err := connectionChanges(st, cmd)
	if err != nil {
		return err
	}
	kind, err := connectionKind(ctx, st, cmd)
	if err != nil {
		return err
	}
	if kind != "" {
		flags[flagKind] = kind
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	template, check, err := newConnection(st, kind, flags)
	if err != nil {
		return err
	}
	body, err := connectionBody(ctx, st, cmd, template, flags, check)
	if err != nil {
		return err
	}
	data, err := json.Marshal(body)
	if err != nil {
		return loc.Errorf("can't write the request: %v", err)
	}
	res, err := o.c.WorkspacesConnectionsPostWithBodyWithResponse(ctx,
		&api.WorkspacesConnectionsPostParams{XBusypeopleWorkspace: o.r.Workspace()}, contentJSON, bytes.NewReader(data))
	if err != nil {
		return o.r.APIError(err)
	}
	return st.Printer.Object(res.JSON201, connectionFields(st, *res.JSON201))
}

// connectionKind is --kind, asked for when the configuration is written in
// the editor; empty when --file is to say it.
func connectionKind(ctx context.Context, st *app.State, cmd *cli.Command) (string, error) {
	loc := st.Locale
	if !cmd.IsSet(flagFile) {
		if _, ok := st.Printer.Views(); !ok {
			return "", needFile(st)
		}
		choices := make([]tui.Option[string], len(idpKinds))
		for i, k := range idpKinds {
			choices[i] = tui.Option[string]{Label: k, Value: k}
		}
		if _, err := st.Args(ctx, cmd,
			app.Field{Title: loc.Get("Kind"), Flag: flagKind, Required: true, Choices: choices}); err != nil {
			return "", err
		}
	}
	kind := cmd.String(flagKind)
	if cmd.IsSet(flagKind) && !slices.Contains(idpKinds, kind) {
		return "", app.UsageError{Err: loc.Errorf("--%s takes one of: %s", flagKind, strings.Join(idpKinds, ", "))}
	}
	return kind, nil
}

func updateConnection(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	body, err := connectionChanges(st, cmd)
	if err != nil {
		return err
	}
	whole := len(body) == 0 || cmd.IsSet(flagFile)
	if _, ok := st.Printer.Views(); !ok && whole && !cmd.IsSet(flagFile) {
		return needFile(st)
	}
	o, c, err := openConnection(ctx, st, cmd)
	if err != nil {
		return err
	}
	if whole {
		template, check, errNow := changedConnection(st, *c)
		if errNow != nil {
			return errNow
		}
		if body, err = connectionBody(ctx, st, cmd, template, body, check); err != nil {
			return err
		}
	}
	dropUnchanged(body, *c)
	if len(body) == 0 {
		return st.Printer.Message(c, loc.Get("nothing changed"))
	}
	// Only a change is left: off is from on.
	if body[flagEnabled] == false {
		if err = st.Confirm(ctx, loc.Get(
			"Turn %s off? Nobody signs in with it anymore, and the sessions opened with it end.", c.Name,
		)); err != nil {
			return err
		}
	}
	data, err := json.Marshal(body)
	if err != nil {
		return loc.Errorf("can't write the request: %v", err)
	}
	res, err := o.c.WorkspacesConnectionsConnectionIdPatchWithBodyWithResponse(ctx, c.Id,
		&api.WorkspacesConnectionsConnectionIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()}, contentJSON,
		bytes.NewReader(data))
	if err != nil {
		return o.r.APIError(err)
	}
	return st.Printer.Message(res.JSON200, loc.Get("%s changed: %s", res.JSON200.Name, idpStatus(st, *res.JSON200)))
}

func connectionFlags(st *app.State) []cli.Flag {
	loc := st.Locale
	return []cli.Flag{
		&cli.StringFlag{Name: flagName, Usage: loc.Get("the `name` on the sign-in button")},
		&cli.StringFlag{Name: flagEnabled, Usage: loc.Get("lets members sign in with it: `on or off`")},
		&cli.StringFlag{
			Name: flagFile, Aliases: []string{"F"},
			Usage: loc.Get("reads the configuration from this `path`, JSON with comments; - for stdin"),
		},
	}
}

// connectionChanges are the fields --name and --enabled give.
func connectionChanges(st *app.State, cmd *cli.Command) (map[string]any, error) {
	changes := map[string]any{}
	if cmd.IsSet(flagName) {
		changes[flagName] = cmd.String(flagName)
	}
	if cmd.IsSet(flagEnabled) {
		enabled, err := switched(st, cmd, flagEnabled)
		if err != nil {
			return nil, err
		}
		changes[flagEnabled] = enabled
	}
	return changes, nil
}

func needFile(st *app.State) error {
	return app.UsageError{Err: st.Locale.Errorf("give the configuration with --file, - for stdin")}
}

// checkBody returns what is wrong in a configuration.
type checkBody func(body map[string]any) []string

// newConnection is what the editor opens on to add a provider of kind, and
// the check of what it gives.
func newConnection(st *app.State, kind string, flags map[string]any) (string, checkBody, error) {
	spec, schema, err := apicmd.BodySchema("POST", pathConnections)
	if err != nil {
		return "", nil, err
	}
	check := func(body map[string]any) []string { return spec.Validate(st.Locale, schema, any(body)) }
	// The fields of this kind only, its configuration being required.
	only := *schema
	only.Required = []string{flagKind, flagName, kind}
	only.Properties = nil
	for _, p := range schema.Properties {
		if p.Name != kind && slices.Contains(idpKinds, p.Name) {
			continue
		}
		if v, given := flags[p.Name]; given {
			field := *spec.Resolve(p.Schema)
			field.Default = v
			p.Schema = &field
			only.Required = append(only.Required, p.Name)
		}
		only.Properties = append(only.Properties, p)
	}
	return spec.TemplateBody(st.Locale, &only), check, nil
}

// changedConnection is what the editor opens on to change c, and the check
// of what it gives.
func changedConnection(st *app.State, c api.WorkspacesConnectionOutput) (string, checkBody, error) {
	loc := st.Locale
	spec, schema, err := apicmd.BodySchema("PATCH", pathConnection)
	if err != nil {
		return "", nil, err
	}
	var now bytes.Buffer
	enc := json.NewEncoder(&now)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err = enc.Encode(map[string]any{
		flagName: c.Name, flagEnabled: c.Enabled, c.Kind: configuration(c),
	}); err != nil {
		return "", nil, loc.Errorf("can't write the configuration: %v", err)
	}
	lines := []string{loc.Get("Save and quit to change %s; empty the file to change nothing.", c.Name)}
	switch {
	case c.Kind == idpOIDC:
		lines = append(lines, loc.Get("client_secret isn't shown: add it to change it."))
	case c.Kind == idpLDAP:
		lines = append(lines, loc.Get("bind_password isn't shown: add it to change it."))
		if c.Ldap != nil && c.Ldap.HasCaCert {
			lines = append(lines, certificateNeeded(st))
		}
	case c.Saml != nil && c.Saml.HasMetadataXml:
		lines = append(lines, metadataNeeded(st))
	}
	var b strings.Builder
	for _, line := range lines {
		b.WriteString("// ")
		b.WriteString(line)
		b.WriteString("\n")
	}
	b.Write(now.Bytes())
	return b.String(), func(body map[string]any) []string {
		problems := spec.Validate(loc, schema, any(body))
		return append(problems, lost(st, c, body)...)
	}, nil
}

// lost is what a change of the configuration would lose without a word:
// the server replaces it whole, and doesn't tell all of it.
func lost(st *app.State, c api.WorkspacesConnectionOutput, body map[string]any) []string {
	config, given := body[c.Kind].(map[string]any)
	if !given || sameConfiguration(config, c) {
		return nil
	}
	has := func(key string) bool { _, ok := config[key]; return ok }
	switch {
	case c.Ldap != nil && c.Ldap.HasCaCert && !has("ca_cert"):
		return []string{certificateNeeded(st)}
	case c.Saml != nil && c.Saml.HasMetadataXml && !has("metadata_xml") && !has("metadata_url"):
		return []string{metadataNeeded(st)}
	default:
		return nil
	}
}

func certificateNeeded(st *app.State) string {
	return st.Locale.Get(`It has a private certificate: to change ldap, give ca_cert again, or "" to remove it.`)
}

func metadataNeeded(st *app.State) string {
	return st.Locale.Get("Its metadata was given whole: to change saml, give metadata_xml again, or metadata_url.")
}

// configuration is that of c, as the server takes it, without what it
// keeps secret.
func configuration(c api.WorkspacesConnectionOutput) map[string]any {
	config := map[string]any{}
	set := func(key string, v *string) {
		if deref(v) != "" {
			config[key] = *v
		}
	}
	switch {
	case c.Oidc != nil:
		config["issuer"], config["client_id"] = c.Oidc.Issuer, c.Oidc.ClientId
		set("email_claim", &c.Oidc.EmailClaim)
	case c.Saml != nil:
		set("metadata_url", c.Saml.MetadataUrl)
		set("email_attribute", c.Saml.EmailAttribute)
	case c.Ldap != nil:
		config["url"], config["start_tls"] = c.Ldap.Url, c.Ldap.StartTls
		config["bind_dn"], config["base_dn"] = c.Ldap.BindDn, c.Ldap.BaseDn
		set("user_filter", &c.Ldap.UserFilter)
		set("email_attribute", &c.Ldap.EmailAttribute)
	}
	return config
}

// sameConfiguration tells whether config is that of c.
func sameConfiguration(config map[string]any, c api.WorkspacesConnectionOutput) bool {
	return maps.Equal(config, configuration(c)) // Texts and booleans only.
}

// dropUnchanged takes out of body what c has already: a configuration sent
// again would be replaced, and checked again at the provider.
func dropUnchanged(body map[string]any, c api.WorkspacesConnectionOutput) {
	if body[flagName] == c.Name {
		delete(body, flagName)
	}
	if body[flagEnabled] == c.Enabled {
		delete(body, flagEnabled)
	}
	if config, ok := body[c.Kind].(map[string]any); ok && sameConfiguration(config, c) {
		delete(body, c.Kind)
	}
}

// connectionBody is the configuration of --file, else the one written in
// the editor from template, with what the flags give.
func connectionBody(
	ctx context.Context, st *app.State, cmd *cli.Command, template string, flags map[string]any, check checkBody,
) (map[string]any, error) {
	loc := st.Locale
	var body map[string]any
	checked := func(value any) []string {
		given, ok := value.(map[string]any)
		if !ok {
			return []string{loc.Get("it is not a JSON object")}
		}
		maps.Copy(given, flags)
		body = given
		return check(given)
	}
	if cmd.IsSet(flagFile) {
		text, err := st.ReadText(cmd.String(flagFile))
		if err != nil {
			return nil, err
		}
		_, problems, empty := apicmd.ParseBody(text, checked)
		if empty {
			return nil, needFile(st)
		}
		if len(problems) > 0 {
			return nil, app.UsageError{
				Err: loc.Errorf("this configuration can't be sent: %s", strings.Join(problems, "; ")),
			}
		}
		return body, nil
	}
	line, _ := editor.Find(st.Config.Editor, st.Getenv)
	_, err := apicmd.Edit(ctx, apicmd.Editing{
		Template: template, Locale: loc, Check: checked,
		Open: func(ctx context.Context, path string) error {
			return editor.Run(ctx, line, path, st.Stdin, st.Stdout, st.Stderr)
		},
	})
	switch {
	case errors.Is(err, apicmd.ErrNothingToSend):
		return nil, loc.Errorf("the file was left empty: nothing changed")
	case errors.Is(err, editor.ErrNoEditor):
		return nil, loc.Errorf("no editor %s: set $EDITOR, or the editor preference", line)
	case err != nil:
		return nil, err //nolint:wrapcheck // It says what failed.
	}
	return body, nil
}

// openConnection opens the session, and finds the provider of the
// argument.
func openConnection(
	ctx context.Context, st *app.State, cmd *cli.Command,
) (*opened, *api.WorkspacesConnectionOutput, error) {
	loc := st.Locale
	return openItem(ctx, st, cmd,
		app.Field{Title: loc.Get("Identity provider"), Required: true, Complete: completeConnections(st)},
		(*opened).connections,
		func(c api.WorkspacesConnectionOutput) (uuid.UUID, []string) { return c.Id, []string{c.Name} },
		func(ref string) error { return loc.Errorf("no identity provider %s: see bp wsp idp ls", ref) })
}

func (o *opened) connections(ctx context.Context) ([]api.WorkspacesConnectionOutput, error) {
	res, err := o.c.WorkspacesConnectionsGetWithResponse(ctx,
		&api.WorkspacesConnectionsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200.List, nil
}

func connectionFields(st *app.State, c api.WorkspacesConnectionOutput) []output.Field {
	loc := st.Locale
	list := []output.Field{
		{Label: loc.Get("Name"), Value: c.Name},
		{Label: loc.Get("ID"), Value: c.Id.String()},
		{Label: loc.Get("Kind"), Value: c.Kind},
		{Label: loc.Get("Status"), Value: idpStatus(st, c)},
	}
	add := func(label, value string) {
		if value != "" {
			list = append(list, output.Field{Label: label, Value: value})
		}
	}
	switch {
	case c.Oidc != nil:
		add(loc.Get("Issuer"), c.Oidc.Issuer)
		add(loc.Get("Client ID"), c.Oidc.ClientId)
		add(loc.Get("Email claim"), c.Oidc.EmailClaim)
		add(loc.Get("Redirect URL to register"), c.CallbackUrl)
	case c.Saml != nil:
		add(loc.Get("Metadata"), deref(c.Saml.MetadataUrl))
		add(loc.Get("Email attribute"), deref(c.Saml.EmailAttribute))
		add(loc.Get("Metadata to register"), c.Saml.SpMetadataUrl)
		add(loc.Get("Entity ID to register"), c.Saml.EntityId)
		add(loc.Get("ACS URL to register"), c.CallbackUrl)
	case c.Ldap != nil:
		add(loc.Get("Directory"), c.Ldap.Url)
		add(loc.Get("Service account"), c.Ldap.BindDn)
		add(loc.Get("Users under"), c.Ldap.BaseDn)
		add(loc.Get("User filter"), c.Ldap.UserFilter)
		add(loc.Get("Email attribute"), c.Ldap.EmailAttribute)
	}
	return list
}

func idpStatus(st *app.State, c api.WorkspacesConnectionOutput) string {
	loc := st.Locale
	switch {
	case !c.Available && deref(c.UnavailableReason) == "plan":
		return loc.Get("not in the workspace's plan")
	case !c.Available:
		return loc.Get("turned off on the instance")
	case c.Enabled:
		return loc.Get("on")
	default:
		return loc.Get("off")
	}
}

// testError says why the test of a directory failed.
func testError(st *app.State, name, reason string) error {
	loc := st.Locale
	switch reason {
	case "unreachable":
		return loc.Errorf("the server can't reach %s over TLS", name)
	case "bind":
		return loc.Errorf("%s refuses the service account: check bind_dn and bind_password", name)
	case "base_dn":
		return loc.Errorf("%s has nothing at base_dn", name)
	case "user_not_found":
		return loc.Errorf("%s answers, but has no user of this email, or several", name)
	default:
		return loc.Errorf("the test of %s failed: %s", name, reason)
	}
}

func completeConnections(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "wsp-idp" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			o := &opened{st: st, r: r, c: r.Client()}
			list, err := o.connections(ctx)
			values := make([]complete.Value, len(list))
			for i, c := range list {
				values[i] = refs.Named(c.Id, c.Name, c.Kind)
			}
			return values, err
		})
}
