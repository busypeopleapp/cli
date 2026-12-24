package projects

import (
	"context"
	"slices"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/oapi-codegen/runtime/types"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// The flags of bp p create and update.
const (
	flagName           = "name"
	flagSlug           = "slug"
	flagDescription    = "description"
	flagIcon           = "icon"
	flagPrivate        = "private"
	flagMilestones     = "milestones"
	flagSprints        = "sprints"
	flagSprintStartDay = "sprint-start-day"
	flagSprintLength   = "sprint-length"
	flagSprintBegin    = "sprint-begin"
	flagAdmin          = "admin"
	flagMember         = "member"
)

// weekdays are the values of --sprint-start-day.
var weekdays = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

func createCommand(st *app.State) *cli.Command {
	loc := st.Locale
	flags := append([]cli.Flag{
		&cli.StringFlag{
			Name:    flagGroup,
			Aliases: []string{"g"},
			Usage: loc.Get(
				"the project `group` to create it in: its members, admins and labels become the project's",
			),
		},
		&cli.StringSliceFlag{Name: flagAdmin, Usage: loc.Get("a `member` to make an admin, repeatable")},
		&cli.StringSliceFlag{Name: flagMember, Usage: loc.Get("a `member` to add, repeatable")},
	}, projectFlags(st, false)...)
	return complete.Set(&cli.Command{
		Name:      verbCreate,
		Aliases:   []string{verbAdd},
		Usage:     loc.Get("Create a project"),
		ArgsUsage: loc.Get("<name>"),
		Description: loc.Get(
			"The server makes its slug from the name; bp p update --slug changes it. Outside a group, workspace admins create projects; in a group, its admins too. --sprints needs the three sprint settings.",
		),
		Flags:  flags,
		Action: func(ctx context.Context, cmd *cli.Command) error { return runCreate(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{
		flagGroup:          refs.CompleteProjectGroups(st),
		flagAdmin:          refs.CompleteMembers(st),
		flagMember:         refs.CompleteMembers(st),
		flagSprintStartDay: complete.Words(weekdays...),
	}})
}

// runCreate is bp p create.
func runCreate(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	args, err := st.Args(ctx, cmd, projectForm(st)...)
	if err != nil {
		return err
	}
	if len(args) != 1 {
		return usage(st, cmd)
	}
	ws, r, err := open(ctx, st)
	if err != nil {
		return err
	}
	body := api.ProjectsPostInput{Name: args[0]}
	if ref := cmd.String(flagGroup); ref != "" {
		g, errGroup := r.ProjectGroup(ctx, ref)
		if errGroup != nil {
			return errGroup
		}
		body.Group = &g.Id
	}
	if body.Admins, err = memberIDs(ctx, r, cmd.StringSlice(flagAdmin)); err != nil {
		return err
	}
	if body.Members, err = memberIDs(ctx, r, cmd.StringSlice(flagMember)); err != nil {
		return err
	}
	var settings projectSettings
	if err = settings.read(st, cmd); err != nil {
		return err
	}
	body.Description, body.LucideIcon, body.Private = settings.description, settings.icon, settings.private
	body.MilestonesEnabled, body.SprintsEnabled = settings.milestones, settings.sprints
	body.SprintLengthDays, body.SprintBeginDate = settings.length, settings.begin
	if settings.startDay != nil {
		body.SprintStartDay = new(api.ProjectsPostInputSprintStartDay(*settings.startDay))
	}
	res, err := r.Client().ProjectsPostWithResponse(
		ctx, &api.ProjectsPostParams{XBusypeopleWorkspace: r.Workspace()}, body)
	if err != nil {
		return st.APIError(ws, err)
	}
	p := res.JSON201
	return st.Printer.Message(p, loc.Get("project %s created (%s)", p.Name, p.Slug))
}

// projectForm is the form of bp p create run without arguments, in
// interactive mode.
func projectForm(st *app.State) []app.Field {
	loc := st.Locale
	return []app.Field{
		{Title: loc.Get("Name"), Required: true},
		{Title: loc.Get("Description (optional)"), Flag: flagDescription},
		{
			Title: loc.Get("Project group (optional)"), Flag: flagGroup,
			Complete: refs.CompleteProjectGroups(st),
		},
		{Title: loc.Get("Who sees it"), Flag: flagPrivate, Choices: []tui.Option[string]{
			{Label: loc.Get("every member of the workspace (or of its group)"), Value: "false"},
			{Label: loc.Get("only its members and the admins"), Value: "true"},
		}},
	}
}

func updateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "update",
		Aliases:   []string{"edit"},
		Usage:     loc.Get("Change a project"),
		ArgsUsage: loc.Get("<project>"),
		Description: loc.Get(
			"Only the flags given change. Turning milestones or sprints off hides them without deleting anything; a new sprint length or first day moves the dates of every sprint. bp p move changes its group.",
		),
		Flags: projectFlags(st, true),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			var settings projectSettings
			if err := settings.read(st, cmd); err != nil {
				return err
			}
			body := api.ProjectsPatchIDInput{
				Description: settings.description, LucideIcon: settings.icon, Private: settings.private,
				MilestonesEnabled: settings.milestones, SprintsEnabled: settings.sprints,
				SprintLengthDays: settings.length, SprintBeginDate: settings.begin,
			}
			if settings.startDay != nil {
				body.SprintStartDay = new(api.ProjectsPatchIDInputSprintStartDay(*settings.startDay))
			}
			if cmd.IsSet(flagName) {
				body.Name, settings.changed = new(cmd.String(flagName)), true
			}
			if cmd.IsSet(flagSlug) {
				body.Slug, settings.changed = new(cmd.String(flagSlug)), true
			}
			if !settings.changed {
				return app.UsageError{Err: loc.Errorf("nothing to change: give one of the flags of bp p update --help")}
			}
			ws, r, p, err := openProject(ctx, st, cmd, 1)
			if err != nil {
				return err
			}
			res, err := r.Client().ProjectsIdPatchWithResponse(
				ctx, p.Id, &api.ProjectsIdPatchParams{XBusypeopleWorkspace: r.Workspace()}, body)
			if err != nil {
				return st.APIError(ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("project %s changed", res.JSON200.Name))
		},
	}, complete.Spec{
		Args:  []complete.Func{refs.CompleteProjects(st)},
		Flags: map[string]complete.Func{flagSprintStartDay: complete.Words(weekdays...)},
	})
}

// projectFlags are the flags create and update share; update adds --name
// and --slug.
func projectFlags(st *app.State, update bool) []cli.Flag {
	loc := st.Locale
	var flags []cli.Flag
	if update {
		flags = append(flags,
			&cli.StringFlag{Name: flagName, Usage: loc.Get("the new `name`")},
			&cli.StringFlag{Name: flagSlug, Usage: loc.Get("the new `slug`: lowercase letters, digits and hyphens")},
		)
	}
	return append(
		flags,
		&cli.StringFlag{Name: flagDescription, Usage: loc.Get("its `description`; empty removes it")},
		&cli.StringFlag{Name: flagIcon, Usage: loc.Get("its Lucide icon `name`, such as folder; empty removes it")},
		&cli.BoolFlag{Name: flagPrivate, Usage: loc.Get("seen only by its members, or open with --private=false")},
		&cli.BoolFlag{Name: flagMilestones, Usage: loc.Get("milestones on, or off with --milestones=false")},
		&cli.BoolFlag{Name: flagSprints, Usage: loc.Get("sprints on, or off with --sprints=false")},
		&cli.StringFlag{
			Name:  flagSprintStartDay,
			Usage: loc.Get("the `day` of the week sprints start on, such as monday"),
		},
		&cli.IntFlag{Name: flagSprintLength, Usage: loc.Get("the length of a sprint, in `days` (1 to 365)")},
		&cli.StringFlag{
			Name:  flagSprintBegin,
			Usage: loc.Get("the first day of sprint 1 (`YYYY-MM-DD`), on the start day"),
		},
	)
}

// projectSettings are the values of projectFlags.
type projectSettings struct {
	description, icon, startDay  *string
	private, milestones, sprints *bool
	length                       *int32
	begin                        *types.Date
	// changed tells whether any flag is set.
	changed bool
}

// read reads the flags of cmd that are set.
func (s *projectSettings) read(st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	str := func(name string) *string {
		if !cmd.IsSet(name) {
			return nil
		}
		s.changed = true
		return new(cmd.String(name))
	}
	boolean := func(name string) *bool {
		if !cmd.IsSet(name) {
			return nil
		}
		s.changed = true
		return new(cmd.Bool(name))
	}
	s.description, s.icon, s.startDay = str(flagDescription), str(flagIcon), str(flagSprintStartDay)
	s.private, s.milestones, s.sprints = boolean(flagPrivate), boolean(flagMilestones), boolean(flagSprints)
	if s.startDay != nil && !slices.Contains(weekdays, *s.startDay) {
		return app.UsageError{Err: loc.Errorf("--sprint-start-day takes a day of the week, such as monday")}
	}
	if cmd.IsSet(flagSprintLength) {
		n := cmd.Int(flagSprintLength)
		if n < 1 || n > 365 {
			return app.UsageError{Err: loc.Errorf("--sprint-length takes 1 to 365 days")}
		}
		s.length, s.changed = new(int32(n)), true
	}
	if v := str(flagSprintBegin); v != nil {
		day, err := time.Parse(time.DateOnly, *v)
		if err != nil {
			return app.UsageError{Err: loc.Errorf("--sprint-begin takes a date, such as 2026-01-05")}
		}
		s.begin = &types.Date{Time: day}
	}
	return nil
}

// memberIDs resolves members; nil for none.
func memberIDs(ctx context.Context, r *refs.Resolver, refList []string) (*[]uuid.UUID, error) {
	if len(refList) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(refList))
	for i, ref := range refList {
		m, err := r.Member(ctx, ref)
		if err != nil {
			return nil, err
		}
		ids[i] = m.ID
	}
	return &ids, nil
}
