package tasks

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/when"
)

// fieldFlags returns the flags of the fields of names, among --assignee,
// --status, --milestone, --sprint, --label and --due, for create, update
// and batch.
func fieldFlags(st *app.State, names ...string) []cli.Flag {
	loc := st.Locale
	all := map[string]cli.Flag{
		flagAssignee: &cli.StringFlag{
			Name: flagAssignee, Aliases: []string{"a"},
			Usage: loc.Get("the `member` it is assigned to: me, an email, a name or an id; none for nobody"),
		},
		flagStatus: &cli.StringFlag{
			Name: flagStatus, Aliases: []string{"s"},
			Usage: loc.Get("its `status`: a name or an id; todo for none"),
		},
		flagMile: &cli.StringFlag{
			Name: flagMile, Aliases: []string{"m"},
			Usage: loc.Get("its `milestone`: a name or an id; none for none"),
		},
		flagSprint: &cli.StringFlag{
			Name:  flagSprint,
			Usage: loc.Get("the `sprint` it is planned in: a number or current; none for none"),
		},
		flagLabel: &cli.StringSliceFlag{
			Name: flagLabel, Aliases: []string{"l"},
			Usage: loc.Get("a `label`: category::value, a value or an id (repeat it); none for none"),
		},
		flagDue: &cli.StringFlag{
			Name:  flagDue,
			Usage: loc.Get("its due `day`: 2026-12-31, tomorrow, friday, +2w...; none removes it"),
		},
	}
	flags := make([]cli.Flag, 0, len(names))
	for _, name := range names {
		flags = append(flags, all[name])
	}
	return flags
}

// fieldCompletions completes the flags of fieldFlags, in the project
// from finds.
func fieldCompletions(st *app.State, from refs.ProjectSource) map[string]complete.Func {
	return map[string]complete.Func{
		flagAssignee:     refs.CompleteMembers(st),
		flagStatus:       refs.CompleteStatuses(st, from),
		flagMile:         refs.CompleteMilestones(st, from),
		flagSprint:       refs.CompleteSprints(st, from),
		flagLabel:        refs.CompleteLabels(st, from),
		flagAddLabel:     refs.CompleteLabels(st, from),
		flagRmLabel:      refs.CompleteLabels(st, from),
		refs.FlagProject: refs.CompleteProjects(st),
		flagParent:       refs.CompleteTasks(st),
		flagAfter:        refs.CompleteTasks(st),
		flagBefore:       refs.CompleteTasks(st),
	}
}

// readFields reads the flags of fields given to cmd into the body of a
// task's route, in project: only the fields given, null for none, todo
// and no labels.
func (o *opened) readFields(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	project uuid.UUID,
) (map[string]any, error) {
	body := map[string]any{}
	for _, f := range o.scalarFields(project) {
		if !cmd.IsSet(f.flag) {
			continue
		}
		body[f.key] = nil
		if v := cmd.String(f.flag); v != f.none {
			value, err := f.resolve(ctx, v)
			if err != nil {
				return nil, err
			}
			body[f.key] = value
		}
	}
	if cmd.IsSet(flagLabel) {
		ids, err := o.labelIDs(ctx, project, cmd.StringSlice(flagLabel))
		if err != nil {
			return nil, err
		}
		body["labels"] = ids
	}
	if cmd.IsSet(flagDue) {
		due, err := readDay(st, flagDue, cmd.String(flagDue), false)
		if err != nil {
			return nil, err
		}
		body["due_date"] = due
	}
	return body, nil
}

// scalarField is a field of one value: its flag, its key in the bodies,
// the value of the flag that is null, and how to read the others: an
// object's id, or the sprint's number.
type scalarField struct {
	flag, key, none string
	id              func(ctx context.Context, value string) (uuid.UUID, error)
	number          func(ctx context.Context, value string) (int64, error)
}

// resolve reads a value of the field, for a body.
func (f scalarField) resolve(ctx context.Context, value string) (any, error) {
	if f.number != nil {
		return f.number(ctx, value)
	}
	id, err := f.id(ctx, value)
	if err != nil {
		return nil, err
	}
	return id.String(), nil
}

// scalarFields are the assignee, status, milestone and sprint of the
// tasks of project.
func (o *opened) scalarFields(project uuid.UUID) []scalarField {
	return []scalarField{
		{
			flag: flagAssignee,
			key:  "assignee",
			none: valueNone,
			id: func(ctx context.Context, v string) (uuid.UUID, error) {
				m, err := o.r.Member(ctx, v)
				if err != nil {
					return uuid.Nil, err
				}
				return m.ID, nil
			},
		},
		{flag: flagStatus, key: "status", none: valueTodo, id: func(ctx context.Context, v string) (uuid.UUID, error) {
			s, err := o.r.Status(ctx, project, v)
			if err != nil {
				return uuid.Nil, err
			}
			return s.Id, nil
		}},
		{flag: flagMile, key: "milestone", none: valueNone, id: func(ctx context.Context, v string) (uuid.UUID, error) {
			m, err := o.r.Milestone(ctx, project, v)
			if err != nil {
				return uuid.Nil, err
			}
			return m.Id, nil
		}},
		{flag: flagSprint, key: "sprint", none: valueNone, number: func(ctx context.Context, v string) (int64, error) {
			s, err := o.r.Sprint(ctx, project, v)
			if err != nil {
				return 0, err
			}
			return s.Number, nil
		}},
	}
}

// labelIDs resolves label references in project; none alone is no
// label.
func (o *opened) labelIDs(ctx context.Context, project uuid.UUID, values []string) ([]string, error) {
	ids := []string{}
	if len(values) == 1 && values[0] == valueNone {
		return ids, nil
	}
	for _, v := range values {
		l, err := o.r.Label(ctx, project, v)
		if err != nil {
			return nil, err
		}
		if id := l.ID.String(); !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// readDay reads a day flag: nil for none, midnight of the day otherwise,
// or the end of the day when end is true (--due-before).
func readDay(st *app.State, flag, value string, end bool) (*time.Time, error) {
	if value == valueNone && flag == flagDue {
		return nil, nil
	}
	t, err := when.DueDay(value, time.Now())
	if err != nil {
		return nil, app.UsageError{
			Err: st.Locale.Errorf("--%s takes a day, such as 2026-12-31, tomorrow, friday or +2w", flag),
		}
	}
	if end {
		t = t.AddDate(0, 0, 1).Add(-time.Second)
	}
	return &t, nil
}

// jsonBody is body as a request's JSON body.
func jsonBody(body any) (io.Reader, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}
