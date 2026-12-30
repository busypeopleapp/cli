package docs

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// The flags of bp d properties set, link, read-first and approvals.
const (
	flagStatus      = "status"
	flagReviewDate  = "review-date"
	flagAddReviewer = "add-reviewer"
	flagRmReviewer  = "rm-reviewer"
	flagAddLabel    = "add-label"
	flagRmLabel     = "rm-label"
	flagTask        = "task"
	flagAll         = "all"
	flagNote        = "note"
)

// pageStatuses are the statuses of a page, as --status takes them.
var pageStatuses = []string{"draft", "in_progress", "in_review", "published", "archived"}

func propertiesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "properties",
		Aliases: []string{"props"},
		Usage:   loc.Get("Read and change the status, review and labels of a page"),
		Commands: []*cli.Command{
			propertiesGetCommand(st),
			propertiesSetCommand(st),
		},
	}
}

func propertiesGetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbGet,
		Usage:     loc.Get("Show the status, review date, reviewers and labels of a page"),
		ArgsUsage: loc.Get("<page>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 1, nil,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
					p, err := o.properties(ctx, st, page.Id)
					if err != nil {
						return err
					}
					return st.Printer.Object(p, o.propertyFields(ctx, st, p))
				})
		},
	}, pageArgs(st))
}

func propertiesSetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbSet,
		Usage:     loc.Get("Change the status, review date, reviewers or labels of a page"),
		ArgsUsage: loc.Get("<page>"),
		Description: loc.Get(
			"Changes only what the flags give. A label is category::value, from bp d labels ls; none clears the status or the review date.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagStatus, Usage: loc.Get(
				"the `status`: draft, in_progress, in_review, published, archived or none")},
			&cli.StringFlag{Name: flagReviewDate, Usage: loc.Get("the `day` to review it by, YYYY-MM-DD, or none")},
			&cli.StringSliceFlag{Name: flagAddReviewer, Usage: loc.Get("adds this `member` as a reviewer (repeat it)")},
			&cli.StringSliceFlag{
				Name:  flagRmReviewer,
				Usage: loc.Get("removes this `member` from the reviewers (repeat it)"),
			},
			&cli.StringSliceFlag{Name: flagAddLabel, Usage: loc.Get("adds this `label` (repeat it)")},
			&cli.StringSliceFlag{Name: flagRmLabel, Usage: loc.Get("removes this `label` (repeat it)")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 1, nil,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
					return o.setProperties(ctx, st, cmd, page)
				})
		},
	}, complete.Spec{Args: []complete.Func{refs.CompletePages(st)}, Flags: map[string]complete.Func{
		flagStatus:      complete.Words(append(slices.Clone(pageStatuses), levelNone)...),
		flagAddReviewer: refs.CompleteMembers(st),
		flagRmReviewer:  refs.CompleteMembers(st),
		flagAddLabel:    completePageLabels(st),
		flagRmLabel:     completePageLabels(st),
	}})
}

// linkCommand is bp d link, or unlink when link is false.
func linkCommand(st *app.State, link bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{
		Name:  "link",
		Usage: loc.Get("Link a page to projects and tasks"),
		Description: loc.Get(
			"A linked page shows in the project's pages, or in the task's (bp t pages). bp d move --link files a page in one more folder.",
		),
	}
	if !link {
		cmd.Name, cmd.Usage, cmd.Description = "unlink", loc.Get("Unlink a page from projects and tasks"), ""
	}
	cmd.ArgsUsage = loc.Get("<page>")
	cmd.Flags = []cli.Flag{
		&cli.StringSliceFlag{
			Name: refs.FlagProject, Aliases: []string{"p"}, Usage: loc.Get("a `project`, by slug or id (repeat it)"),
		},
		&cli.StringSliceFlag{
			Name:    flagTask,
			Aliases: []string{"t"},
			Usage:   loc.Get("a `task`, such as #124 (repeat it)"),
		},
	}
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		return withPage(ctx, st, cmd, 1, nil,
			func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
				projects, tasks := cmd.StringSlice(refs.FlagProject), cmd.StringSlice(flagTask)
				if len(projects)+len(tasks) == 0 {
					return app.UsageError{Err: loc.Errorf("give --project or --task")}
				}
				return o.link(ctx, st, page, link, projects, tasks)
			})
	}
	return complete.Set(
		cmd,
		complete.Spec{Args: []complete.Func{refs.CompletePages(st)}, Flags: map[string]complete.Func{
			refs.FlagProject: refs.CompleteProjects(st),
			flagTask:         refs.CompleteTasks(st),
		}},
	)
}

func backlinksCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "backlinks",
		Usage:     loc.Get("List the pages that link to a page"),
		ArgsUsage: loc.Get("<page>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 1, nil,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
					var docs []api.DocumentsDocumentOutput
					err := paging.Fetch(ctx, paging.Options{All: true},
						func(ctx context.Context, rng string) (paging.Page[api.DocumentsDocumentOutput], error) {
							res, errList := o.r.Client().DocumentsDocumentIdBacklinksGetWithResponse(ctx, page.Id,
								&api.DocumentsDocumentIdBacklinksGetParams{
									XBusypeopleWorkspace: o.r.Workspace(),
									Range:                &rng,
								})
							if errList != nil {
								return paging.Page[api.DocumentsDocumentOutput]{}, errList
							}
							return paging.Page[api.DocumentsDocumentOutput]{
								Items:        paging.Body(res.JSON200, res.JSON206).List,
								ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
							}, nil
						},
						func(d api.DocumentsDocumentOutput) error {
							docs = append(docs, d)
							return nil
						})
					if err != nil {
						return st.APIError(o.ws, err)
					}
					return o.documents(ctx, st, loc.Get("Pages linking to %s", page.Name),
						loc.Get("No page links to it."), docs)
				})
		},
	}, pageArgs(st))
}

func readFirstListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    verbList,
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the pages to read first, in their order"),
		Flags: append(
			scopeFlags(st),
			&cli.BoolFlag{
				Name:  flagAll,
				Usage: loc.Get("every pinned page, those I can't open too (workspace admins)"),
			},
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			s, err := o.scopeOf(ctx, st, cmd)
			if err != nil {
				return err
			}
			pinned, err := o.pinned(ctx, s, cmd.Bool(flagAll))
			if err != nil {
				return st.APIError(o.ws, err)
			}
			rows := make([][]string, len(pinned))
			raw := make([]any, len(pinned))
			pages := make([]listedPage, len(pinned))
			for i, d := range pinned {
				rows[i] = []string{strconv.Itoa(i + 1), d.Id.String(), d.Name, day(loc, d.UpdatedAt)}
				raw[i] = d
				pages[i] = listedPage{id: d.Id, name: d.Name}
			}
			return o.list(ctx, st, loc.Get("Read first"), loc.Get("No page to read first."),
				[]string{"#", loc.Get("ID"), loc.Get("NAME"), loc.Get("UPDATED")}, rows, raw, pages)
		},
	}, scopeCompletion(st))
}

// readFirstPinCommand is bp d read-first pin, or unpin when pin is false.
func readFirstPinCommand(st *app.State, pin bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{Name: "pin", Usage: loc.Get("Add pages to read first, at the end of the list")}
	if !pin {
		cmd.Name, cmd.Usage = "unpin", loc.Get("Take pages out of the pages to read first")
	}
	cmd.ArgsUsage = loc.Get("<page...>")
	cmd.Flags = scopeFlags(st)
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		o, err := open(ctx, st)
		if err != nil {
			return err
		}
		s, err := o.scopeOf(ctx, st, cmd)
		if err != nil {
			return err
		}
		return eachPage(ctx, st, cmd, func(o *opened, page *api.DocumentsDocumentDetailsOutput) error {
			change := o.unpin
			if pin {
				change = o.pin
			}
			if errPin := change(ctx, s, page.Id); errPin != nil {
				return st.APIError(o.ws, errPin)
			}
			if pin {
				return st.Printer.Message(page, loc.Get("page %s pinned to read first in %s", page.Name, s.name))
			}
			return st.Printer.Message(page, loc.Get("page %s unpinned from %s", page.Name, s.name))
		})
	}
	spec := scopeCompletion(st)
	spec.Rest = refs.CompletePages(st)
	return complete.Set(cmd, spec)
}

func readFirstOrderCommand(st *app.State) *cli.Command {
	loc := st.Locale
	spec := scopeCompletion(st)
	spec.Rest = refs.CompletePages(st)
	return complete.Set(&cli.Command{
		Name:      "order",
		Usage:     loc.Get("Order the pages to read first"),
		ArgsUsage: loc.Get("<page...>"),
		Description: loc.Get(
			"The pages given come first, in this order; the other pinned pages keep their order after them.",
		),
		Flags: scopeFlags(st),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() == 0 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			s, err := o.scopeOf(ctx, st, cmd)
			if err != nil {
				return err
			}
			ids := make([]uuid.UUID, 0, cmd.Args().Len())
			for _, ref := range cmd.Args().Slice() {
				page, errPage := o.r.Page(ctx, ref)
				if errPage != nil {
					return errPage
				}
				ids = append(ids, page.Id)
			}
			if err = o.order(ctx, s, ids); err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(ids, loc.Get("pages to read first in %s ordered", s.name))
		},
	}, spec)
}

func approvalsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "approvals",
		Usage: loc.Get("Approve a version of a page, or ask for changes"),
		Description: loc.Get(
			"Decisions are on a version of the page: the latest one unless --version. Members and guests with --can-approve decide.",
		),
		Commands: []*cli.Command{
			approvalsListCommand(st),
			decideCommand(st, api.DocumentsPutApprovalInputDecisionApproved),
			decideCommand(st, api.DocumentsPutApprovalInputDecisionChangesRequested),
		},
	}
}

func approvalsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbList,
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the decisions on a version of a page"),
		ArgsUsage: loc.Get("<page>"),
		Flags: []cli.Flag{&cli.Int64Flag{
			Name: flagVersion, Aliases: []string{"V"}, Usage: loc.Get("the version `number`, the latest by default"),
		}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 1, nil,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
					params := &api.DocumentsDocumentIdApprovalsGetParams{XBusypeopleWorkspace: o.r.Workspace()}
					if cmd.IsSet(flagVersion) {
						params.Version = new(int32(cmd.Int64(flagVersion)))
					}
					res, err := o.r.Client().DocumentsDocumentIdApprovalsGetWithResponse(ctx, page.Id, params)
					if err != nil {
						return st.APIError(o.ws, err)
					}
					var ids []uuid.UUID
					for _, a := range res.JSON200.List {
						if a.User != nil {
							ids = append(ids, *a.User)
						}
					}
					names, _ := o.r.MemberNames(ctx, nil, ids...)
					w := st.Printer.List(loc.Get("VERSION"), loc.Get("WHO"), loc.Get("DECISION"), loc.Get("NOTE"),
						loc.Get("DATE")).Empty(loc.Get("No decision on this version."))
					for _, a := range res.JSON200.List {
						err = w.Add(a, strconv.Itoa(int(a.Version)), approver(a, names), a.Decision, deref(a.Note),
							day(loc, a.CreatedAt))
						if err != nil {
							return err
						}
					}
					return w.Close(ctx)
				})
		},
	}, pageArgs(st))
}

// decideCommand is bp d approvals approve or request-changes.
func decideCommand(st *app.State, decision api.DocumentsPutApprovalInputDecision) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{Name: "approve", Usage: loc.Get("Approve a version of a page")}
	if decision == api.DocumentsPutApprovalInputDecisionChangesRequested {
		cmd.Name, cmd.Usage = "request-changes", loc.Get("Ask for changes to a version of a page")
	}
	cmd.ArgsUsage = loc.Get("<page>")
	cmd.Flags = []cli.Flag{
		&cli.Int64Flag{
			Name: flagVersion, Aliases: []string{"V"}, Usage: loc.Get("the version `number`, the latest by default"),
		},
		&cli.StringFlag{Name: flagNote, Aliases: []string{"n"}, Usage: loc.Get("a `note` with the decision")},
	}
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		return withPage(ctx, st, cmd, 1, nil,
			func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
				var args []string
				if cmd.IsSet(flagVersion) {
					args = []string{strconv.FormatInt(cmd.Int64(flagVersion), 10)}
				}
				v, err := o.version(ctx, st, page, args)
				if err != nil {
					return err
				}
				in := api.DocumentsPutApprovalInput{Version: int32(v.Version), Decision: decision}
				if cmd.IsSet(flagNote) {
					in.Note = new(cmd.String(flagNote))
				}
				res, err := o.r.Client().DocumentsDocumentIdApprovalsPutWithResponse(ctx, page.Id,
					&api.DocumentsDocumentIdApprovalsPutParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
				if err != nil {
					return st.APIError(o.ws, err)
				}
				if decision == api.DocumentsPutApprovalInputDecisionApproved {
					return st.Printer.Message(res.JSON200, loc.Get("version %d of %s approved", v.Version, page.Name))
				}
				return st.Printer.Message(res.JSON200,
					loc.Get("changes asked for version %d of %s", v.Version, page.Name))
			})
	}
	return complete.Set(cmd, pageArgs(st))
}

// readFirstScope is the list of pages to read first that the flags of a
// read-first command name: the workspace's, or a group's or a project's
// when its id is set.
type readFirstScope struct {
	// name is the scope in messages: the workspace's host, a group, a
	// project.
	name    string
	group   *uuid.UUID
	project *uuid.UUID
}

// scopeOf returns the list of pages to read first of --group, --project,
// or the workspace's.
func (o *opened) scopeOf(ctx context.Context, st *app.State, cmd *cli.Command) (*readFirstScope, error) {
	if cmd.IsSet(flagGroup) && cmd.IsSet(refs.FlagProject) {
		return nil, app.UsageError{Err: st.Locale.Errorf("give --group or --project, not both")}
	}
	switch {
	case cmd.IsSet(flagGroup):
		g, err := o.r.Group(ctx, cmd.String(flagGroup))
		if err != nil {
			return nil, err
		}
		return &readFirstScope{name: g.Name, group: &g.Id}, nil
	case cmd.IsSet(refs.FlagProject):
		p, err := o.r.Project(ctx, cmd.String(refs.FlagProject))
		if err != nil {
			return nil, err
		}
		return &readFirstScope{name: p.Slug, project: &p.Id}, nil
	}
	return &readFirstScope{name: o.ws.Host}, nil
}

// pinned lists the pages to read first of s, every one with all.
func (o *opened) pinned(ctx context.Context, s *readFirstScope, all bool) ([]api.DocumentsStartHerePageOutput, error) {
	c, ws := o.r.Client(), o.r.Workspace()
	var out *api.DocumentsStartHereOutput
	switch {
	case s.group != nil:
		res, err := c.WorkspacesGroupsGroupIdStartHereGetWithResponse(ctx, *s.group,
			&api.WorkspacesGroupsGroupIdStartHereGetParams{XBusypeopleWorkspace: ws, All: &all})
		if err != nil {
			return nil, err
		}
		out = res.JSON200
	case s.project != nil:
		res, err := c.ProjectsIdStartHereGetWithResponse(ctx, *s.project,
			&api.ProjectsIdStartHereGetParams{XBusypeopleWorkspace: ws, All: &all})
		if err != nil {
			return nil, err
		}
		out = res.JSON200
	default:
		res, err := c.DocumentsStartHereGetWithResponse(ctx,
			&api.DocumentsStartHereGetParams{XBusypeopleWorkspace: ws, All: &all})
		if err != nil {
			return nil, err
		}
		out = res.JSON200
	}
	return out.List, nil
}

// pin adds the page id to the pages to read first of s.
func (o *opened) pin(ctx context.Context, s *readFirstScope, id uuid.UUID) error {
	c, ws := o.r.Client(), o.r.Workspace()
	var err error
	switch {
	case s.group != nil:
		_, err = c.WorkspacesGroupsGroupIdStartHereDocumentIdPutWithResponse(ctx, *s.group, id,
			&api.WorkspacesGroupsGroupIdStartHereDocumentIdPutParams{XBusypeopleWorkspace: ws})
	case s.project != nil:
		_, err = c.ProjectsIdStartHereDocumentIdPutWithResponse(ctx, *s.project, id,
			&api.ProjectsIdStartHereDocumentIdPutParams{XBusypeopleWorkspace: ws})
	default:
		_, err = c.DocumentsDocumentIdStartHerePutWithResponse(ctx, id,
			&api.DocumentsDocumentIdStartHerePutParams{XBusypeopleWorkspace: ws})
	}
	return err
}

// unpin takes the page id out of the pages to read first of s.
func (o *opened) unpin(ctx context.Context, s *readFirstScope, id uuid.UUID) error {
	c, ws := o.r.Client(), o.r.Workspace()
	var err error
	switch {
	case s.group != nil:
		_, err = c.WorkspacesGroupsGroupIdStartHereDocumentIdDeleteWithResponse(ctx, *s.group, id,
			&api.WorkspacesGroupsGroupIdStartHereDocumentIdDeleteParams{XBusypeopleWorkspace: ws})
	case s.project != nil:
		_, err = c.ProjectsIdStartHereDocumentIdDeleteWithResponse(ctx, *s.project, id,
			&api.ProjectsIdStartHereDocumentIdDeleteParams{XBusypeopleWorkspace: ws})
	default:
		_, err = c.DocumentsDocumentIdStartHereDeleteWithResponse(ctx, id,
			&api.DocumentsDocumentIdStartHereDeleteParams{XBusypeopleWorkspace: ws})
	}
	return err
}

// order puts the pages ids first in the pages to read first of s, in
// their order.
func (o *opened) order(ctx context.Context, s *readFirstScope, ids []uuid.UUID) error {
	c, ws := o.r.Client(), o.r.Workspace()
	var err error
	switch {
	case s.group != nil:
		_, err = c.WorkspacesGroupsGroupIdStartHereOrderPutWithResponse(ctx, *s.group,
			&api.WorkspacesGroupsGroupIdStartHereOrderPutParams{XBusypeopleWorkspace: ws},
			api.DocumentsGroupStartHereOrderInput{Ids: ids})
	case s.project != nil:
		_, err = c.ProjectsIdStartHereOrderPutWithResponse(ctx, *s.project,
			&api.ProjectsIdStartHereOrderPutParams{XBusypeopleWorkspace: ws},
			api.DocumentsProjectStartHereOrderInput{Ids: ids})
	default:
		_, err = c.DocumentsStartHereOrderPutWithResponse(ctx,
			&api.DocumentsStartHereOrderPutParams{XBusypeopleWorkspace: ws}, api.DocumentsStartHereOrderInput{Ids: ids})
	}
	return err
}

// scopeFlags are --group and --project of the read-first commands.
func scopeFlags(st *app.State) []cli.Flag {
	loc := st.Locale
	return []cli.Flag{
		&cli.StringFlag{Name: flagGroup, Usage: loc.Get("the pages of this `group` of members")},
		&cli.StringFlag{
			Name: refs.FlagProject, Aliases: []string{"p"}, Usage: loc.Get("the pages of this `project`'s members"),
		},
	}
}

// scopeCompletion completes --group and --project.
func scopeCompletion(st *app.State) complete.Spec {
	return complete.Spec{Flags: map[string]complete.Func{
		flagGroup:        refs.CompleteGroups(st),
		refs.FlagProject: refs.CompleteProjects(st),
	}}
}

// properties reads the properties of the page id.
func (o *opened) properties(ctx context.Context, st *app.State, id uuid.UUID) (*api.DocumentsPropertiesOutput, error) {
	res, err := o.r.Client().DocumentsDocumentIdPropertiesGetWithResponse(ctx, id,
		&api.DocumentsDocumentIdPropertiesGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	return res.JSON200, nil
}

// propertyFields are the fields of the properties p.
func (o *opened) propertyFields(ctx context.Context, st *app.State, p *api.DocumentsPropertiesOutput) []output.Field {
	loc := st.Locale
	names, _ := o.r.MemberNames(ctx, nil, p.Reviewers...)
	reviewers := make([]string, len(p.Reviewers))
	for i, id := range p.Reviewers {
		reviewers[i] = cmp.Or(names[id], id.String())
	}
	return []output.Field{
		{Label: loc.Get("Status"), Value: cmp.Or(deref(p.Status), "-")},
		{Label: loc.Get("Review by"), Value: cmp.Or(i18n.ISODay(loc, deref(p.ReviewDate)), "-")},
		{Label: loc.Get("Reviewers"), Value: cmp.Or(strings.Join(reviewers, ", "), "-")},
		{Label: loc.Get("Labels"), Value: cmp.Or(strings.Join(labelNames(p.Labels), ", "), "-")},
		{Label: loc.Get("Template"), Value: yesNo(st, p.Template)},
	}
}

// setProperties is the action of bp d properties set: the properties of
// page, changed as the flags of cmd say.
func (o *opened) setProperties(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	page *api.DocumentsDocumentDetailsOutput,
) error {
	loc := st.Locale
	if !slices.ContainsFunc([]string{flagStatus, flagReviewDate, flagAddReviewer, flagRmReviewer, flagAddLabel,
		flagRmLabel}, cmd.IsSet) {
		return app.UsageError{Err: loc.Errorf(
			"nothing to change: give --status, --review-date, --add-reviewer, --rm-reviewer, --add-label or --rm-label",
		)}
	}
	p, err := o.properties(ctx, st, page.Id)
	if err != nil {
		return err
	}
	in, err := propertiesInput(st, cmd, p)
	if err != nil {
		return err
	}
	if in.Reviewers, err = o.reviewers(ctx, cmd, p.Reviewers); err != nil {
		return err
	}
	res, err := o.r.Client().DocumentsDocumentIdPropertiesPutWithResponse(ctx, page.Id,
		&api.DocumentsDocumentIdPropertiesPutParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return st.Printer.Message(res.JSON200, loc.Get("properties of page %s changed", page.Name))
}

// propertiesInput is p with the status, review date and labels the flags
// of cmd change.
func propertiesInput(st *app.State, cmd *cli.Command, p *api.DocumentsPropertiesOutput) (
	api.DocumentsPutPropertiesInput, error,
) {
	loc := st.Locale
	var in api.DocumentsPutPropertiesInput
	if p.Status != nil {
		in.Status = new(api.DocumentsPutPropertiesInputStatus(*p.Status))
	}
	if status := cmd.String(flagStatus); cmd.IsSet(flagStatus) {
		switch {
		case status == levelNone:
			in.Status = nil
		case slices.Contains(pageStatuses, status):
			in.Status = new(api.DocumentsPutPropertiesInputStatus(status))
		default:
			return in, app.UsageError{Err: loc.Errorf(
				"--status: %s is no status: draft, in_progress, in_review, published, archived or none", status)}
		}
	}
	date := deref(p.ReviewDate)
	if cmd.IsSet(flagReviewDate) {
		date = cmd.String(flagReviewDate)
	}
	if date != "" && date != levelNone {
		t, err := time.Parse(time.DateOnly, date)
		if err != nil {
			return in, app.UsageError{Err: loc.Errorf("--review-date: expected a day, YYYY-MM-DD, not %s", date)}
		}
		in.ReviewDate = &openapi_types.Date{Time: t}
	}
	in.Labels = make([]string, 0, len(p.Labels))
	for _, l := range p.Labels {
		if !slices.ContainsFunc(cmd.StringSlice(flagRmLabel), func(ref string) bool { return labelIs(l, ref) }) {
			in.Labels = append(in.Labels, l.Value.Id.String())
		}
	}
	in.Labels = append(in.Labels, cmd.StringSlice(flagAddLabel)...)
	return in, nil
}

// reviewers is current with the reviewers the flags of cmd add and
// remove.
func (o *opened) reviewers(ctx context.Context, cmd *cli.Command, current []uuid.UUID) ([]uuid.UUID, error) {
	reviewers := slices.Clone(current)
	if reviewers == nil {
		reviewers = []uuid.UUID{}
	}
	for _, ref := range cmd.StringSlice(flagRmReviewer) {
		m, err := o.r.Member(ctx, ref)
		if err != nil {
			return nil, err
		}
		reviewers = slices.DeleteFunc(reviewers, func(id uuid.UUID) bool { return id == m.ID })
	}
	for _, ref := range cmd.StringSlice(flagAddReviewer) {
		m, err := o.r.Member(ctx, ref)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(reviewers, m.ID) {
			reviewers = append(reviewers, m.ID)
		}
	}
	return reviewers, nil
}

// link links page to the projects and tasks named, or unlinks it.
func (o *opened) link(
	ctx context.Context,
	st *app.State,
	page *api.DocumentsDocumentDetailsOutput,
	link bool,
	projects, tasks []string,
) error {
	for _, ref := range projects {
		if err := o.linkToProject(ctx, st, page, link, ref); err != nil {
			return err
		}
	}
	for _, ref := range tasks {
		if err := o.linkToTask(ctx, st, page, link, ref); err != nil {
			return err
		}
	}
	return nil
}

// linkToProject links page to the project ref, or unlinks it.
func (o *opened) linkToProject(
	ctx context.Context,
	st *app.State,
	page *api.DocumentsDocumentDetailsOutput,
	link bool,
	ref string,
) error {
	loc := st.Locale
	c, ws := o.r.Client(), o.r.Workspace()
	p, err := o.r.Project(ctx, ref)
	if err != nil {
		return err
	}
	text := loc.Get("page %s linked to %s", page.Name, p.Slug)
	if link {
		_, err = c.DocumentsDocumentIdProjectsProjectPutWithResponse(ctx, page.Id, p.Id,
			&api.DocumentsDocumentIdProjectsProjectPutParams{XBusypeopleWorkspace: ws})
	} else {
		text = loc.Get("page %s unlinked from %s", page.Name, p.Slug)
		_, err = c.DocumentsDocumentIdProjectsProjectDeleteWithResponse(ctx, page.Id, p.Id,
			&api.DocumentsDocumentIdProjectsProjectDeleteParams{XBusypeopleWorkspace: ws})
	}
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return st.Printer.Message(page, text)
}

// linkToTask links page to the task ref, or unlinks it.
func (o *opened) linkToTask(
	ctx context.Context,
	st *app.State,
	page *api.DocumentsDocumentDetailsOutput,
	link bool,
	ref string,
) error {
	loc := st.Locale
	c, ws := o.r.Client(), o.r.Workspace()
	t, err := o.r.Task(ctx, ref)
	if err != nil {
		return err
	}
	number := "#" + strconv.FormatInt(t.Number, 10)
	text := loc.Get("page %s linked to %s", page.Name, number)
	if link {
		_, err = c.DocumentsDocumentIdTasksTaskIdPutWithResponse(ctx, page.Id, t.Id,
			&api.DocumentsDocumentIdTasksTaskIdPutParams{XBusypeopleWorkspace: ws})
	} else {
		text = loc.Get("page %s unlinked from %s", page.Name, number)
		_, err = c.DocumentsDocumentIdTasksTaskIdDeleteWithResponse(ctx, page.Id, t.Id,
			&api.DocumentsDocumentIdTasksTaskIdDeleteParams{XBusypeopleWorkspace: ws})
	}
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return st.Printer.Message(page, text)
}

// completePageLabels completes the page labels: category::value.
func completePageLabels(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "page labels" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			res, err := r.Client().DocumentsLabelsGetWithResponse(ctx,
				&api.DocumentsLabelsGetParams{XBusypeopleWorkspace: r.Workspace()})
			if err != nil {
				return nil, err
			}
			var values []complete.Value
			for _, c := range res.JSON200.List {
				for _, v := range deref(c.Values) {
					values = append(values, complete.Value{
						Value: c.Name + "::" + v.Name, Description: deref(v.Description),
					})
				}
			}
			return values, nil
		})
}

// labelNames are labels as category::value.
func labelNames(labels []api.LabelsrestLabelOutput) []string {
	names := make([]string, len(labels))
	for i, l := range labels {
		names[i] = l.Category.Name + "::" + l.Value.Name
	}
	return names
}

// labelIs tells whether ref names the label l: its id, or category::value
// (by name or short name, case ignored).
func labelIs(l api.LabelsrestLabelOutput, ref string) bool {
	if id, err := uuid.Parse(ref); err == nil {
		return id == l.Value.Id
	}
	category, value, _ := strings.Cut(ref, "::")
	return (strings.EqualFold(category, l.Category.Name) || strings.EqualFold(category, deref(l.Category.Short))) &&
		strings.EqualFold(value, l.Value.Name)
}

// approver names who made a decision: a member, or a guest.
func approver(a api.DocumentsApprovalOutput, names map[uuid.UUID]string) string {
	switch {
	case a.User != nil:
		return cmp.Or(names[*a.User], a.User.String())
	case a.Guest != nil:
		return cmp.Or(a.Guest.Name, a.Guest.Email)
	}
	return "-"
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
