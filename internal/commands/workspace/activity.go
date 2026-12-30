package workspace

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/when"
)

const (
	flagSince = "since"
	flagKind  = "kind"
)

// kinds are the kinds of events, as the API names them.
var kinds = []string{
	"task.created", "task.completed", "task.closed", "task.reopened", "sprint.started", "sprint.closed",
	"milestone.completed", "page.created", "page.published", "member.joined",
}

// errEnough ends a list once it has the events asked for.
var errEnough = errors.New("enough events")

func activityCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    "activity",
		Aliases: []string{"act"},
		Usage:   loc.Get("Show what changed in the workspace, newest first"),
		Description: loc.Get(
			"In the projects I am a member of and the pages I can open: tasks, sprints, milestones, pages, and the members who joined.",
		),
		Flags: append(
			app.ListFlags(loc),
			&cli.StringFlag{
				Name: flagSince, Usage: loc.Get("only what happened since this `time`: 7d, yesterday, 2026-12-01..."),
			},
			&cli.StringFlag{
				Name: flagKind, Usage: loc.Get("only this `kind` of event, or its first word: task, page.published..."),
			},
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			var since *time.Time
			if cmd.IsSet(flagSince) {
				t, errSince := when.Parse(cmd.String(flagSince), time.Now(), true)
				if errSince != nil {
					return app.UsageError{Err: loc.Errorf("--since takes a time, such as 7d, yesterday or 2026-12-01")}
				}
				since = &t
			}
			kind := cmd.String(flagKind)
			if kind != "" && !knownKind(kind) {
				return app.UsageError{Err: loc.Errorf("--%s takes one of: %s", flagKind, strings.Join(kinds, ", "))}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("WHEN"), loc.Get("WHO"), loc.Get("WHAT"), loc.Get("ON"), loc.Get("PROJECT")).
				Empty(loc.Get("Nothing happened."))
			if err = o.activity(ctx, opts.Options, since, kind,
				func(a api.WorkspacesActivityOutput, who string) error {
					project := ""
					if a.Project != nil {
						project = a.Project.Name
					}
					return w.Add(a, conversation.Moment(loc, a.At), who, happened(st, a.Type), target(a), project)
				}); err != nil {
				return err
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagKind: complete.Words(kinds...)}})
}

// activity hands to add the events, and who did them. The API doesn't
// filter by kind: with one, every page is read until there are enough.
func (o *opened) activity(
	ctx context.Context, opts paging.Options, since *time.Time, kind string,
	add func(a api.WorkspacesActivityOutput, who string) error,
) error {
	names := map[uuid.UUID]string{}
	left := opts.Limit
	read := opts
	read.All = opts.All || kind != ""
	err := paging.Fetch(ctx, read,
		func(ctx context.Context, rng string) (paging.Page[api.WorkspacesActivityOutput], error) {
			res, err := o.c.WorkspacesActivityGetWithResponse(ctx, &api.WorkspacesActivityGetParams{
				XBusypeopleWorkspace: o.r.Workspace(), Since: since, Range: &rng,
			})
			if err != nil {
				return paging.Page[api.WorkspacesActivityOutput]{}, o.r.APIError(err)
			}
			out, err := paging.Raw(res.JSON200, res.Body)
			if err != nil {
				return paging.Page[api.WorkspacesActivityOutput]{}, err //nolint:wrapcheck // It says what is wrong.
			}
			list := out.List
			var ids []uuid.UUID
			for _, a := range list {
				if a.Actor != nil {
					ids = append(ids, *a.Actor)
				}
			}
			// Without their names, their ids.
			_, _ = o.r.MemberNames(ctx, names, ids...)
			return paging.Page[api.WorkspacesActivityOutput]{
				Items: list, ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(a api.WorkspacesActivityOutput) error {
			if !ofKind(a.Type, kind) {
				return nil
			}
			if err := add(a, o.actor(a, names)); err != nil {
				return err
			}
			if left--; left == 0 && !opts.All {
				return errEnough
			}
			return nil
		})
	if errors.Is(err, errEnough) {
		return nil
	}
	return err
}

func (o *opened) actor(a api.WorkspacesActivityOutput, names map[uuid.UUID]string) string {
	switch {
	case a.Actor != nil:
		return cmp.Or(names[*a.Actor], a.Actor.String())
	case a.Guest != nil:
		return o.st.Locale.Get("%s (guest)", a.Guest.Name)
	default:
		return ""
	}
}

// ofKind tells whether an event is of kind: its whole name or its first
// word, any without one.
func ofKind(event, kind string) bool {
	return kind == "" || event == kind || strings.HasPrefix(event, kind+".")
}

func knownKind(kind string) bool {
	for _, k := range kinds {
		if ofKind(k, kind) {
			return true
		}
	}
	return false
}

func happened(st *app.State, kind string) string {
	loc := st.Locale
	switch kind {
	case "task.created":
		return loc.Get("task created")
	case "task.completed":
		return loc.Get("task completed")
	case "task.closed":
		return loc.Get("task closed")
	case "task.reopened":
		return loc.Get("task reopened")
	case "sprint.started":
		return loc.Get("sprint started")
	case "sprint.closed":
		return loc.Get("sprint closed")
	case "milestone.completed":
		return loc.Get("milestone completed")
	case "page.created":
		return loc.Get("page created")
	case "page.published":
		return loc.Get("page published")
	case "member.joined":
		return loc.Get("member joined")
	default:
		return kind
	}
}

// target is what an event is about: #12 Its name.
func target(a api.WorkspacesActivityOutput) string {
	name := deref(a.Target.Name)
	if a.Target.Number == nil {
		return name
	}
	return strings.TrimSpace("#" + number(*a.Target.Number) + " " + name)
}
