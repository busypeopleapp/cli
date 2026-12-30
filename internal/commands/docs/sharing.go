package docs

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
)

// The flags of bp d access set and bp d guests invite.
const (
	flagRestricted = "restricted"
	flagWorkspace  = "workspace"
	flagMember     = "member"
	flagGroup      = "group"
	flagCanApprove = "can-approve"
)

// levelNone takes a principal's access away in bp d access set.
const levelNone = "none"

// The principals of an access entry, as the API names them.
const (
	principalUser             = "user"
	principalGroup            = "group"
	principalProjectMembers   = "project_members"
	principalProjectAdmins    = "project_admins"
	principalChatParticipants = "chat_participants"
	principalWorkspaceMembers = "workspace_members"
	principalWorkspaceAdmins  = "workspace_admins"
)

// accessLevels are the levels of access, the least first.
var accessLevels = []string{"view", "comment", "edit", "manage"}

func accessCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "access",
		Usage: loc.Get("Read and change who may open a page"),
		Description: loc.Get(
			"Each entry gives a level, view, comment, edit or manage, to the workspace's members, a member, a group, or a project's members. A page also gets the access of its folders, unless it is restricted: then only its own entries count.",
		),
		Commands: []*cli.Command{accessGetCommand(st), accessSetCommand(st)},
	}
}

func accessGetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbGet,
		Usage:     loc.Get("Show who may open a page, and how"),
		ArgsUsage: loc.Get("<page>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 1, nil,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
					res, err := o.r.Client().DocumentsDocumentIdAccessGetWithResponse(ctx, page.Id,
						&api.DocumentsDocumentIdAccessGetParams{XBusypeopleWorkspace: o.r.Workspace()})
					if err != nil {
						return st.APIError(o.ws, err)
					}
					return st.Printer.Object(res.JSON200, o.accessFields(ctx, st, res.JSON200))
				})
		},
	}, pageArgs(st))
}

func accessSetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbSet,
		Usage:     loc.Get("Change who may open a page"),
		ArgsUsage: loc.Get("<page>"),
		Description: loc.Get(
			"Changes only the entries given, and keeps the others: --member alice@example.com=edit, --group design=comment, --project mobile=view, --workspace view; none takes an access away. --restricted=false gives the page the access of its folders again.",
		),
		Flags: accessSetFlags(st, loc.Get("only the page's own entries count, not its folders'")),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 1, nil,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
					return o.setAccess(ctx, st, cmd, page)
				})
		},
	}, accessSetCompletion(refs.CompletePages(st)))
}

func ownersCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "owners",
		Usage: loc.Get("Add or remove the owners of a page"),
		Description: loc.Get(
			"An owner manages the page, whatever its access. A member is named by email, name, id or me.",
		),
		Commands: []*cli.Command{ownerCommand(st, true), ownerCommand(st, false)},
	}
}

// ownerCommand is bp d owners add, or rm when add is false.
func ownerCommand(st *app.State, add bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{Name: "add", Usage: loc.Get("Make members owners of a page")}
	if !add {
		cmd.Name, cmd.Aliases, cmd.Usage = "rm", []string{"remove"}, loc.Get("Remove owners of a page")
	}
	cmd.ArgsUsage = loc.Get("<page> <member...>")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		return withPage(ctx, st, cmd, -1,
			func(*opened, *api.DocumentsDocumentDetailsOutput) []app.Field {
				return []app.Field{{Title: loc.Get("Member"), Required: true, Complete: refs.CompleteMembers(st)}}
			},
			func(o *opened, page *api.DocumentsDocumentDetailsOutput, args []string) error {
				if len(args) == 0 {
					return usage(st, cmd)
				}
				for _, ref := range args {
					if err := o.setOwner(ctx, st, page, add, ref); err != nil {
						return err
					}
				}
				return nil
			})
	}
	return complete.Set(cmd, complete.Spec{
		Args: []complete.Func{refs.CompletePages(st)}, Rest: refs.CompleteMembers(st),
	})
}

func guestsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "guests",
		Usage: loc.Get("Invite people outside the workspace to read a page"),
		Description: loc.Get(
			"A guest gets a link by email to read the page, and to approve it with --can-approve. A guest is named by email or id.",
		),
		Commands: []*cli.Command{guestsListCommand(st), guestsInviteCommand(st), guestsRevokeCommand(st)},
	}
}

func guestsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbList,
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the guests of a page"),
		ArgsUsage: loc.Get("<page>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 1, nil,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
					guests, err := o.guests(ctx, st, page.Id)
					if err != nil {
						return err
					}
					w := st.Printer.List(loc.Get("ID"), loc.Get("EMAIL"), loc.Get("NAME"), loc.Get("STATE"),
						loc.Get("APPROVES"), loc.Get("EXPIRES")).Empty(loc.Get("No guest."))
					for _, g := range guests {
						expires := "-"
						if g.ExpiresAt != nil {
							expires = day(loc, *g.ExpiresAt)
						}
						err = w.Add(
							g,
							g.Id.String(),
							g.Email,
							g.Name,
							string(g.State),
							yesNo(st, g.CanApprove),
							expires,
						)
						if err != nil {
							return err
						}
					}
					return w.Close(ctx)
				})
		},
	}, pageArgs(st))
}

func guestsInviteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "invite",
		Usage:     loc.Get("Invite people to read a page, by email"),
		ArgsUsage: loc.Get("<page> <email...>"),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagCanApprove, Usage: loc.Get("they may approve the page, or ask for changes")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, -1,
				func(*opened, *api.DocumentsDocumentDetailsOutput) []app.Field {
					return []app.Field{{Title: loc.Get("Email"), Required: true}}
				},
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, args []string) error {
					if len(args) == 0 {
						return usage(st, cmd)
					}
					in := api.DocumentsPostGuestsInput{Emails: args}
					if cmd.IsSet(flagCanApprove) {
						in.CanApprove = new(cmd.Bool(flagCanApprove))
					}
					res, err := o.r.Client().DocumentsDocumentIdGuestsPostWithResponse(ctx, page.Id,
						&api.DocumentsDocumentIdGuestsPostParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
					if err != nil {
						return st.APIError(o.ws, err)
					}
					return st.Printer.Message(res.JSON201,
						loc.GetN("%d guest invited to %s", "%d guests invited to %s", len(args), len(args), page.Name))
				})
		},
	}, pageArgs(st))
}

func guestsRevokeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "revoke",
		Aliases:   []string{"rm"},
		Usage:     loc.Get("Revoke the invitation of guests of a page"),
		ArgsUsage: loc.Get("<page> <guest...>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, -1,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput) []app.Field {
					return []app.Field{{Title: loc.Get("Guest"), Required: true,
						Complete: func(ctx context.Context, _ *cli.Command) ([]complete.Value, error) {
							return o.guestValues(ctx, st, page.Id)
						}}}
				},
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, args []string) error {
					if len(args) == 0 {
						return usage(st, cmd)
					}
					return o.revokeGuests(ctx, st, page, args)
				})
		},
	}, complete.Spec{Args: []complete.Func{refs.CompletePages(st)}, Rest: completeGuests(st)})
}

func editorsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "editors",
		Usage:     loc.Get("List who has a page open now"),
		ArgsUsage: loc.Get("<page>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 1, nil,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
					res, err := o.r.Client().DocumentsDocumentIdEditorsGetWithResponse(ctx, page.Id,
						&api.DocumentsDocumentIdEditorsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
					if err != nil {
						return st.APIError(o.ws, err)
					}
					editors := res.JSON200.Editors
					names, err := o.r.MemberNames(ctx, nil, editors...)
					if err != nil {
						return err
					}
					w := st.Printer.List(loc.Get("ID"), loc.Get("NAME")).Empty(loc.Get("Nobody has the page open."))
					for _, id := range editors {
						m := refs.Member{ID: id, Name: names[id]}
						if err = w.Add(m, id.String(), names[id]); err != nil {
							return err
						}
					}
					return w.Close(ctx)
				})
		},
	}, pageArgs(st))
}

// setAccess is the action of bp d access set.
func (o *opened) setAccess(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	page *api.DocumentsDocumentDetailsOutput,
) error {
	ws := o.r.Workspace()
	res, err := o.r.Client().DocumentsDocumentIdAccessGetWithResponse(ctx, page.Id,
		&api.DocumentsDocumentIdAccessGetParams{XBusypeopleWorkspace: ws})
	if err != nil {
		return st.APIError(o.ws, err)
	}
	restricted, entries, err := o.mergeAccess(ctx, st, cmd, res.JSON200)
	if err != nil {
		return err
	}
	put, err := o.r.Client().DocumentsDocumentIdAccessPutWithResponse(ctx, page.Id,
		&api.DocumentsDocumentIdAccessPutParams{XBusypeopleWorkspace: ws},
		api.DocumentsPutDocumentAccessInput{Restricted: restricted, Entries: entries})
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return st.Printer.Message(put.JSON200, st.Locale.Get("access of page %s changed", page.Name))
}

// mergeAccess applies the flags of bp d access set or bp fd access set to
// the current access: whether it is restricted, and its own entries, those
// of the principals the flags name replaced (none removing them).
func (o *opened) mergeAccess(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	current *api.DocumentsAccessOutput,
) (bool, []api.DocumentsAccessEntryInput, error) {
	changes, err := o.accessChanges(ctx, st, cmd)
	if err != nil {
		return false, nil, err
	}
	if len(changes) == 0 && !cmd.IsSet(flagRestricted) {
		return false, nil, app.UsageError{Err: st.Locale.Errorf(
			"nothing to change: give --restricted, --workspace, --member, --group or --project",
		)}
	}
	restricted := current.Restricted
	if cmd.IsSet(flagRestricted) {
		restricted = cmd.Bool(flagRestricted)
	}
	entries := make([]api.DocumentsAccessEntryInput, 0, len(current.Entries)+len(changes))
	for _, e := range current.Entries {
		entries = append(entries, api.DocumentsAccessEntryInput{
			Principal:   api.DocumentsAccessEntryInputPrincipal(e.Principal),
			PrincipalId: e.PrincipalId,
			Level:       api.DocumentsAccessEntryInputLevel(e.Level),
		})
	}
	for _, c := range changes {
		entries = slices.DeleteFunc(entries, func(e api.DocumentsAccessEntryInput) bool {
			return e.Principal == c.Principal && samePrincipal(e.PrincipalId, c.PrincipalId)
		})
		if c.Level != levelNone {
			entries = append(entries, c)
		}
	}
	return restricted, entries, nil
}

// accessChanges reads the entries the flags of bp d access set give;
// none as the level takes an access away.
func (o *opened) accessChanges(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
) ([]api.DocumentsAccessEntryInput, error) {
	var changes []api.DocumentsAccessEntryInput
	if cmd.IsSet(flagWorkspace) {
		level, err := accessLevel(st, flagWorkspace, cmd.String(flagWorkspace))
		if err != nil {
			return nil, err
		}
		changes = append(changes, api.DocumentsAccessEntryInput{Principal: principalWorkspaceMembers, Level: level})
	}
	kinds := []struct {
		flag      string
		principal api.DocumentsAccessEntryInputPrincipal
		id        func(ctx context.Context, ref string) (uuid.UUID, error)
	}{
		{flagMember, principalUser, func(ctx context.Context, ref string) (uuid.UUID, error) {
			m, err := o.r.Member(ctx, ref)
			if err != nil {
				return uuid.Nil, err
			}
			return m.ID, nil
		}},
		{flagGroup, principalGroup, func(ctx context.Context, ref string) (uuid.UUID, error) {
			g, err := o.r.Group(ctx, ref)
			if err != nil {
				return uuid.Nil, err
			}
			return g.Id, nil
		}},
		{refs.FlagProject, principalProjectMembers, func(ctx context.Context, ref string) (uuid.UUID, error) {
			p, err := o.r.Project(ctx, ref)
			if err != nil {
				return uuid.Nil, err
			}
			return p.Id, nil
		}},
	}
	for _, k := range kinds {
		for _, value := range cmd.StringSlice(k.flag) {
			entry, err := accessEntry(ctx, st, k.flag, value, k.principal, k.id)
			if err != nil {
				return nil, err
			}
			changes = append(changes, entry)
		}
	}
	return changes, nil
}

// accessEntry reads value, name=level, of the flag of a principal whose
// id names it.
func accessEntry(
	ctx context.Context,
	st *app.State,
	flag, value string,
	principal api.DocumentsAccessEntryInputPrincipal,
	id func(ctx context.Context, ref string) (uuid.UUID, error),
) (api.DocumentsAccessEntryInput, error) {
	ref, levelName, found := strings.Cut(value, "=")
	if !found || ref == "" {
		return api.DocumentsAccessEntryInput{}, app.UsageError{
			Err: st.Locale.Errorf("--%s: expected name=level, not %s", flag, value),
		}
	}
	level, err := accessLevel(st, flag, levelName)
	if err != nil {
		return api.DocumentsAccessEntryInput{}, err
	}
	principalID, err := id(ctx, ref)
	if err != nil {
		return api.DocumentsAccessEntryInput{}, err
	}
	return api.DocumentsAccessEntryInput{Principal: principal, PrincipalId: &principalID, Level: level}, nil
}

// setOwner makes the member ref an owner of page, or no longer one.
func (o *opened) setOwner(
	ctx context.Context,
	st *app.State,
	page *api.DocumentsDocumentDetailsOutput,
	add bool,
	ref string,
) error {
	loc := st.Locale
	m, err := o.r.Member(ctx, ref)
	if err != nil {
		return err
	}
	ws := o.r.Workspace()
	name := cmp.Or(m.Name, m.Email, ref)
	text := loc.Get("%s owns page %s", name, page.Name)
	if add {
		_, err = o.r.Client().DocumentsDocumentIdOwnersUserIdPutWithResponse(ctx, page.Id, m.ID,
			&api.DocumentsDocumentIdOwnersUserIdPutParams{XBusypeopleWorkspace: ws})
	} else {
		text = loc.Get("%s no longer owns page %s", name, page.Name)
		_, err = o.r.Client().DocumentsDocumentIdOwnersUserIdDeleteWithResponse(ctx, page.Id, m.ID,
			&api.DocumentsDocumentIdOwnersUserIdDeleteParams{XBusypeopleWorkspace: ws})
	}
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return st.Printer.Message(m, text)
}

// revokeGuests revokes the invitations of the guests of page named.
func (o *opened) revokeGuests(
	ctx context.Context,
	st *app.State,
	page *api.DocumentsDocumentDetailsOutput,
	names []string,
) error {
	loc := st.Locale
	guests, err := o.guests(ctx, st, page.Id)
	if err != nil {
		return err
	}
	for _, ref := range names {
		g, errPick := refs.Pick(loc, ref, guests,
			func(g api.GuestsrestInvitationOutput) (uuid.UUID, []string) { return g.Id, []string{g.Email} },
			exitcode.New(exitcode.NotFound, loc.Errorf("no guest %s on this page: see bp d guests ls", ref)))
		if errPick != nil {
			return errPick
		}
		_, err = o.r.Client().DocumentsDocumentIdGuestsIdDeleteWithResponse(ctx, page.Id, g.Id,
			&api.DocumentsDocumentIdGuestsIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
		if err != nil {
			return st.APIError(o.ws, err)
		}
		if err = st.Printer.Message(g, loc.Get("invitation of %s revoked", g.Email)); err != nil {
			return err
		}
	}
	return nil
}

// accessFields are the fields of the access of a page: whether it is
// restricted, my access, then each entry, its own first.
func (o *opened) accessFields(ctx context.Context, st *app.State, a *api.DocumentsAccessOutput) []output.Field {
	loc := st.Locale
	fields := []output.Field{
		{Label: loc.Get("Restricted"), Value: yesNo(st, a.Restricted)},
		{Label: loc.Get("My access"), Value: a.Access},
	}
	for _, e := range a.Entries {
		fields = append(fields, output.Field{Label: o.principalName(ctx, st, e), Value: e.Level})
	}
	for _, e := range a.Inherited {
		from := e.Source
		if e.Folder != nil {
			if f, err := o.r.Folder(ctx, e.Folder.String()); err == nil {
				from = refs.PathSeparator + o.r.FolderPath(ctx, f)
			}
		}
		fields = append(fields, output.Field{
			Label: o.principalName(ctx, st, e), Value: loc.Get("%s, from %s", e.Level, from),
		})
	}
	return fields
}

// principalName says who an access entry is for.
func (o *opened) principalName(ctx context.Context, st *app.State, e api.DocumentsAccessEntryOutput) string {
	loc := st.Locale
	id := ""
	if e.PrincipalId != nil {
		id = e.PrincipalId.String()
	}
	switch e.Principal {
	case principalWorkspaceMembers:
		return loc.Get("Workspace members")
	case principalWorkspaceAdmins:
		return loc.Get("Workspace admins")
	case principalUser:
		if e.PrincipalId != nil {
			names, _ := o.r.MemberNames(ctx, nil, *e.PrincipalId)
			return cmp.Or(names[*e.PrincipalId], id)
		}
	case principalGroup:
		if g, err := o.r.Group(ctx, id); err == nil {
			return loc.Get("Group %s", g.Name)
		}
		return loc.Get("Group %s", id)
	case principalProjectMembers:
		return loc.Get("Members of %s", o.projectName(ctx, id))
	case principalProjectAdmins:
		return loc.Get("Admins of %s", o.projectName(ctx, id))
	case principalChatParticipants:
		return loc.Get("Participants of chat %s", id)
	}
	return strings.TrimSpace(e.Principal + " " + id)
}

// projectName is the slug of the project id, the id when unknown.
func (o *opened) projectName(ctx context.Context, id string) string {
	if p, err := o.r.Project(ctx, id); err == nil {
		return p.Slug
	}
	return id
}

// guests lists the guests of the page id.
func (o *opened) guests(ctx context.Context, st *app.State, id uuid.UUID) ([]api.GuestsrestInvitationOutput, error) {
	res, err := o.r.Client().DocumentsDocumentIdGuestsGetWithResponse(ctx, id,
		&api.DocumentsDocumentIdGuestsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	return res.JSON200.List, nil
}

// guestValues are the guests of the page id, by email.
func (o *opened) guestValues(ctx context.Context, st *app.State, id uuid.UUID) ([]complete.Value, error) {
	guests, err := o.guests(ctx, st, id)
	if err != nil {
		return nil, err
	}
	values := make([]complete.Value, 0, len(guests))
	for _, g := range guests {
		values = append(values, complete.Value{Value: g.Email, Description: string(g.State)})
	}
	return values, nil
}

// completeGuests completes the guests of the page of the first argument.
func completeGuests(st *app.State) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		o, err := open(ctx, st)
		if err != nil {
			return nil, err
		}
		page, err := o.r.Page(ctx, cmd.Args().First())
		if err != nil {
			return nil, err
		}
		return o.guestValues(ctx, st, page.Id)
	}
}

// accessSetFlags are the flags of bp d access set and bp fd access set;
// restricted is the usage of --restricted.
func accessSetFlags(st *app.State, restricted string) []cli.Flag {
	loc := st.Locale
	level := loc.Get("view, comment, edit, manage, or none to take it away")
	return []cli.Flag{
		&cli.BoolFlag{Name: flagRestricted, Usage: restricted},
		&cli.StringFlag{Name: flagWorkspace, Usage: loc.Get("the `level` of the workspace's members: %s", level)},
		&cli.StringSliceFlag{Name: flagMember, Usage: loc.Get("a member's access: `member=level` (repeat it)")},
		&cli.StringSliceFlag{Name: flagGroup, Usage: loc.Get("a group's access: `group=level` (repeat it)")},
		&cli.StringSliceFlag{
			Name: refs.FlagProject, Aliases: []string{"p"},
			Usage: loc.Get("the access of a project's members: `project=level` (repeat it)"),
		},
	}
}

// accessSetCompletion completes bp d access set or bp fd access set, whose
// argument completes with arg.
func accessSetCompletion(arg complete.Func) complete.Spec {
	return complete.Spec{Args: []complete.Func{arg}, Flags: map[string]complete.Func{
		flagWorkspace: complete.Words(append(slices.Clone(accessLevels), levelNone)...),
	}}
}

// accessLevel checks the level of a flag of bp d access set.
func accessLevel(st *app.State, flag, level string) (api.DocumentsAccessEntryInputLevel, error) {
	level = strings.ToLower(strings.TrimSpace(level))
	if level != levelNone && !slices.Contains(accessLevels, level) {
		return "", app.UsageError{Err: st.Locale.Errorf(
			"--%s: %s is no level: view, comment, edit, manage or none", flag, level)}
	}
	return api.DocumentsAccessEntryInputLevel(level), nil
}

// samePrincipal tells whether two principal ids are the same, none
// included.
func samePrincipal(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func yesNo(st *app.State, b bool) string {
	if b {
		return st.Locale.Get("yes")
	}
	return st.Locale.Get("no")
}
