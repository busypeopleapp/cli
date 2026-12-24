package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/apicmd"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/tui"
)

// The types of storage, and the keys of their settings.
const (
	typeLocal  = "local"
	typeS3     = "s3"
	typeAzblob = "azblob"

	keyRootPath   = "root_path"
	keyFileMode   = "file_mode"
	keyBucket     = "bucket"
	keyEndpoint   = "endpoint"
	keyRegion     = "region"
	keyAccessKey  = "access_key"
	keySecretKey  = "secret_key"
	keyPathStyle  = "use_path_style"
	keyAccountURL = "account_url"
	keyContainer  = "container"
	keyAccountKey = "account_key"

	// octal is the base file modes are written in.
	octal = 8
)

var storageTypes = []string{typeLocal, typeS3, typeAzblob}

// valueKind is how a setting of a storage is written.
type valueKind int

const (
	plain valueKind = iota
	// octalMode is that of files, a number written in octal.
	octalMode
	yesNo
)

// driverField is a setting of a type of storage.
type driverField struct {
	key, flag    string
	title, usage string
	kind         valueKind
	required     bool
	// secret is never a flag: it is asked for, or read on stdin.
	secret bool
}

// driver is a type of storage.
type driver struct {
	kind, title string
	fields      []driverField
	post        func(ctx context.Context, c *api.ClientWithResponses, body []byte) (*storage, error)
}

// draftStorage is a storage to create, or what one becomes.
type draftStorage struct {
	driver   *driver
	name     string
	settings map[string]any
}

func drivers(st *app.State) []*driver {
	loc := st.Locale
	return []*driver{
		{
			kind: typeLocal, title: loc.Get("A folder of the server"),
			fields: []driverField{
				{
					key: keyRootPath, flag: "root-path", title: loc.Get("Folder"), required: true,
					usage: loc.Get("local: the `folder` of the server, from its root"),
				},
				{
					key: keyFileMode, flag: "file-mode", title: loc.Get("File mode"), kind: octalMode,
					usage: loc.Get("local: the `mode` of the files, in octal; 600 by default"),
				},
			},
			post: func(ctx context.Context, c *api.ClientWithResponses, body []byte) (*storage, error) {
				res, err := c.StoragesLocalPostWithBodyWithResponse(ctx, contentJSON, bytes.NewReader(body))
				if err != nil {
					return nil, err //nolint:wrapcheck // postStorage explains it.
				}
				return res.JSON201, nil
			},
		},
		{
			kind: typeS3, title: loc.Get("S3, or a compatible service"),
			fields: []driverField{
				{
					key: keyBucket, flag: "bucket", title: loc.Get("Bucket"), required: true,
					usage: loc.Get("s3: the `bucket`"),
				},
				{
					key: keyEndpoint, flag: "endpoint", title: loc.Get("Endpoint"), required: true,
					usage: loc.Get("s3: the `address` of the service, such as https://s3.amazonaws.com"),
				},
				{
					key: keyRegion, flag: "region", title: loc.Get("Region"),
					usage: loc.Get("s3: the `region`; us-east-1 by default"),
				},
				{
					key: keyAccessKey, flag: "access-key", title: loc.Get("Access key"), required: true,
					usage: loc.Get("s3: the `id` of the access key"),
				},
				{key: keySecretKey, title: loc.Get("Secret key"), required: true, secret: true},
				{
					key: keyPathStyle, flag: "path-style", title: loc.Get("Path-style addresses"), kind: yesNo,
					usage: loc.Get("s3: names the bucket in the path, not in the host, as MinIO needs"),
				},
			},
			post: func(ctx context.Context, c *api.ClientWithResponses, body []byte) (*storage, error) {
				res, err := c.StoragesS3PostWithBodyWithResponse(ctx, contentJSON, bytes.NewReader(body))
				if err != nil {
					return nil, err //nolint:wrapcheck // postStorage explains it.
				}
				return res.JSON201, nil
			},
		},
		{
			kind: typeAzblob, title: loc.Get("Azure Blob Storage"),
			fields: []driverField{
				{
					key:      keyAccountURL,
					flag:     "account-url",
					title:    loc.Get("Account address"),
					required: true,
					usage: loc.Get(
						"azblob: the `address` of the account, such as https://account.blob.core.windows.net/",
					),
				},
				{
					key: keyContainer, flag: "container", title: loc.Get("Container"), required: true,
					usage: loc.Get("azblob: the `container`, which exists already"),
				},
				{key: keyAccountKey, title: loc.Get("Account key"), secret: true},
			},
			post: func(ctx context.Context, c *api.ClientWithResponses, body []byte) (*storage, error) {
				res, err := c.StoragesAzblobPostWithBodyWithResponse(ctx, contentJSON, bytes.NewReader(body))
				if err != nil {
					return nil, err //nolint:wrapcheck // postStorage explains it.
				}
				return res.JSON201, nil
			},
		},
	}
}

// driverOf is the type of storage kind names, nil for an unknown one.
func driverOf(st *app.State, kind string) *driver {
	all := drivers(st)
	i := slices.IndexFunc(all, func(d *driver) bool { return d.kind == kind })
	if i < 0 {
		return nil
	}
	return all[i]
}

func wrongType(st *app.State, kind string) error {
	return app.UsageError{Err: st.Locale.Errorf(
		"no type of storage %s: there are %s", kind, strings.Join(storageTypes, ", "),
	)}
}

// storageFlags are the flags of the settings of a storage.
func storageFlags(st *app.State) []cli.Flag {
	loc := st.Locale
	var flags []cli.Flag
	for _, d := range drivers(st) {
		for _, f := range d.fields {
			switch {
			case f.secret:
			case f.kind == yesNo:
				flags = append(flags, &cli.BoolFlag{Name: f.flag, Usage: f.usage})
			default:
				flags = append(flags, &cli.StringFlag{Name: f.flag, Usage: f.usage})
			}
		}
	}
	return append(flags,
		&cli.BoolFlag{
			Name: flagStdin,
			Usage: loc.Get(
				"reads the secret key (s3), or the account key (azblob, for Azurite), from the standard input",
			),
		},
		&cli.StringFlag{
			Name: flagFile, Aliases: []string{"F"},
			Usage: loc.Get("reads the settings from this `path`, JSON with comments; - for stdin"),
		},
	)
}

func storageFlagValues() map[string]complete.Func {
	return map[string]complete.Func{"region": complete.Words("us-east-1", "eu-west-1", "eu-west-3", "eu-central-1")}
}

// settingsOf are the settings of s; none when they can't be read.
func settingsOf(s storage) map[string]any {
	settings := map[string]any{}
	decoder := json.NewDecoder(strings.NewReader(s.Settings))
	decoder.UseNumber()
	if err := decoder.Decode(&settings); err != nil {
		return map[string]any{}
	}
	return settings
}

// shown is a value of f as a user writes it; empty for none.
func (f driverField) shown(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case bool:
		if v {
			return switchOn
		}
	case json.Number:
		if n, err := v.Int64(); err == nil && n > 0 {
			return strconv.FormatInt(n, octal)
		}
	}
	return ""
}

// readMode reads the mode of files, in octal, as the server takes it.
func readMode(st *app.State, value string) (json.Number, error) {
	n, err := strconv.ParseUint(strings.TrimSpace(value), octal, 32)
	if err != nil || n == 0 || n > 0o777 {
		return "", st.Locale.Errorf("%q is not a mode of files: give one in octal, such as 600 or 644", value)
	}
	return number(int64(n)), nil
}

// same tells whether two settings of d are the same.
func (d *driver) same(a, b map[string]any) bool {
	return !slices.ContainsFunc(d.fields, func(f driverField) bool { return f.shown(a[f.key]) != f.shown(b[f.key]) })
}

// set gives settings a value a user wrote, an empty one clearing it.
func (d *driver) set(st *app.State, settings map[string]any, f driverField, value string) error {
	switch value = strings.TrimSpace(value); {
	case value == "":
		delete(settings, f.key)
	case f.kind == octalMode:
		n, err := readMode(st, value)
		if err != nil {
			return app.UsageError{Err: err}
		}
		settings[f.key] = n
	case f.kind == yesNo:
		settings[f.key] = value == switchOn
	default:
		settings[f.key] = value
	}
	return nil
}

// secret is the setting of d that is one, and whether there is one.
func (d *driver) secret() (driverField, bool) {
	i := slices.IndexFunc(d.fields, func(f driverField) bool { return f.secret })
	if i < 0 {
		return driverField{}, false
	}
	return d.fields[i], true
}

// storageSettings are the settings of a storage of the type d: those of s,
// when it exists, then those of --file, then those of the flags. A secret
// they need is asked for.
func (o *opened) storageSettings(
	ctx context.Context, cmd *cli.Command, d *driver, s *storage,
) (map[string]any, error) {
	settings := map[string]any{}
	if s != nil {
		settings = settingsOf(*s)
	}
	if err := o.storageFile(cmd, settings); err != nil {
		return nil, err
	}
	for _, other := range drivers(o.st) {
		if err := d.setFlags(o.st, cmd, other, settings); err != nil {
			return nil, err
		}
	}
	if err := o.storageSecret(ctx, cmd, d, settings); err != nil {
		return nil, err
	}
	return settings, o.checkStorage(d, settings)
}

// setFlags sets in settings what the flags of the type other give, which
// has to be d.
func (d *driver) setFlags(st *app.State, cmd *cli.Command, other *driver, settings map[string]any) error {
	for _, f := range other.fields {
		if f.secret || !cmd.IsSet(f.flag) {
			continue
		}
		if other.kind != d.kind {
			return app.UsageError{
				Err: st.Locale.Errorf("--%s is a setting of %s, not of %s", f.flag, other.kind, d.kind),
			}
		}
		value := cmd.String(f.flag)
		if f.kind == yesNo {
			value = switchOff
			if cmd.Bool(f.flag) {
				value = switchOn
			}
		}
		if err := d.set(st, settings, f, value); err != nil {
			return err
		}
	}
	return nil
}

// storageSecret reads the secret of a storage on stdin with --stdin, or
// asks for the one it needs.
func (o *opened) storageSecret(ctx context.Context, cmd *cli.Command, d *driver, settings map[string]any) error {
	f, has := d.secret()
	stdin := cmd.Bool(flagStdin)
	switch {
	case stdin && !has:
		return app.UsageError{
			Err: o.st.Locale.Errorf("a storage of the type %s has no secret: --stdin is for the others", d.kind),
		}
	case stdin && cmd.String(flagFile) == "-":
		return app.UsageError{Err: o.st.Locale.Errorf("--stdin and --file - can't both read the standard input")}
	case !stdin && (!f.required || f.shown(settings[f.key]) != ""):
		return nil
	}
	// What else is missing is said before a secret is asked for.
	if !stdin {
		if err := o.missing(d, settings, false); err != nil {
			return err
		}
	}
	secret, err := o.st.Secret(ctx, stdin, f.title)
	if err != nil {
		return err //nolint:wrapcheck // It says what to do.
	}
	return d.set(o.st, settings, f, secret)
}

// storageFile puts the settings of --file over settings.
func (o *opened) storageFile(cmd *cli.Command, settings map[string]any) error {
	loc := o.st.Locale
	if !cmd.IsSet(flagFile) {
		return nil
	}
	content, err := o.st.ReadText(cmd.String(flagFile))
	if err != nil {
		return err //nolint:wrapcheck // It says what failed.
	}
	_, problems, empty := apicmd.ParseBody(content, func(value any) []string {
		given, ok := value.(map[string]any)
		if !ok {
			return []string{loc.Get("it is not a JSON object")}
		}
		for key, v := range given {
			// A mode written as people do: "644".
			if written, isText := v.(string); isText && key == keyFileMode {
				n, errMode := readMode(o.st, written)
				if errMode != nil {
					return []string{errMode.Error()}
				}
				v = n
			}
			settings[key] = v
		}
		return nil
	})
	if empty {
		return app.UsageError{Err: loc.Errorf("%s is empty", cmd.String(flagFile))}
	}
	if len(problems) > 0 {
		return o.wrongStorage(problems)
	}
	return nil
}

func (o *opened) wrongStorage(problems []string) error {
	return app.UsageError{Err: o.st.Locale.Errorf("these settings can't be sent: %s", strings.Join(problems, "; "))}
}

// missing refuses settings without one d needs; its secret counts with
// secrets.
func (o *opened) missing(d *driver, settings map[string]any, secrets bool) error {
	var names []string
	for _, f := range d.fields {
		if !f.required || (f.secret && !secrets) || f.shown(settings[f.key]) != "" {
			continue
		}
		if value, given := settings[f.key]; given && value != "" {
			continue // Not of its type: checkStorage says so.
		}
		if f.secret {
			names = append(names, f.key)
		} else {
			names = append(names, "--"+f.flag)
		}
	}
	if len(names) == 0 {
		return nil
	}
	return app.UsageError{
		Err: o.st.Locale.Errorf("a storage of the type %s needs: %s", d.kind, strings.Join(names, ", ")),
	}
}

// checkStorage refuses settings the API's document doesn't take.
func (o *opened) checkStorage(d *driver, settings map[string]any) error {
	if err := o.missing(d, settings, true); err != nil {
		return err
	}
	for _, f := range d.fields {
		if _, given := settings[f.key]; f.kind == yesNo && !given {
			settings[f.key] = false
		}
	}
	spec, schema, err := apicmd.BodySchema(http.MethodPost, "/storages/"+d.kind)
	if err != nil {
		return err //nolint:wrapcheck // The embedded document's own error.
	}
	if problems := spec.Validate(o.st.Locale, schema, map[string]any{keyName: d.kind, keySettings: settings}); len(
		problems) > 0 {
		return o.wrongStorage(problems)
	}
	return nil
}

// askNewStorage asks for the type of a storage to create, then for the
// rest.
func (o *opened) askNewStorage(ctx context.Context, env tui.Env, d *draftStorage) error {
	var options []tui.Option[*driver]
	for _, one := range drivers(o.st) {
		options = append(options, tui.Option[*driver]{Label: one.title, Value: one})
	}
	chosen, err := tui.Pick(ctx, env, o.st.Locale.Get("Where are the files kept?"), options)
	if err != nil {
		return err //nolint:wrapcheck // An aborted form, as is.
	}
	d.driver = chosen
	return o.askStorage(ctx, env, d, map[string]any{})
}

// askStorage asks for the name and the settings of d, starting from those
// it has and now.
func (o *opened) askStorage(ctx context.Context, env tui.Env, d *draftStorage, now map[string]any) error {
	loc := o.st.Locale
	answers := make([]string, len(d.driver.fields))
	form := []tui.FormField{{Title: loc.Get("Name"), Value: &d.name, Required: true}}
	for i, f := range d.driver.fields {
		if f.secret {
			continue
		}
		answers[i] = f.shown(now[f.key])
		field := tui.FormField{Title: f.title, Value: &answers[i], Required: f.required}
		if !f.required && f.kind != yesNo {
			field.Title = loc.Get("%s (optional)", f.title)
		}
		switch f.kind {
		case octalMode:
			field.Check = optional(func(value string) error {
				_, err := readMode(o.st, value)
				return err
			})
		case yesNo:
			if answers[i] == "" {
				answers[i] = switchOff
			}
			field.Options = []tui.Option[string]{
				{Label: loc.Get("no"), Value: switchOff}, {Label: loc.Get("yes"), Value: switchOn},
			}
		case plain:
		}
		form = append(form, field)
	}
	if err := tui.Form(ctx, env, form); err != nil {
		return err //nolint:wrapcheck // An aborted form, as is.
	}
	d.name, d.settings = strings.TrimSpace(d.name), map[string]any{}
	for i, f := range d.driver.fields {
		if f.secret {
			answers[i] = f.shown(now[f.key])
		}
		if err := d.driver.set(o.st, d.settings, f, answers[i]); err != nil {
			return err
		}
	}
	if err := o.askSecret(ctx, env, d); err != nil {
		return err
	}
	return o.checkStorage(d.driver, d.settings)
}

// askSecret asks for the secret of d; an empty answer keeps the one it
// has.
func (o *opened) askSecret(ctx context.Context, env tui.Env, d *draftStorage) error {
	f, has := d.driver.secret()
	kept := f.shown(d.settings[f.key]) != ""
	url, _ := d.settings[keyAccountURL].(string)
	// The key of an Azure account is only for its emulator, over http.
	if !has || (!f.required && !kept && !strings.HasPrefix(url, "http://")) {
		return nil
	}
	title := f.title
	if kept {
		title = o.st.Locale.Get("%s (empty to keep it)", f.title)
	}
	secret, err := tui.Password(ctx, env, title)
	if err != nil {
		return err //nolint:wrapcheck // An aborted form, as is.
	}
	if secret == "" && kept {
		return nil
	}
	return d.driver.set(o.st, d.settings, f, secret)
}
