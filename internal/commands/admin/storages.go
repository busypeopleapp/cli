package admin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

const flagType = "type"

func storagesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "storages",
		Usage: loc.Get("The storages of the instance: where the files of the workspaces are kept"),
		Description: loc.Get(
			"A storage is named by its name or its id. It is a folder of the server (local), a bucket of S3 or of a compatible service (s3), or a container of Azure Blob Storage (azblob). A new workspace gets the default one.",
		),
		Commands: []*cli.Command{
			storageListCommand(st), storageShowCommand(st), storageCreateCommand(st), storageValidateCommand(st),
			storageUpdateCommand(st), storageDefaultCommand(st), storageDeleteCommand(st),
		},
	}
}

func storageListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdList,
		Aliases:   []string{aliasList},
		Usage:     loc.Get("List the storages, by name"),
		ArgsUsage: loc.Get("[search]"),
		Description: loc.Get(
			"The search is looked for in the names. In the interactive mode, a view: Enter shows a storage, n makes one, e changes one, v checks one, t makes one the default, d deletes one.",
		),
		Flags: append(app.ListFlags(loc), &cli.StringFlag{
			Name: flagType, Usage: loc.Get("only those of this `type`: local, s3 or azblob"),
		}),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			query, err := storageQuery(st, cmd)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list := func(ctx context.Context) ([]storage, error) { return o.findStorages(ctx, query, opts.Options) }
			found, err := list(ctx)
			if err != nil {
				return err
			}
			if env, ok := st.Printer.Views(); ok && len(found) > 0 {
				return o.storagesView(ctx, env, found, list)
			}
			w := st.Printer.List(storageColumns(st)...).Empty(loc.Get("No storage."))
			for _, s := range found {
				if err = w.Add(s, storageRow(st, s)...); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagType: complete.Words(storageTypes...)}})
}

// storageQuery is what the search and the flags of cmd ask for.
func storageQuery(st *app.State, cmd *cli.Command) (api.StoragesGetParams, error) {
	query := api.StoragesGetParams{}
	if kind := cmd.String(flagType); cmd.IsSet(flagType) {
		if driverOf(st, kind) == nil {
			return query, app.UsageError{
				Err: st.Locale.Errorf("--%s takes one of: %s", flagType, strings.Join(storageTypes, ", ")),
			}
		}
		query.Type = new(api.StoragesGetParamsType(kind))
	}
	if search := strings.Join(cmd.Args().Slice(), " "); search != "" {
		query.Name = &search
	}
	return query, nil
}

// storages are all the storages, by name.
func (o *opened) storages(ctx context.Context) ([]storage, error) {
	return o.findStorages(ctx, api.StoragesGetParams{}, everything())
}

// findStorages reads the storages query asks for, by name.
func (o *opened) findStorages(
	ctx context.Context, query api.StoragesGetParams, opts paging.Options,
) ([]storage, error) {
	query.Order = new(api.StoragesGetParamsOrderName)
	return collect(ctx, opts, func(ctx context.Context, rng string) (paging.Page[storage], error) {
		p := query
		p.Range = &rng
		res, err := o.c.StoragesGetWithResponse(ctx, &p)
		if err != nil {
			return paging.Page[storage]{}, o.failed(err)
		}
		return paging.Page[storage]{
			Items:        paging.Body(res.JSON200, res.JSON206).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	})
}

func storageColumns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("NAME"), loc.Get("TYPE"), loc.Get("DEFAULT"), loc.Get("USED"), loc.Get("WHERE")}
}

func storageRow(st *app.State, s storage) []string {
	def := ""
	if s.IsDefault {
		def = st.Locale.Get("default")
	}
	return []string{s.Name, s.Type, def, blocks.Size(st.Locale, s.UsedBytes), place(s)}
}

// place is where s keeps its files, in short.
func place(s storage) string {
	settings := settingsOf(s)
	text := func(key string) string {
		value, _ := settings[key].(string)
		return value
	}
	switch s.Type {
	case typeLocal:
		return text(keyRootPath)
	case typeS3:
		return strings.TrimSpace(strings.Join([]string{text(keyBucket), text(keyEndpoint)}, " "))
	case typeAzblob:
		return strings.TrimSpace(strings.Join([]string{text(keyContainer), text(keyAccountURL)}, " "))
	default:
		return ""
	}
}

func storageShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        cmdShow,
		Usage:       loc.Get("Show a storage and its settings"),
		ArgsUsage:   loc.Get("<storage>"),
		Description: loc.Get("Its secret key is left out: --reveal shows it."),
		Flags:       []cli.Flag{&cli.BoolFlag{Name: flagReveal, Usage: loc.Get("shows its secret key")}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, s, err := openStorage(ctx, st, cmd)
			if err != nil {
				return err
			}
			if cmd.Bool(flagReveal) {
				if s, err = o.revealed(ctx, *s); err != nil {
					return err
				}
			}
			return st.Printer.Object(s, storageFields(st, *s))
		},
	}, complete.Spec{Args: []complete.Func{completeStorages(st)}})
}

// revealed is s with its secrets.
func (o *opened) revealed(ctx context.Context, s storage) (*storage, error) {
	res, err := o.c.StoragesIdGetWithResponse(ctx, s.Id, &api.StoragesIdGetParams{Sensitive: new(true)})
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON200, nil
}

func storageFields(st *app.State, s storage) []output.Field {
	loc := st.Locale
	row := storageRow(st, s)
	fields := []output.Field{
		{Label: loc.Get("ID"), Value: s.Id.String()},
		{Label: loc.Get("Name"), Value: s.Name},
		{Label: loc.Get("Type"), Value: s.Type},
		{Label: loc.Get("Default"), Value: loc.Get("no")},
		{Label: loc.Get("Used"), Value: row[3]},
	}
	if s.IsDefault {
		fields[3].Value = loc.Get("yes, for the new workspaces")
	}
	d, settings := driverOf(st, s.Type), settingsOf(s)
	if d == nil {
		return fields
	}
	for _, field := range d.fields {
		value := field.shown(settings[field.key])
		if value == "" && !field.secret {
			continue
		}
		if value == "" {
			value = loc.Get("(hidden, or none)")
		}
		fields = append(fields, output.Field{Label: field.title, Value: value})
	}
	return fields
}

// openStorage opens the session, and finds the storage of the only
// argument.
func openStorage(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *storage, error) {
	args, err := st.Args(ctx, cmd, storageField(st))
	if err != nil {
		return nil, nil, err
	}
	if len(args) != 1 || args[0] == "" {
		return nil, nil, wrongArgs(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return nil, nil, err
	}
	s, err := o.storage(ctx, args[0])
	return o, s, err
}

func storageField(st *app.State) app.Field {
	return app.Field{Title: st.Locale.Get("Storage"), Required: true, Complete: named(completeStorages(st))}
}

func storageCreateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdCreate,
		Aliases:   []string{cmdAdd},
		Usage:     loc.Get("Create a storage"),
		ArgsUsage: loc.Get("<local|s3|azblob> <name>"),
		Description: loc.Get(
			"The server checks it first, by writing and deleting a file there. The first storage of an instance is the default one. A secret key is asked for, or read with --stdin or in --file, never given as an argument. Without an argument in the interactive mode, a form.",
		),
		Flags: append(storageFlags(st), &cli.BoolFlag{
			Name: flagDefault, Usage: loc.Get("makes it the default one, for the new workspaces"),
		}),
		Action: func(ctx context.Context, cmd *cli.Command) error { return createStorage(ctx, st, cmd) },
	}, complete.Spec{Args: []complete.Func{complete.Words(storageTypes...)}, Flags: storageFlagValues()})
}

// newStorage is the storage the arguments of cmd name; without any, an
// empty one, for a form.
func newStorage(st *app.State, cmd *cli.Command, form bool) (*draftStorage, error) {
	args := cmd.Args().Slice()
	if len(args) == 0 && form {
		return &draftStorage{}, nil
	}
	if len(args) != 2 {
		return nil, wrongArgs(st, cmd)
	}
	d := &draftStorage{driver: driverOf(st, args[0]), name: strings.TrimSpace(args[1])}
	if d.driver == nil {
		return nil, wrongType(st, args[0])
	}
	if d.name == "" {
		return nil, wrongArgs(st, cmd)
	}
	return d, nil
}

// createStorage creates the storage the arguments of cmd, or a form, describe.
func createStorage(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	env, views := st.Printer.Views()
	d, err := newStorage(st, cmd, views)
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	if d.driver == nil {
		err = o.askNewStorage(ctx, env, d)
	} else {
		d.settings, err = o.storageSettings(ctx, cmd, d.driver, nil)
	}
	if err != nil {
		return err
	}
	s, err := o.postStorage(ctx, *d)
	if err != nil {
		return err
	}
	if cmd.Bool(flagDefault) && !s.IsDefault {
		if _, _, err = o.makeDefault(ctx, *s); err != nil {
			return errors.Join(st.Printer.Message(s, loc.Get("storage %s created", s.Name)), err)
		}
		s.IsDefault = true
	}
	return st.Printer.Message(s, storageCreated(st, *s))
}

func storageCreated(st *app.State, s storage) string {
	if s.IsDefault {
		return st.Locale.Get("storage %s created: the new workspaces use it", s.Name)
	}
	return st.Locale.Get("storage %s created", s.Name)
}

func (o *opened) postStorage(ctx context.Context, d draftStorage) (*storage, error) {
	data, err := json.Marshal(map[string]any{keyName: d.name, keySettings: d.settings})
	if err != nil {
		return nil, o.st.Locale.Errorf("can't write the request: %v", err)
	}
	made, err := d.driver.post(ctx, o.c, data)
	if err != nil {
		return nil, o.failed(err)
	}
	return made, nil
}

func storageValidateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "validate",
		Usage:     loc.Get("Check that the server can write in a storage, or in one to create"),
		ArgsUsage: loc.Get("<storage|local|s3|azblob>"),
		Description: loc.Get(
			"The server writes and deletes a file there, and changes nothing else. With a type and settings, as create takes them, it checks a storage before it is created; with the flags of update, a change before it is made.",
		),
		Flags:  storageFlags(st),
		Action: func(ctx context.Context, cmd *cli.Command) error { return validateStorage(ctx, st, cmd) },
	}, complete.Spec{
		Args:  []complete.Func{complete.Union(completeStorages(st), complete.Words(storageTypes...))},
		Flags: storageFlagValues(),
	})
}

// validateStorage checks the storage cmd names, or the one it describes.
func validateStorage(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	args, err := st.Args(ctx, cmd, storageField(st))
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
	var s *storage
	d := driverOf(st, args[0])
	if d == nil || !slices.ContainsFunc(cmd.Flags, func(f cli.Flag) bool { return cmd.IsSet(f.Names()[0]) }) {
		if s, err = o.storage(ctx, args[0]); err != nil {
			return err
		}
		if s, err = o.revealed(ctx, *s); err != nil {
			return err
		}
		if d = driverOf(st, s.Type); d == nil {
			return wrongType(st, s.Type)
		}
	}
	settings, err := o.storageSettings(ctx, cmd, d, s)
	if err != nil {
		return err
	}
	if err = o.validate(ctx, d, settings); err != nil {
		return err
	}
	return st.Printer.Message(
		map[string]bool{"valid": true},
		loc.Get("%s works: the server can write there", args[0]),
	)
}

func (o *opened) validate(ctx context.Context, d *driver, settings map[string]any) error {
	if _, err := o.c.StoragesValidatePostWithResponse(ctx, api.StoragesPostValidateInput{
		Type: api.StoragesPostValidateInputType(d.kind), Settings: settings,
	}); err != nil {
		return o.failed(err)
	}
	return nil
}

func storageUpdateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdUpdate,
		Aliases:   []string{aliasEdit},
		Usage:     loc.Get("Rename a storage, or change its settings"),
		ArgsUsage: loc.Get("<storage>"),
		Description: loc.Get(
			"Only what is given changes, its secret key included; an empty value clears an optional setting. Its type can't change. The server checks the new settings before it uses them. Its files aren't moved: they have to be where the new settings say, so bp asks first when it has some. Without a flag in the interactive mode, a form.",
		),
		Flags: append(
			[]cli.Flag{&cli.StringFlag{Name: flagName, Usage: loc.Get("its new `name`")}},
			storageFlags(st)...),
		Action: func(ctx context.Context, cmd *cli.Command) error { return updateStorage(ctx, st, cmd) },
	}, complete.Spec{Args: []complete.Func{completeStorages(st)}, Flags: storageFlagValues()})
}

// updateStorage changes the storage cmd names.
func updateStorage(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	env, views := st.Printer.Views()
	given := slices.ContainsFunc(cmd.Flags, func(f cli.Flag) bool { return cmd.IsSet(f.Names()[0]) })
	if !given && !views {
		return app.UsageError{Err: loc.Errorf("nothing to change: give a flag, or --file")}
	}
	if cmd.IsSet(flagName) && strings.TrimSpace(cmd.String(flagName)) == "" {
		return app.UsageError{Err: loc.Errorf("--%s can't be empty", flagName)}
	}
	o, s, err := openStorage(ctx, st, cmd)
	if err != nil {
		return err
	}
	if s, err = o.revealed(ctx, *s); err != nil {
		return err
	}
	d := &draftStorage{driver: driverOf(st, s.Type), name: s.Name}
	if d.driver == nil {
		return wrongType(st, s.Type)
	}
	if given {
		if cmd.IsSet(flagName) {
			d.name = strings.TrimSpace(cmd.String(flagName))
		}
		d.settings, err = o.storageSettings(ctx, cmd, d.driver, s)
	} else {
		err = o.askStorage(ctx, env, d, settingsOf(*s))
	}
	if err != nil {
		return err
	}
	now, err := o.patchStorage(ctx, *s, *d, func(question string) error { return st.Confirm(ctx, question) })
	if err != nil {
		return err
	}
	if now == nil {
		// Never s itself, which has its secrets.
		return st.Printer.Message(nil, loc.Get("nothing changed"))
	}
	return st.Printer.Message(now, loc.Get("%s changed", now.Name))
}

// patchStorage changes what differs in d from s, read with its secrets;
// nil when nothing does.
func (o *opened) patchStorage(
	ctx context.Context, s storage, d draftStorage, confirm func(question string) error,
) (*storage, error) {
	in := api.StoragesPatchInput{}
	if d.name != s.Name {
		in.Name = &d.name
	}
	if !d.driver.same(settingsOf(s), d.settings) {
		in.Settings = &d.settings
		if s.UsedBytes > 0 {
			if err := confirm(o.st.Locale.Get(
				"Change the settings of %s? Its files (%s) aren't moved: they have to be there already.",
				s.Name, blocks.Size(o.st.Locale, s.UsedBytes),
			)); err != nil {
				return nil, err
			}
		}
	}
	if in.Name == nil && in.Settings == nil {
		return nil, nil //nolint:nilnil // Nothing changed, and nothing failed.
	}
	res, err := o.c.StoragesIdPatchWithResponse(ctx, s.Id, in)
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON200, nil
}

func storageDefaultCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        "default",
		Usage:       loc.Get("Make a storage the default one, for the new workspaces"),
		ArgsUsage:   loc.Get("<storage>"),
		Description: loc.Get("The workspaces that have a storage keep it."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, s, err := openStorage(ctx, st, cmd)
			if err != nil {
				return err
			}
			now, said, err := o.makeDefault(ctx, *s)
			if err != nil {
				return err
			}
			return st.Printer.Message(now, said)
		},
	}, complete.Spec{Args: []complete.Func{completeStorages(st)}})
}

func (o *opened) makeDefault(ctx context.Context, s storage) (any, string, error) {
	if !s.IsDefault {
		if _, err := o.c.StoragesIdDefaultPutWithResponse(ctx, s.Id); err != nil {
			return nil, "", o.failed(err)
		}
	}
	s.IsDefault = true
	return s, o.st.Locale.Get("%s is the default storage: the new workspaces use it", s.Name), nil
}

func storageDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        cmdDelete,
		Aliases:     []string{aliasDelete},
		Usage:       loc.Get("Delete storages no workspace uses"),
		ArgsUsage:   loc.Get("<storage>..."),
		Description: loc.Get("The instance forgets them; nothing is deleted where they keep files."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, storageField(st))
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
			list := make([]storage, len(args))
			for i, ref := range args {
				s, errFind := o.storage(ctx, ref)
				if errFind != nil {
					return errFind
				}
				list[i] = *s
			}
			if err = st.Confirm(ctx, o.deleteStorageQuestion(list...)); err != nil {
				return err
			}
			return app.Each(ctx, st, list, o.deleteStorage)
		},
	}, complete.Spec{Rest: completeStorages(st)})
}

func (o *opened) deleteStorageQuestion(list ...storage) string {
	loc := o.st.Locale
	names := make([]string, len(list))
	def := false
	for i, s := range list {
		names[i] = s.Name
		def = def || s.IsDefault
	}
	if def {
		return loc.Get("Delete %s? The new workspaces will have no storage until another is the default one.",
			strings.Join(names, ", "))
	}
	return loc.Get("Delete %s?", strings.Join(names, ", "))
}

func (o *opened) deleteStorage(ctx context.Context, s storage) (any, string, error) {
	if _, err := o.c.StoragesIdDeleteWithResponse(ctx, s.Id); err != nil {
		return nil, "", o.failed(err)
	}
	return s, o.st.Locale.Get("storage %s deleted", s.Name), nil
}

// storagesView opens the interactive list of storages, read again with
// list after a change.
func (o *opened) storagesView(
	ctx context.Context, env tui.Env, found []storage, list func(ctx context.Context) ([]storage, error),
) error {
	loc := o.st.Locale
	known := func(s storage) bool { return driverOf(o.st, s.Type) != nil }
	return tui.Records[storage]{ //nolint:wrapcheck // The view's own error.
		Title: loc.Get("Storages"), Columns: storageColumns(o.st), List: list,
		Row: func(s storage) []string { return storageRow(o.st, s) },
		Open: func(s storage) tea.Cmd {
			return o.st.Printer.OpenMarkdown(ctx, env, s.Name, func(context.Context) (string, error) {
				return output.FieldsMarkdown(storageFields(o.st, s)), nil
			}, nil, nil)
		},
		Actions: []tui.RecordAction[storage]{
			{Key: "n", Help: loc.Get("new"), Always: true, Run: o.createStorageIn},
			{Key: "e", Help: loc.Get("edit"), Enabled: known, Run: o.editStorageIn},
			{Key: "v", Help: loc.Get("check"), Enabled: known, Run: o.validateIn},
			{
				Key: "t", Help: loc.Get("make default"), Enabled: func(s storage) bool { return !s.IsDefault },
				Run: func(ctx context.Context, _ tui.Env, s storage) (string, error) {
					_, status, err := o.makeDefault(ctx, s)
					return status, err
				},
			},
			{
				Key: "d", Help: loc.Get("delete"),
				Run: func(ctx context.Context, env tui.Env, s storage) (string, error) {
					if err := o.st.ConfirmIn(ctx, env, o.deleteStorageQuestion(s)); err != nil {
						return "", err //nolint:wrapcheck // An aborted form, as is.
					}
					_, status, err := o.deleteStorage(ctx, s)
					return status, err
				},
			},
		},
	}.Show(ctx, env, found)
}

func (o *opened) createStorageIn(ctx context.Context, env tui.Env, _ storage) (string, error) {
	d := &draftStorage{}
	if err := o.askNewStorage(ctx, env, d); err != nil {
		return "", err
	}
	s, err := o.postStorage(ctx, *d)
	if err != nil {
		return "", err
	}
	return storageCreated(o.st, *s), nil
}

func (o *opened) editStorageIn(ctx context.Context, env tui.Env, s storage) (string, error) {
	now, err := o.revealed(ctx, s)
	if err != nil {
		return "", err
	}
	d := &draftStorage{driver: driverOf(o.st, s.Type), name: s.Name}
	if err = o.askStorage(ctx, env, d, settingsOf(*now)); err != nil {
		return "", err
	}
	changed, err := o.patchStorage(ctx, *now, *d,
		func(question string) error { return o.st.ConfirmIn(ctx, env, question) })
	if err != nil {
		return "", err
	}
	if changed == nil {
		return "", tui.ErrAborted
	}
	return o.st.Locale.Get("%s changed", changed.Name), nil
}

func (o *opened) validateIn(ctx context.Context, _ tui.Env, s storage) (string, error) {
	now, err := o.revealed(ctx, s)
	if err != nil {
		return "", err
	}
	if err = o.validate(ctx, driverOf(o.st, s.Type), settingsOf(*now)); err != nil {
		return "", err
	}
	return o.st.Locale.Get("%s works: the server can write there", s.Name), nil
}

// storageOrNone completes the names of the storages for a form, after no
// storage at all.
func storageOrNone(st *app.State) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		values, err := named(completeStorages(st))(ctx, cmd)
		none := complete.Value{Value: noStorage, Description: st.Locale.Get("(none)")}
		return append([]complete.Value{none}, values...), err
	}
}

// completeStorages completes the names of the storages.
func completeStorages(st *app.State) complete.Func {
	return cached(st, func(*cli.Command) string { return "admin storages" },
		func(ctx context.Context, o *opened, _ *cli.Command) ([]complete.Value, error) {
			list, err := o.storages(ctx)
			values := make([]complete.Value, len(list))
			for i, s := range list {
				values[i] = refs.Named(s.Id, s.Name, s.Type)
			}
			return values, err
		})
}
