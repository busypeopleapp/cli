package projects

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/refs"
)

// flagDryRun shows what move and inherit would do.
const flagDryRun = "dry-run"

func moveCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "move",
		Aliases:   []string{"mv"},
		Usage:     loc.Get("Move a project to a group, or out of its group with none"),
		ArgsUsage: loc.Get("<project> <group|none>"),
		Description: loc.Get(
			"bp checks the move first and says what it changes: who joins or leaves the project, the label categories matched or copied, the task statuses copied or replaced. It asks before anyone or anything is lost (--yes in plain and JSON modes); --dry-run only says. Label conflicts stop the move (exit 6).",
		),
		Flags: []cli.Flag{&cli.BoolFlag{Name: flagDryRun, Usage: loc.Get("only say what it would change")}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, p, err := openProject(ctx, st, cmd, 2)
			if err != nil {
				return err
			}
			body := api.ProjectsMoveInput{}
			if ref := cmd.Args().Get(1); ref != groupNone {
				g, errGroup := r.ProjectGroup(ctx, ref)
				if errGroup != nil {
					return errGroup
				}
				body.Group = &g.Id
			}
			out, done, err := checked(ctx, st, cmd.Bool(flagDryRun),
				func(dryRun bool) (*api.ProjectsMoveOutput, error) {
					res, errMove := r.Client().ProjectsIdMovePostWithResponse(ctx, p.Id, &api.ProjectsIdMovePostParams{
						XBusypeopleWorkspace: r.Workspace(), DryRun: &dryRun,
					}, body)
					if errMove != nil {
						return nil, st.APIError(ws, errMove)
					}
					return res.JSON200, nil
				},
				func(m *api.ProjectsMoveOutput) ([]string, bool, error) {
					if len(m.Conflicts) > 0 {
						return nil, false, exitcode.New(exitcode.Conflict,
							loc.Errorf("%s can't move:\n%s", p.Name, conflicts(st, m.Conflicts)))
					}
					lines, losses := moveChanges(st, m)
					return lines, losses, nil
				},
				loc.Get("Moving %s would:", p.Name), loc.Get("Move %s?", p.Name))
			if err != nil || !done {
				return err
			}
			return st.Printer.Message(out, loc.Get("project %s moved", p.Name))
		},
	}, complete.Spec{Args: []complete.Func{
		refs.CompleteProjects(st),
		complete.Union(complete.Words(groupNone), refs.CompleteProjectGroups(st)),
	}})
}

func inheritCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "inherit",
		Usage:     loc.Get("Use the group's task statuses (on), or a copy of them as the project's own (off)"),
		ArgsUsage: loc.Get("<project> <on|off>"),
		Description: loc.Get(
			"On, the project's own statuses go and its tasks in one go back to to do: bp says which first and asks (--yes in plain and JSON modes). Off, the project keeps a copy of the group's statuses; no task changes. --dry-run only says.",
		),
		Flags: []cli.Flag{&cli.BoolFlag{Name: flagDryRun, Usage: loc.Get("only say what it would change")}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			inherit := cmd.Args().Get(1) == "on"
			if !inherit && cmd.Args().Get(1) != "off" {
				return usage(st, cmd)
			}
			ws, r, p, err := openProject(ctx, st, cmd, 2)
			if err != nil {
				return err
			}
			out, done, err := checked(ctx, st, cmd.Bool(flagDryRun),
				func(dryRun bool) (*api.ProjectsSwitchStatusesOutput, error) {
					res, errSwitch := r.Client().ProjectsIdStatusesInheritancePutWithResponse(ctx, p.Id,
						&api.ProjectsIdStatusesInheritancePutParams{
							XBusypeopleWorkspace: r.Workspace(),
							DryRun:               &dryRun,
						},
						api.ProjectsSwitchStatusesInput{Inherit: &inherit})
					if errSwitch != nil {
						return nil, st.APIError(ws, errSwitch)
					}
					return res.JSON200, nil
				},
				func(o *api.ProjectsSwitchStatusesOutput) ([]string, bool, error) {
					if o.Statuses == nil {
						return nil, false, nil
					}
					s := o.Statuses
					lines, losses := statusChanges(st, string(s.Kind), s.Removed, s.TasksReset, len(s.BoardsReset))
					return lines, losses, nil
				},
				loc.Get("Switching %s would:", p.Name), loc.Get("Switch %s?", p.Name))
			switch {
			case err != nil:
				return err
			case !done && out != nil:
				return st.Printer.Message(out, loc.Get("nothing to change: %s is already so", p.Name))
			case !done:
				return nil
			case inherit:
				return st.Printer.Message(out, loc.Get("project %s uses its group's task statuses", p.Name))
			default:
				return st.Printer.Message(out, loc.Get("project %s has its own task statuses", p.Name))
			}
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st), complete.Words("on", "off")}})
}

// checked calls call as a dry run first, and describe says what it would
// change. With dryRun, it says so under heading and stops: (nil, false).
// When describe has nothing to say, it stops too: (the check, false).
// Otherwise it asks question first when something is lost, then calls
// call for real: (its answer, true).
func checked[T any](
	ctx context.Context, st *app.State, dryRun bool,
	call func(dryRun bool) (*T, error), describe func(*T) ([]string, bool, error),
	heading, question string,
) (*T, bool, error) {
	check, err := call(true)
	if err != nil {
		return nil, false, err
	}
	lines, losses, err := describe(check)
	switch {
	case err != nil:
		return nil, false, err
	case lines == nil:
		return check, false, nil
	case dryRun:
		return nil, false, st.Printer.Message(check, strings.Join(append([]string{heading}, lines...), "\n"))
	}
	if losses {
		if err = st.Confirm(ctx, strings.Join(append(lines, question), "\n")); err != nil {
			return nil, false, err
		}
	}
	out, err := call(false)
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

// moveChanges describes what a move does, one line each, and whether
// anyone or anything is lost.
func moveChanges(st *app.State, m *api.ProjectsMoveOutput) ([]string, bool) {
	loc := st.Locale
	var lines []string
	add := func(line string, people []api.ProjectsMovedMemberOutput) {
		if len(people) > 0 {
			lines = append(lines, line+" "+names(people))
		}
	}
	add(loc.Get("- join the project:"), m.MembersGained)
	add(loc.Get("- leave the project:"), m.MembersLost)
	add(loc.Get("- become admins:"), m.AdminsGained)
	add(loc.Get("- stop being admins:"), m.AdminsLost)
	if m.SelfLosesAccess {
		lines = append(lines, loc.Get("- you lose access to the project"))
	} else if m.SelfLosesAdmin {
		lines = append(lines, loc.Get("- you stop being an admin of the project"))
	}
	for _, c := range m.Categories {
		if c.Action == api.ProjectsMovedCategoryOutputActionCopied {
			lines = append(lines, loc.Get("- the label category %s is copied into the project", c.Name))
		} else {
			lines = append(lines, loc.Get("- the label category %s becomes the new group's", c.Name))
		}
	}
	losses := len(m.MembersLost) > 0 || len(m.AdminsLost) > 0 || m.SelfLosesAccess || m.SelfLosesAdmin
	if s := m.Statuses; s != nil {
		changes, lost := statusChanges(st, string(s.Kind), s.Removed, s.TasksReset, len(s.BoardsReset))
		lines, losses = append(lines, changes...), losses || lost
	}
	if len(lines) == 0 {
		lines = append(lines, loc.Get("- nothing else changes"))
	}
	return lines, losses
}

// statusChanges describes what happens to a project's task statuses, and
// whether any are lost.
func statusChanges(st *app.State, kind string, removed []string, tasks int64, boards int) ([]string, bool) {
	loc := st.Locale
	if kind == string(api.ProjectsSwitchStatusesOutputStatusesKindCopied) {
		return []string{loc.Get("- the project keeps a copy of its group's task statuses; no task changes")}, false
	}
	lines := []string{loc.Get("- the project uses the new group's task statuses")}
	if len(removed) > 0 {
		lines = append(lines, loc.Get("- its own statuses go: %s", strings.Join(removed, ", ")))
	}
	if tasks > 0 {
		lines = append(
			lines,
			loc.GetN("- %d task goes back to to do", "- %d tasks go back to to do", int(tasks), tasks),
		)
	}
	if boards > 0 {
		lines = append(
			lines,
			loc.GetN("- %d board shows every status again", "- %d boards show every status again", boards, boards),
		)
	}
	return lines, len(removed) > 0 || tasks > 0
}

// conflicts describes the label conflicts that stop a move.
func conflicts(st *app.State, list []api.ProjectsMoveConflictOutput) string {
	loc := st.Locale
	lines := make([]string, len(list))
	for i, c := range list {
		what := strings.Join(c.Names, ", ")
		switch c.Code {
		case api.ProjectsMoveConflictOutputCodeCategoryNameUsed:
			lines[i] = loc.Get("- the group already has label categories named %s", what)
		case api.ProjectsMoveConflictOutputCodeShortNameUsed:
			lines[i] = loc.Get("- the group already uses the short names of %s", what)
		case api.ProjectsMoveConflictOutputCodeValueMissing:
			lines[i] = loc.Get("- the group's categories lack the values %s", what)
		case api.ProjectsMoveConflictOutputCodeSingleValue:
			lines[i] = loc.Get("- tasks have several values of %s, which take one in the group", what)
		default:
			lines[i] = "- " + string(c.Code) + ": " + what
		}
	}
	return strings.Join(lines, "\n")
}

// names lists people by email.
func names(people []api.ProjectsMovedMemberOutput) string {
	list := make([]string, len(people))
	for i, m := range people {
		list[i] = m.Email
	}
	return strings.Join(list, ", ")
}
