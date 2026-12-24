package admin

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagName        = "name"
	flagSlug        = "slug"
	flagDescription = "description"
	flagPlan        = "plan"
	flagStorage     = "storage"
	flagNoStorage   = "no-storage"
	flagState       = "state"
	flagOwner       = "owner"

	// none is the value of --plan that takes the plan away.
	none = "none"

	stateActive   = "active"
	stateReadOnly = "read-only"
	stateLocked   = "locked"
)

// states are the values of --state, and the server's.
var states = map[string]api.WorkspacesPatchIDInputState{
	stateActive:   api.WorkspacesPatchIDInputStateActive,
	stateReadOnly: api.WorkspacesPatchIDInputStateReadOnly,
	stateLocked:   api.WorkspacesPatchIDInputStateLocked,
}

// noStorage is the answer of the form of bp admin workspaces create that
// stands for --no-storage: an id no storage has.
var noStorage = uuid.Nil.String()

// newWorkspace is a workspace created, for the JSON modes.
type newWorkspace struct {
	workspace

	Owner *person `json:"owner,omitempty"`
}

// draft is a workspace to create.
type draft struct {
	in    api.WorkspacesPostInput
	owner *person
	names fullName
}

func workspaceCreateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdCreate,
		Aliases:   []string{cmdAdd},
		Usage:     loc.Get("Create a workspace"),
		ArgsUsage: loc.Get("<name>"),
		Description: loc.Get(
			"Nobody is in it at first, not even who creates it: --owner adds a user of the instance as its admin. Without --storage, it gets the default storage of the instance, or the first one made later; a storage can't be changed afterwards. With --no-storage, it has none: it takes no file, emoji nor profile picture until bp adm ws update --storage gives it one, once.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  flagSlug,
				Usage: loc.Get("its `slug`, in its address; made from the name by default"),
			},
			&cli.StringFlag{Name: flagDescription, Usage: loc.Get("its `description`")},
			&cli.StringFlag{Name: flagPlan, Usage: loc.Get("its `plan`; none by default, so no limit")},
			&cli.StringFlag{Name: flagStorage, Usage: loc.Get("the `storage` of its files")},
			&cli.BoolFlag{Name: flagNoStorage, Usage: loc.Get("no storage, even when the instance has a default one")},
			&cli.StringFlag{
				Name: flagLocale,
				Usage: loc.Get(
					"its `language`, such as fr_FR: that of the accounts made when inviting people to it; en_US by default",
				),
			},
			&cli.StringFlag{Name: flagOwner, Usage: loc.Get("the `user` who becomes its admin")},
			&cli.StringFlag{Name: flagFirstName, Usage: loc.Get("the first `name` of --owner there")},
			&cli.StringFlag{Name: flagLastName, Usage: loc.Get("the last `name` of --owner there")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Bool(flagNoStorage) && cmd.IsSet(flagStorage) {
				return app.UsageError{Err: loc.Errorf("give --storage or --no-storage, not both")}
			}
			if err := checkLocale(st, cmd); err != nil {
				return err
			}
			args, err := st.Args(
				ctx,
				cmd,
				app.Field{Title: loc.Get("Name"), Required: true},
				app.Field{Title: loc.Get("Slug (optional, made from the name)"), Flag: flagSlug},
				app.Field{Title: loc.Get("Description (optional)"), Flag: flagDescription},
				app.Field{Title: loc.Get("Plan (optional)"), Flag: flagPlan, Complete: named(completePlans(st))},
				app.Field{
					Title:    loc.Get("Storage (optional)"),
					Flag:     flagStorage,
					Complete: storageOrNone(st),
					None:     loc.Get("(the default one, if any)"),
					Skip:     func(cmd *cli.Command) bool { return cmd.Bool(flagNoStorage) },
				},
				app.Field{
					Title:    loc.Get("Language"),
					Flag:     flagLocale,
					Complete: complete.Words(i18n.Supported()...),
					None:     loc.Get("(the default language)"),
				},
				app.Field{Title: loc.Get("Email of its admin (optional)"), Flag: flagOwner},
			)
			if err != nil {
				return err
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return wrongArgs(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			d, err := o.draft(ctx, cmd, strings.TrimSpace(args[0]))
			if err != nil {
				return err
			}
			return o.create(ctx, d)
		},
	}, complete.Spec{Flags: map[string]complete.Func{
		flagPlan: completePlans(st), flagStorage: completeStorages(st), flagOwner: completeUsers(st),
		flagLocale: complete.Words(i18n.Supported()...),
	}})
}

// draft reads the workspace to create: everything it names is found
// first, so that nothing is left half made.
func (o *opened) draft(ctx context.Context, cmd *cli.Command, name string) (*draft, error) {
	d := &draft{in: api.WorkspacesPostInput{Name: name}}
	if slug := strings.TrimSpace(cmd.String(flagSlug)); slug != "" {
		d.in.Slug = &slug
	}
	if text := strings.TrimSpace(cmd.String(flagDescription)); text != "" {
		d.in.Description = &text
	}
	if locale := cmd.String(flagLocale); locale != "" {
		d.in.Locale = new(api.WorkspacesPostInputLocale(locale))
	}
	if ref := cmd.String(flagPlan); ref != "" && ref != none {
		p, err := o.plan(ctx, ref)
		if err != nil {
			return nil, err
		}
		d.in.Plan = &p.Id
	}
	switch ref := cmd.String(flagStorage); {
	case cmd.Bool(flagNoStorage), ref == noStorage:
		d.in.NoStorage = new(true)
	case ref != "":
		s, err := o.storage(ctx, ref)
		if err != nil {
			return nil, err
		}
		d.in.Storage = &s.Id
	}
	ref := cmd.String(flagOwner)
	if ref == "" {
		if cmd.IsSet(flagFirstName) || cmd.IsSet(flagLastName) {
			return nil, app.UsageError{Err: o.st.Locale.Errorf("--first-name and --last-name go with --owner")}
		}
		return d, nil
	}
	owner, err := o.user(ctx, ref)
	if err != nil {
		return nil, err
	}
	d.owner = owner
	d.names, err = o.namesOf(ctx, *owner, scope{}, givenNames(cmd))
	return d, err
}

// create creates the workspace, then makes its owner a member and an
// admin. The workspace is said even when they couldn't be added.
func (o *opened) create(ctx context.Context, d *draft) error {
	loc := o.st.Locale
	made, err := o.post(ctx, d.in)
	if err != nil {
		return err
	}
	w := *made
	if d.owner == nil {
		return o.st.Printer.Message(newWorkspace{workspace: w}, loc.Get(
			"workspace %[1]s created: %[2]s\nNobody is in it yet: add its first member with bp adm ws members add %[3]s <user>, then bp adm ws admins grant %[3]s <user>",
			w.Name,
			w.Url,
			w.Slug,
		))
	}
	err = o.addMember(ctx, w, *d.owner, d.names)
	if err == nil {
		err = o.setAdmin(ctx, w, *d.owner, true)
	}
	if err != nil {
		return errors.Join(
			o.st.Printer.Message(newWorkspace{workspace: w}, loc.Get("workspace %s created: %s", w.Name, w.Url)),
			err,
		)
	}
	return o.st.Printer.Message(newWorkspace{w, d.owner},
		loc.Get("workspace %s created, with %s as its admin: %s", w.Name, d.owner.Email, w.Url))
}

func (o *opened) post(ctx context.Context, in api.WorkspacesPostInput) (*workspace, error) {
	res, err := o.c.WorkspacesPostWithResponse(ctx, in)
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON201, nil
}

func workspaceUpdateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    cmdUpdate,
		Aliases: []string{aliasEdit},
		Usage: loc.Get(
			"Change a workspace: its name, its address, its language, its plan, what its members may do",
		),
		ArgsUsage: loc.Get("<workspace>"),
		Description: loc.Get(
			"Only what is given changes; an empty description clears it. A new slug changes the address: the links to the old one break. A storage is only given to a workspace that has none, for good. Read-only, the members read and export but change nothing; locked, they can only leave with their data; both ask first (--yes in scripts). Without a flag in the interactive mode, a form has them all.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagName, Usage: loc.Get("its new `name`")},
			&cli.StringFlag{Name: flagSlug, Usage: loc.Get("its new `slug`, in its address")},
			&cli.StringFlag{Name: flagDescription, Usage: loc.Get("its `description`")},
			&cli.StringFlag{Name: flagPlan, Usage: loc.Get("its `plan`, or none")},
			&cli.StringFlag{Name: flagStorage, Usage: loc.Get("the `storage` of its files, when it has none")},
			&cli.StringFlag{
				Name: flagLocale,
				Usage: loc.Get(
					"its `language`, such as fr_FR: that of the accounts made when inviting people to it",
				),
			},
			&cli.StringFlag{
				Name: flagState, Usage: loc.Get("what its members may do: a `state`, active, read-only or locked"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := checkChanges(st, cmd); err != nil {
				return err
			}
			env, views := st.Printer.Views()
			given := slices.ContainsFunc(changeFlags, cmd.IsSet)
			if !given && !views {
				return app.UsageError{Err: loc.Errorf(
					"nothing to change: give --name, --slug, --description, --plan, --storage, --locale or --state",
				)}
			}
			o, w, err := openWorkspace(ctx, st, cmd, new(false))
			if err != nil {
				return err
			}
			if err = o.changeable(*w); err != nil {
				return err
			}
			var in *api.WorkspacesPatchIDInput
			if given {
				in, err = o.changesOf(ctx, cmd)
			} else {
				in, err = o.askChanges(ctx, env, *w)
			}
			if err != nil {
				return err
			}
			if *in == (api.WorkspacesPatchIDInput{}) {
				return st.Printer.Message(w, loc.Get("nothing changed"))
			}
			now, err := o.update(ctx, *w, *in, func(question string) error { return st.Confirm(ctx, question) })
			if err != nil {
				return err
			}
			return st.Printer.Message(now, loc.Get("%s changed", now.Name))
		},
	}, complete.Spec{
		Args: []complete.Func{completeWorkspaces(st, false)},
		Flags: map[string]complete.Func{
			flagPlan:    complete.Union(complete.Words(none), completePlans(st)),
			flagStorage: completeStorages(st),
			flagLocale:  complete.Words(i18n.Supported()...),
			flagState:   complete.Words(stateActive, stateReadOnly, stateLocked),
		},
	})
}

// changeFlags are the flags of bp admin workspaces update.
var changeFlags = []string{flagName, flagSlug, flagDescription, flagPlan, flagStorage, flagLocale, flagState}

// checkChanges refuses the wrong values of the flags: only the description
// can be empty, which clears it.
func checkChanges(st *app.State, cmd *cli.Command) error {
	for _, flag := range changeFlags {
		if flag != flagDescription && cmd.IsSet(flag) && strings.TrimSpace(cmd.String(flag)) == "" {
			return app.UsageError{Err: st.Locale.Errorf("--%s can't be empty", flag)}
		}
	}
	if err := checkLocale(st, cmd); err != nil {
		return err
	}
	if _, ok := states[cmd.String(flagState)]; cmd.IsSet(flagState) && !ok {
		return app.UsageError{Err: st.Locale.Errorf("--%s takes one of: %s", flagState,
			strings.Join(slices.Sorted(maps.Keys(states)), ", "))}
	}
	return nil
}

// changeable refuses the changes of a workspace managed elsewhere, as the
// server would.
func (o *opened) changeable(w workspace) error {
	if !w.Managed {
		return nil
	}
	return exitcode.New(exitcode.Forbidden, o.st.Locale.Errorf(
		"%s is managed outside the instance: it can't be changed, deleted nor restored here", w.Name,
	))
}

// changesOf are the changes the flags of cmd ask for.
func (o *opened) changesOf(ctx context.Context, cmd *cli.Command) (*api.WorkspacesPatchIDInput, error) {
	in := &api.WorkspacesPatchIDInput{}
	for flag, field := range map[string]**string{
		flagName: &in.Name, flagSlug: &in.Slug, flagDescription: &in.Description,
	} {
		if cmd.IsSet(flag) {
			*field = new(strings.TrimSpace(cmd.String(flag)))
		}
	}
	if err := o.setPlan(ctx, in, cmd.String(flagPlan)); err != nil {
		return nil, err
	}
	if ref := cmd.String(flagStorage); ref != "" {
		s, err := o.storage(ctx, ref)
		if err != nil {
			return nil, err
		}
		in.Storage = &s.Id
	}
	if locale := cmd.String(flagLocale); locale != "" {
		in.Locale = new(api.WorkspacesPatchIDInputLocale(locale))
	}
	if state, ok := states[cmd.String(flagState)]; ok {
		in.State = &state
	}
	return in, nil
}

// setPlan sets the plan ref names, none taking it away, in in.
func (o *opened) setPlan(ctx context.Context, in *api.WorkspacesPatchIDInput, ref string) error {
	switch ref {
	case "":
		return nil
	case none:
		in.RemovePlan = new(true)
		return nil
	}
	p, err := o.plan(ctx, ref)
	if err != nil {
		return err
	}
	in.Plan = &p.Id
	return nil
}

// askChanges asks for everything that changes in w, and returns what did.
func (o *opened) askChanges(ctx context.Context, env tui.Env, w workspace) (*api.WorkspacesPatchIDInput, error) {
	loc := o.st.Locale
	w, err := o.withLocale(ctx, w)
	if err != nil {
		return nil, err
	}
	plans, err := o.plans(ctx)
	if err != nil {
		return nil, err
	}
	planID, storageID := none, ""
	if w.Plan != nil {
		planID = w.Plan.String()
	}
	planOptions := []tui.Option[string]{{Label: loc.Get("(none)"), Value: none}}
	for _, p := range plans {
		planOptions = append(planOptions, tui.Option[string]{Label: p.Name, Value: p.Id.String()})
	}
	name, slug, description, state, locale := w.Name, w.Slug, w.Description, w.State, deref(w.Locale)
	fields := []tui.FormField{
		{Title: loc.Get("Name"), Value: &name, Required: true},
		{
			Title: loc.Get(
				"Slug",
			),
			Description: loc.Get("A new one changes the address: the links to the old one break."),
			Value:       &slug,
			Required:    true,
		},
		{Title: loc.Get("Description (optional)"), Value: &description},
		{Title: loc.Get("Plan"), Value: &planID, Options: planOptions},
		{Title: loc.Get("What its members may do"), Value: &state, Options: []tui.Option[string]{
			{Label: loc.Get("everything"), Value: string(api.WorkspacesPatchIDInputStateActive)},
			{
				Label: loc.Get("read and export, but change nothing"),
				Value: string(api.WorkspacesPatchIDInputStateReadOnly),
			},
			{Label: loc.Get("nothing but leave with their data"), Value: string(api.WorkspacesPatchIDInputStateLocked)},
		}},
	}
	if w.Locale != nil {
		fields = append(fields, tui.FormField{Title: loc.Get("Language"), Value: &locale, Options: languages()})
	}
	if w.Storage == nil {
		storages, errStorages := o.storages(ctx)
		if errStorages != nil {
			return nil, errStorages
		}
		options := []tui.Option[string]{{Label: loc.Get("(none)"), Value: ""}}
		for _, s := range storages {
			options = append(options, tui.Option[string]{Label: s.Name, Value: s.Id.String()})
		}
		fields = append(fields, tui.FormField{Title: loc.Get("Storage"), Value: &storageID, Options: options})
	}
	if err = tui.Form(ctx, env, fields); err != nil {
		return nil, err //nolint:wrapcheck // An aborted form, as is.
	}
	return changesFrom(w, answers{name, slug, description, planID, storageID, state, locale}), nil
}

// answers are those of the form of a workspace: its plan by id, or none,
// and its storage by id, or empty.
type answers struct{ name, slug, description, plan, storage, state, locale string }

// changesFrom are the answers that differ from w.
func changesFrom(w workspace, a answers) *api.WorkspacesPatchIDInput {
	in := &api.WorkspacesPatchIDInput{}
	text := func(field **string, answer, was string) {
		if answer = strings.TrimSpace(answer); answer != was {
			*field = &answer
		}
	}
	text(&in.Name, a.name, w.Name)
	text(&in.Slug, a.slug, w.Slug)
	text(&in.Description, a.description, w.Description)
	id, err := uuid.Parse(a.plan)
	switch {
	case err != nil && w.Plan != nil:
		in.RemovePlan = new(true)
	case err == nil && id != deref(w.Plan):
		in.Plan = &id
	}
	if chosen, errStorage := uuid.Parse(a.storage); errStorage == nil {
		in.Storage = &chosen
	}
	if a.locale != deref(w.Locale) {
		in.Locale = new(api.WorkspacesPatchIDInputLocale(a.locale))
	}
	if a.state != w.State {
		in.State = new(api.WorkspacesPatchIDInputState(a.state))
	}
	return in
}

// update makes the changes in to w, once confirm agreed to those that
// lock its members out or can't be undone.
func (o *opened) update(
	ctx context.Context, w workspace, in api.WorkspacesPatchIDInput, confirm func(question string) error,
) (*workspace, error) {
	loc := o.st.Locale
	if in.Storage != nil && w.Storage != nil {
		return nil, exitcode.New(exitcode.Conflict, loc.Errorf("%s already has a storage, which can't change", w.Name))
	}
	var questions []string
	if in.Storage != nil {
		questions = append(questions, loc.Get("Give %s this storage? It can't be changed afterwards.", w.Name))
	}
	if in.State != nil && string(*in.State) != w.State {
		switch *in.State {
		case api.WorkspacesPatchIDInputStateReadOnly:
			questions = append(questions,
				loc.Get("Make %s read-only? Its members can still read and export, but change nothing.", w.Name))
		case api.WorkspacesPatchIDInputStateLocked:
			questions = append(questions,
				loc.Get("Lock %s? Its members can no longer open anything in it, only leave with their data.", w.Name))
		case api.WorkspacesPatchIDInputStateActive:
		}
	}
	for _, question := range questions {
		if err := confirm(question); err != nil {
			return nil, err
		}
	}
	res, err := o.c.WorkspacesIdPatchWithResponse(ctx, w.Id, in)
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON200, nil
}

func workspaceDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return eachWorkspace(st, &cli.Command{
		Name:    cmdDelete,
		Aliases: []string{aliasDelete},
		Usage:   loc.Get("Delete workspaces, which can be restored for a while"),
		Description: loc.Get(
			"Their members lose them at once. The instance keeps them for the days of its setting workspaces.workspaces.purge_days, 30 by default; then everything in them is deleted for good.",
		),
	}, false, (*opened).deleteQuestion, (*opened).delete)
}

func (o *opened) deleteQuestion(ctx context.Context, names string) string {
	days := o.purgeDays(ctx)
	return o.st.Locale.GetN(
		"Delete %s? The members lose access at once. It can be restored for %d day, then everything in it is deleted for good.",
		"Delete %s? The members lose access at once. It can be restored for %d days, then everything in it is deleted for good.",
		days,
		names,
		days,
	)
}

func (o *opened) delete(ctx context.Context, w workspace) (any, string, error) {
	if _, err := o.c.WorkspacesIdDeleteWithResponse(ctx, w.Id); err != nil {
		return nil, "", o.failed(err)
	}
	return w, o.st.Locale.Get("workspace %s deleted: bring it back with bp adm ws restore %s", w.Name, w.Slug), nil
}

func workspaceRestoreCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return eachWorkspace(st, &cli.Command{
		Name:        "restore",
		Usage:       loc.Get("Bring back deleted workspaces"),
		Description: loc.Get("As they were, with their members, data and files. bp adm ws ls --deleted lists them."),
	}, true, nil, (*opened).restore)
}

func (o *opened) restore(ctx context.Context, w workspace) (any, string, error) {
	res, err := o.c.WorkspacesIdRestorePostWithResponse(ctx, w.Id)
	if err != nil {
		return nil, "", o.failed(err)
	}
	return res.JSON200, o.st.Locale.Get("workspace %s is back: %s", w.Name, res.JSON200.Url), nil
}

// eachWorkspace sets the action and the completion of a command that
// takes workspaces, deleted ones or in use: it finds them all, asks the
// question about them, if any, then makes the change to each.
func eachWorkspace(
	st *app.State, cmd *cli.Command, deleted bool, question func(o *opened, ctx context.Context, names string) string,
	do func(o *opened, ctx context.Context, w workspace) (any, string, error),
) *cli.Command {
	cmd.ArgsUsage = st.Locale.Get("<workspace>...")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		field := workspaceField(st)
		field.Complete = completeWorkspaces(st, deleted)
		args, err := st.Args(ctx, cmd, field)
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
		list, names := make([]workspace, len(args)), make([]string, len(args))
		for i, ref := range args {
			w, errFind := o.workspace(ctx, ref, &deleted)
			if errFind != nil {
				return errFind
			}
			if err = o.changeable(*w); err != nil {
				return err
			}
			list[i], names[i] = *w, w.Name
		}
		if question != nil {
			if err = st.Confirm(ctx, question(o, ctx, strings.Join(names, ", "))); err != nil {
				return err
			}
		}
		return app.Each(ctx, st, list, func(ctx context.Context, w workspace) (any, string, error) {
			return do(o, ctx, w)
		})
	}
	return complete.Set(cmd, complete.Spec{Rest: completeWorkspaces(st, deleted)})
}
