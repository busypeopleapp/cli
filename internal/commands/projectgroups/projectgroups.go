// Package projectgroups is bp project-groups (pg): the workspace's project
// groups, their members and admins, and the task statuses and labels
// their projects share.
package projectgroups

import (
	"context"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/taskmeta"
	"busypeople.tech/cli/internal/tui"
)

// Command returns bp project-groups.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "project-groups",
		Aliases: []string{"pg"},
		Usage:   loc.Get("Manage the project groups"),
		Description: loc.Get(
			"A project group gathers projects: its members are members of its projects, and its task statuses and label categories are theirs too.",
		),
		Commands: []*cli.Command{
			listCommand(st),
			showCommand(st),
			createCommand(st),
			updateCommand(st),
			deleteCommand(st),
			membersCommand(st),
			adminsCommand(st),
			taskmeta.StatusesCommand(st, taskmeta.GroupOwner(st)),
			taskmeta.LabelsCommand(st, taskmeta.GroupOwner(st)),
		},
	}
}

// The names of subcommands and their aliases.
const (
	verbAdd    = "add"
	verbRm     = "rm"
	verbRemove = "remove"
)

// The flags of bp pg.
const (
	flagName        = "name"
	flagSlug        = "slug"
	flagDescription = "description"
	flagIcon        = "icon"
	flagPrivate     = "private"
)

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "list",
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the project groups"),
		Flags:   app.ListFlags(loc),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			ws, r, err := open(ctx, st)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("SLUG"), loc.Get("NAME"), loc.Get("PROJECTS"), loc.Get("MEMBERS"),
				loc.Get("MY ROLE"), loc.Get("PRIVATE")).Empty(loc.Get("No project group."))
			err = paging.Fetch(ctx, opts.Options,
				func(ctx context.Context, rng string) (paging.Page[api.ProjectgroupsProjectGroupOutput], error) {
					res, errList := r.Client().ProjectGroupsGetWithResponse(ctx, &api.ProjectGroupsGetParams{
						XBusypeopleWorkspace: r.Workspace(), Range: &rng,
					})
					if errList != nil {
						return paging.Page[api.ProjectgroupsProjectGroupOutput]{}, errList
					}
					return paging.Page[api.ProjectgroupsProjectGroupOutput]{
						Items: paging.Body(
							res.JSON200,
							res.JSON206,
						).List,
						ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
					}, nil
				},
				func(g api.ProjectgroupsProjectGroupOutput) error {
					return w.Add(g, g.Slug, g.Name, count(g.ProjectsCount), count(g.MembersCount),
						role(st, string(g.MyRole)), yesNo(st, g.Private))
				})
			if err != nil {
				return st.APIError(ws, err)
			}
			return w.Close(ctx)
		},
	}
}

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "show",
		Usage:     loc.Get("Show a project group: its details and projects"),
		ArgsUsage: loc.Get("<group>"),
		Flags:     []cli.Flag{refs.WebFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			_, r, err := openArg(ctx, st, cmd)
			if err != nil {
				return err
			}
			g, err := r.ProjectGroup(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			if cmd.Bool(refs.FlagWeb) {
				return refs.Browse(st, r.ProjectGroupLink(g.Slug), false)
			}
			projects := make([]string, len(g.Projects))
			for i, p := range g.Projects {
				projects[i] = p.Slug + " (" + p.Name + ")"
			}
			fields := []output.Field{
				{Label: loc.Get("Name"), Value: g.Name},
				{Label: loc.Get("Slug"), Value: g.Slug},
				{Label: loc.Get("Description"), Value: g.Description},
				{Label: loc.Get("Private"), Value: yesNo(st, g.Private)},
				{Label: loc.Get("My role"), Value: role(st, string(g.MyRole))},
				{Label: loc.Get("Members"), Value: loc.Get("%d, %d admins", g.MembersCount, g.AdminsCount)},
				{Label: loc.Get("Projects"), Value: strings.Join(projects, "\n")},
			}
			return st.Printer.Object(g, fields)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjectGroups(st)}})
}

func createCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "create",
		Aliases:   []string{verbAdd},
		Usage:     loc.Get("Create a project group"),
		ArgsUsage: loc.Get("<name>"),
		Description: loc.Get(
			"The server makes its slug from the name; bp pg update --slug changes it. Workspace admins create groups.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagDescription, Usage: loc.Get("its `description`")},
			&cli.StringFlag{Name: flagIcon, Usage: loc.Get("its Lucide icon `name`, such as folder")},
			&cli.BoolFlag{Name: flagPrivate, Usage: loc.Get("seen only by its members and the workspace admins")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Name"), Required: true},
				app.Field{Title: loc.Get("Description (optional)"), Flag: flagDescription},
				app.Field{Title: loc.Get("Lucide icon (optional)"), Flag: flagIcon},
				app.Field{Title: loc.Get("Who sees it"), Flag: flagPrivate, Choices: privacyChoices(st)},
			)
			if err != nil {
				return err
			}
			if len(args) != 1 {
				return app.UsageError{Err: loc.Errorf("expected arguments: %s", cmd.ArgsUsage)}
			}
			ws, r, err := open(ctx, st)
			if err != nil {
				return err
			}
			body := api.ProjectgroupsPostInput{Name: args[0]}
			if cmd.IsSet(flagDescription) {
				body.Description = new(cmd.String(flagDescription))
			}
			if cmd.IsSet(flagIcon) {
				body.LucideIcon = new(cmd.String(flagIcon))
			}
			if cmd.IsSet(flagPrivate) {
				body.Private = new(cmd.Bool(flagPrivate))
			}
			res, err := r.Client().ProjectGroupsPostWithResponse(
				ctx, &api.ProjectGroupsPostParams{XBusypeopleWorkspace: r.Workspace()}, body,
			)
			if err != nil {
				return st.APIError(ws, err)
			}
			g := res.JSON201
			return st.Printer.Message(g, loc.Get("project group %s created (%s)", g.Name, g.Slug))
		},
	}
}

func updateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "update",
		Aliases:   []string{"edit"},
		Usage:     loc.Get("Change a project group"),
		ArgsUsage: loc.Get("<group>"),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagName, Usage: loc.Get("the new `name`")},
			&cli.StringFlag{Name: flagSlug, Usage: loc.Get("the new `slug`: lowercase letters, digits and hyphens")},
			&cli.StringFlag{Name: flagDescription, Usage: loc.Get("the new `description`; empty removes it")},
			&cli.StringFlag{Name: flagIcon, Usage: loc.Get("the new Lucide icon `name`; empty removes it")},
			&cli.BoolFlag{Name: flagPrivate, Usage: loc.Get("private, or open with --private=false")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, err := openArg(ctx, st, cmd)
			if err != nil {
				return err
			}
			var body api.ProjectgroupsPatchIDInput
			changed := false
			for name, field := range map[string]**string{
				flagName: &body.Name, flagSlug: &body.Slug, flagDescription: &body.Description, flagIcon: &body.LucideIcon,
			} {
				if cmd.IsSet(name) {
					*field, changed = new(cmd.String(name)), true
				}
			}
			if cmd.IsSet(flagPrivate) {
				body.Private, changed = new(cmd.Bool(flagPrivate)), true
			}
			if !changed {
				return app.UsageError{Err: loc.Errorf(
					"nothing to change: give --name, --slug, --description, --icon or --private",
				)}
			}
			g, err := r.ProjectGroup(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			res, err := r.Client().ProjectGroupsIdPatchWithResponse(
				ctx, g.Id, &api.ProjectGroupsIdPatchParams{XBusypeopleWorkspace: r.Workspace()}, body,
			)
			if err != nil {
				return st.APIError(ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("project group %s changed", res.JSON200.Name))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjectGroups(st)}})
}

func deleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "delete",
		Aliases:   []string{verbRm},
		Usage:     loc.Get("Delete a project group; its projects stay, out of any group"),
		ArgsUsage: loc.Get("<group>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, err := openArg(ctx, st, cmd)
			if err != nil {
				return err
			}
			g, err := r.ProjectGroup(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			question := loc.GetN(
				"Delete the project group %s? Its %d project stays, out of any group.",
				"Delete the project group %s? Its %d projects stay, out of any group.",
				int(g.ProjectsCount), g.Name, g.ProjectsCount,
			)
			if err = st.Confirm(ctx, question); err != nil {
				return err
			}
			_, err = r.Client().ProjectGroupsIdDeleteWithResponse(
				ctx, g.Id, &api.ProjectGroupsIdDeleteParams{XBusypeopleWorkspace: r.Workspace()},
			)
			if err != nil {
				return st.APIError(ws, err)
			}
			return st.Printer.Message(g, loc.Get("project group %s deleted", g.Name))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjectGroups(st)}})
}

// open opens the workspace's session.
func open(ctx context.Context, st *app.State) (*session.Workspace, *refs.Resolver, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, nil, err
	}
	return ws, refs.New(st, ws, c), nil
}

// openArg checks that cmd has one argument, then opens the session.
func openArg(ctx context.Context, st *app.State, cmd *cli.Command) (*session.Workspace, *refs.Resolver, error) {
	if cmd.Args().Len() != 1 {
		return nil, nil, app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
	}
	return open(ctx, st)
}

func count(n int64) string {
	return strconv.FormatInt(n, 10)
}

func role(st *app.State, r string) string {
	switch r {
	case "admin":
		return st.Locale.Get("admin")
	case "member":
		return st.Locale.Get("member")
	default:
		return "-"
	}
}

func yesNo(st *app.State, b bool) string {
	if b {
		return st.Locale.Get("yes")
	}
	return st.Locale.Get("no")
}

// privacyChoices are the answers of the forms to --private.
func privacyChoices(st *app.State) []tui.Option[string] {
	return []tui.Option[string]{
		{Label: st.Locale.Get("every member of the workspace"), Value: "false"},
		{Label: st.Locale.Get("only its members and the workspace admins"), Value: "true"},
	}
}
