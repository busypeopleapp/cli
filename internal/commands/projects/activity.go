package projects

import (
	"context"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/when"
)

// The flags of bp p activity.
const (
	flagSince   = "since"
	flagSubject = "subject"
)

// subjects are the kinds of things activities are about.
var subjects = []string{
	"task", "sub_task", "milestone", "sprint", "label", "member", "admin", "document", "project_group",
}

func activityCommand(st *app.State) *cli.Command {
	loc := st.Locale
	flags := append(
		app.ListFlags(loc),
		&cli.StringFlag{
			Name:  flagSince,
			Usage: loc.Get("only what happened since this `time`: 7d, yesterday, 2026-12-01..."),
		},
		&cli.StringFlag{
			Name:  flagSubject,
			Usage: loc.Get("only what is about this `kind` of thing: task, milestone, member..."),
		},
	)
	return complete.Set(&cli.Command{
		Name:      "activity",
		Aliases:   []string{"act"},
		Usage:     loc.Get("Show what happened in a project, newest first"),
		ArgsUsage: loc.Get("<project>"),
		Flags:     flags,
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			params := api.ProjectsIdActivitiesGetParams{}
			if cmd.IsSet(flagSince) {
				since, errSince := when.Parse(cmd.String(flagSince), time.Now(), true)
				if errSince != nil {
					return app.UsageError{Err: loc.Errorf("--since takes a time, such as 7d, yesterday or 2026-12-01")}
				}
				params.SinceDate = &since
			}
			if cmd.IsSet(flagSubject) {
				params.Subject = new(cmd.String(flagSubject))
			}
			ws, r, p, err := openProject(ctx, st, cmd, 1)
			if err != nil {
				return err
			}
			params.XBusypeopleWorkspace = r.Workspace()
			people := r.ProjectPeople(ctx, p.Id)
			w := st.Printer.List(loc.Get("WHEN"), loc.Get("WHO"), loc.Get("WHAT"), loc.Get("DETAILS")).
				Empty(loc.Get("Nothing happened."))
			err = paging.Fetch(ctx, opts.Options,
				func(ctx context.Context, rng string) (paging.Page[api.ProjectsProjectActivityOutput], error) {
					q := params
					q.Range = &rng
					res, errList := r.Client().ProjectsIdActivitiesGetWithResponse(ctx, p.Id, &q)
					if errList != nil {
						return paging.Page[api.ProjectsProjectActivityOutput]{}, errList
					}
					return paging.Page[api.ProjectsProjectActivityOutput]{
						Items:        paging.Body(res.JSON200, res.JSON206).List,
						ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
					}, nil
				},
				func(a api.ProjectsProjectActivityOutput) error {
					return w.Add(a, i18n.Moment(loc, a.CreatedAt.Local()), who(st, people, a),
						a.Action+" "+a.Subject, details(a))
				})
			if err != nil {
				return st.APIError(ws, err)
			}
			return w.Close(ctx)
		},
	}, complete.Spec{
		Args:  []complete.Func{refs.CompleteProjects(st)},
		Flags: map[string]complete.Func{flagSubject: complete.Words(subjects...)},
	})
}

// who names the member who acted, and the app they acted through.
func who(st *app.State, people map[uuid.UUID]string, a api.ProjectsProjectActivityOutput) string {
	name := st.Locale.Get("a former member")
	if a.User != nil {
		name = people[*a.User]
		if name == "" {
			name = a.User.String()
		}
	}
	if a.ViaApp != nil {
		return st.Locale.Get("%s via %s", name, a.ViaApp.Name)
	}
	return name
}

// details says more of an activity: the statuses of a change of status,
// the parent of a move, or the API's detail.
func details(a api.ProjectsProjectActivityOutput) string {
	switch {
	case a.StatusFrom != nil || a.StatusTo != nil:
		from, to := "todo", "todo"
		if a.StatusFrom != nil && a.StatusFrom.Name != nil {
			from = *a.StatusFrom.Name
		}
		if a.StatusTo != nil && a.StatusTo.Name != nil {
			to = *a.StatusTo.Name
		}
		return from + " → " + to
	case a.Parent != nil && a.Parent.Number != nil:
		return strings.TrimSpace("→ #" + count(*a.Parent.Number) + " " + deref(a.Parent.Name))
	default:
		return deref(a.Details)
	}
}
