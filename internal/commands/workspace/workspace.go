// Package workspace is bp workspace: the workspace itself, for its admins:
// its name, settings, working hours, domains, identity providers, custom
// emoji and pages to read first, and what changed in it.
package workspace

import (
	"context"
	"errors"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/commands/docs"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// Command is bp workspace.
func Command(st *app.State) *cli.Command {
	return &cli.Command{
		Name:    "workspace",
		Aliases: []string{"wsp"},
		Usage:   st.Locale.Get("Manage the workspace"),
		Commands: []*cli.Command{
			showCommand(st),
			updateCommand(st),
			settingsCommand(st),
			hoursCommand(st),
			activityCommand(st),
			domainsCommand(st),
			idpCommand(st),
			emojiCommand(st),
			encryptionCommand(st),
			docs.ReadFirstCommand(st),
		},
	}
}

// The names of subcommands and flags several commands have.
const (
	verbList   = "list"
	verbShow   = "show"
	verbAdd    = "add"
	verbUpdate = "update"
	verbDelete = "delete"
	verbGet    = "get"
	verbSet    = "set"

	aliasList   = "ls"
	aliasDelete = "rm"

	flagName        = "name"
	flagDescription = "description"
)

// details is the workspace, for the JSON modes. Plan is null for who isn't
// one of its admins.
type details struct {
	Workspace *api.WorkspacesWorkspaceOutput     `json:"workspace"`
	Plan      *api.WorkspacesWorkspacePlanOutput `json:"plan"`
}

// opened is a session on the workspace.
type opened struct {
	st *app.State
	ws *session.Workspace
	r  *refs.Resolver
	c  *api.ClientWithResponses
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{st: st, ws: ws, r: refs.New(st, ws, c), c: c}, nil
}

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        verbShow,
		Usage:       loc.Get("Show the workspace, and for its admins what its plan allows"),
		Description: loc.Get("A plan is set by the admins of the instance; without one, nothing is limited."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.c.WorkspacesIdGetWithResponse(ctx, o.r.Workspace())
			if err != nil {
				return o.r.APIError(err)
			}
			d := details{Workspace: res.JSON200}
			plan, err := o.c.WorkspacesPlanGetWithResponse(ctx,
				&api.WorkspacesPlanGetParams{XBusypeopleWorkspace: o.r.Workspace()})
			switch {
			case err == nil:
				d.Plan = plan.JSON200
			case !errors.Is(err, api.ErrForbidden): // Members don't see the plan.
				return o.r.APIError(err)
			}
			return st.Printer.Object(d, fields(st, d))
		},
	}
}

// fields are the lines of bp workspace show.
func fields(st *app.State, d details) []output.Field {
	loc := st.Locale
	list := []output.Field{
		{Label: loc.Get("Name"), Value: d.Workspace.Name},
		{Label: loc.Get("Description"), Value: d.Workspace.Description},
		{Label: loc.Get("Address"), Value: d.Workspace.Url},
		{Label: loc.Get("ID"), Value: d.Workspace.Id.String()},
		{Label: loc.Get("State"), Value: stateName(st, d.Workspace.State)},
	}
	if d.Plan == nil {
		return list
	}
	plan := loc.Get("none: nothing is limited")
	if d.Plan.Plan != nil {
		plan = d.Plan.Plan.Name
	}
	list = append(list, output.Field{Label: loc.Get("Plan"), Value: plan})
	var missing []string
	for _, f := range d.Plan.Features {
		if !f.Included {
			missing = append(missing, f.Title)
		}
	}
	if len(missing) > 0 {
		list = append(list, output.Field{Label: loc.Get("Not included"), Value: strings.Join(missing, ", ")})
	}
	for _, q := range d.Plan.Quotas {
		list = append(list, output.Field{Label: q.Title, Value: quota(st, q)})
	}
	return list
}

// quota is what the workspace uses of a quota, and its limit.
func quota(st *app.State, q api.WorkspacesPlanQuotaOutput) string {
	loc := st.Locale
	amount := func(n int64) string {
		switch q.Unit {
		case "bytes":
			return blocks.Size(loc, n)
		case "seconds":
			return (time.Duration(n) * time.Second).String()
		case "count":
		}
		return number(n)
	}
	switch {
	case q.Limit == nil && q.Used == nil:
		return loc.Get("no limit")
	case q.Limit == nil:
		return loc.Get("%s, no limit", amount(*q.Used))
	case q.Used == nil:
		return loc.Get("%s at most", amount(*q.Limit))
	default:
		return loc.Get("%s of %s", amount(*q.Used), amount(*q.Limit))
	}
}

func stateName(st *app.State, name string) string {
	loc := st.Locale
	switch name {
	case "active":
		return loc.Get("active")
	case "read_only":
		return loc.Get("read-only")
	case "locked":
		return loc.Get("locked: members can only leave, with their data")
	default:
		return name
	}
}

func updateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  verbUpdate,
		Usage: loc.Get("Change the name and the description of the workspace"),
		Description: loc.Get(
			`For the admins of the workspace. --description "" clears it. The address is changed by the admins of the instance.`,
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagName, Usage: loc.Get("the new `name`")},
			&cli.StringFlag{Name: flagDescription, Usage: loc.Get("the new `description`")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			given := func() bool { return cmd.IsSet(flagName) || cmd.IsSet(flagDescription) }
			if !given() {
				if _, err := st.Args(ctx, cmd,
					app.Field{Title: loc.Get("Name (optional)"), Flag: flagName},
					app.Field{Title: loc.Get("Description (optional)"), Flag: flagDescription},
				); err != nil {
					return err
				}
			}
			if !given() {
				return app.UsageError{Err: loc.Errorf("nothing to change: give --name or --description")}
			}
			var in api.WorkspacesPatchInput
			if cmd.IsSet(flagName) {
				in.Name = new(cmd.String(flagName))
			}
			if cmd.IsSet(flagDescription) {
				in.Description = new(cmd.String(flagDescription))
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.c.WorkspacesPatchWithResponse(ctx,
				&api.WorkspacesPatchParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
			if err != nil {
				return o.r.APIError(err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("workspace %s changed", res.JSON200.Name))
		},
	}
}
