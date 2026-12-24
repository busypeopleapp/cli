package calendar

import (
	"context"
	"regexp"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// The flags of the calendars.
const (
	flagName        = "name"
	flagColor       = "color"
	flagDescription = "description"
	flagVisibility  = "visibility"
	flagShared      = "shared"
	flagMembersEdit = "members-can-edit"
	flagNoOverlap   = "no-overlap"

	public  = "public"
	private = "private"
)

// colorFormat is a color the server takes.
var colorFormat = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbShow,
		Usage:     loc.Get("Show a calendar, my default one without a name"),
		ArgsUsage: loc.Get("[calendar]"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 1 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			ref := cmd.Args().First()
			if ref == "" {
				ref = refs.DefaultCalendar
			}
			c, err := o.r.Calendar(ctx, ref)
			if err != nil {
				return err
			}
			return st.Printer.Object(c, o.fields(ctx, c))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteCalendars(st)}})
}

// fields are what a calendar shows; what only shared ones have is left
// out of the others.
func (o *opened) fields(ctx context.Context, c *api.CalendarsCalendarOutput) []output.Field {
	loc := o.st.Locale
	yesNo := func(is bool) string {
		if is {
			return loc.Get("yes")
		}
		return loc.Get("no")
	}
	visibility := loc.Get("private: others see when it is busy")
	if c.Visibility == api.CalendarsCalendarOutputVisibilityPublic {
		visibility = loc.Get("public: every member reads its events")
	}
	fields := []output.Field{
		{Label: loc.Get("Id"), Value: c.Id.String()},
		{Label: loc.Get("Name"), Value: o.r.CalendarName(*c)},
		{Label: loc.Get("Description"), Value: deref(c.Description)},
		{Label: loc.Get("Of"), Value: o.ownerOf(*c, o.owners(ctx, *c))},
		{Label: loc.Get("I can"), Value: o.can(*c)},
		{Label: loc.Get("Visibility"), Value: visibility},
		{Label: loc.Get("Color"), Value: color(*c)},
		{Label: loc.Get("In my list"), Value: yesNo(c.Subscribed)},
		{Label: loc.Get("Hidden"), Value: yesNo(c.Hidden)},
	}
	if c.Kind == api.Shared {
		fields = append(fields,
			output.Field{Label: loc.Get("Members can edit"), Value: yesNo(c.MembersCanEdit)},
			output.Field{Label: loc.Get("Refuses overlaps"), Value: yesNo(c.NoOverlap)},
		)
	}
	return fields
}

func createCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbCreate,
		Aliases:   []string{"new"},
		Usage:     loc.Get("Create a calendar of mine, or a shared one"),
		ArgsUsage: loc.Get("<name>"),
		Description: loc.Get(
			"A calendar of mine is private unless --visibility says otherwise; 10 at most, the default one included. --shared creates one of the workspace, public by default, such as a meeting room's: workspace admins only.",
		),
		Flags: append([]cli.Flag{
			&cli.BoolFlag{Name: flagShared, Usage: loc.Get("creates a shared calendar of the workspace")},
		}, settingFlags(st)...),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Name"), Required: true},
				app.Field{Title: loc.Get("Who reads its events"), Flag: flagVisibility, Choices: []tui.Option[string]{
					{Label: loc.Get("only me: others see when I am busy"), Value: private},
					{Label: loc.Get("every member"), Value: public},
				}},
			)
			if err != nil {
				return err
			}
			if len(args) != 1 {
				return usage(st, cmd)
			}
			if err = checkSettings(st, cmd, cmd.Bool(flagShared)); err != nil {
				return err
			}
			body := api.CalendarsPostCalendarInput{
				Name: args[0], Color: text(cmd, flagColor), Description: text(cmd, flagDescription),
				MembersCanEdit: boolean(cmd, flagMembersEdit), NoOverlap: boolean(cmd, flagNoOverlap),
				Shared: boolean(cmd, flagShared),
			}
			if cmd.IsSet(flagVisibility) {
				body.Visibility = new(api.CalendarsPostCalendarInputVisibility(cmd.String(flagVisibility)))
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.r.Client().CalendarsPostWithResponse(ctx,
				&api.CalendarsPostParams{XBusypeopleWorkspace: o.r.Workspace()}, body)
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(res.JSON201, loc.Get("calendar %s created", o.r.CalendarName(*res.JSON201)))
		},
	}, settingCompletion())
}

func updateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	cmd := onCalendar(st, &cli.Command{
		Name:    "update",
		Aliases: []string{"edit"},
		Usage:   loc.Get("Change a calendar, for everyone"),
		Description: loc.Get(
			"Only the flags given change; an empty text clears it. For my calendars, and the shared ones for the workspace admins. bp calendar display --color changes a color for me only.",
		),
		Flags: append([]cli.Flag{
			&cli.StringFlag{Name: flagName, Usage: loc.Get("its new `name`")},
		}, settingFlags(st)...),
	}, refs.CompleteCalendars(st),
		func(ctx context.Context, cmd *cli.Command, o *opened, c *api.CalendarsCalendarOutput) error {
			if err := checkSettings(st, cmd, c.Kind == api.Shared); err != nil {
				return err
			}
			body := api.CalendarsPatchCalendarInput{
				Name: text(cmd, flagName), Color: text(cmd, flagColor), Description: text(cmd, flagDescription),
				MembersCanEdit: boolean(cmd, flagMembersEdit), NoOverlap: boolean(cmd, flagNoOverlap),
			}
			if cmd.IsSet(flagVisibility) {
				body.Visibility = new(api.CalendarsPatchCalendarInputVisibility(cmd.String(flagVisibility)))
			}
			if body == (api.CalendarsPatchCalendarInput{}) {
				return app.UsageError{
					Err: loc.Errorf("nothing to change: give one of the flags of bp calendar update --help"),
				}
			}
			res, err := o.r.Client().CalendarsIdPatchWithResponse(ctx, c.Id,
				&api.CalendarsIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()}, body)
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("calendar %s changed", o.r.CalendarName(*res.JSON200)))
		})
	spec := settingCompletion()
	spec.Args = []complete.Func{refs.CompleteCalendars(st)}
	return complete.Set(cmd, spec)
}

func deleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onCalendar(st, &cli.Command{
		Name:        verbDelete,
		Aliases:     []string{aliasRm},
		Usage:       loc.Get("Delete a calendar, with its events"),
		Description: loc.Get("My default calendar can't be deleted. Asks first (--yes in scripts)."),
	}, refs.CompleteCalendars(st),
		func(ctx context.Context, _ *cli.Command, o *opened, c *api.CalendarsCalendarOutput) error {
			name := o.r.CalendarName(*c)
			if err := st.Confirm(ctx, loc.Get("Delete the calendar %s, with all its events?", name)); err != nil {
				return err
			}
			if _, err := o.r.Client().CalendarsIdDeleteWithResponse(ctx, c.Id,
				&api.CalendarsIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(c, loc.Get("calendar %s deleted", name))
		})
}

func displayCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onCalendar(st, &cli.Command{
		Name:        "display",
		Usage:       loc.Get("Show a calendar in my views, in a color of mine if I want"),
		Description: loc.Get("One that is not in my list is added to it."),
		Flags: []cli.Flag{&cli.StringFlag{
			Name:  flagColor,
			Usage: loc.Get("shows it in this `color` for me only, such as #0a6cb0; empty: the calendar's"),
		}},
	}, refs.CompleteCalendars(st),
		func(ctx context.Context, cmd *cli.Command, o *opened, c *api.CalendarsCalendarOutput) error {
			own := c.PrefColor
			if cmd.IsSet(flagColor) {
				if err := checkColor(st, cmd); err != nil {
					return err
				}
				own = new(cmd.String(flagColor))
			}
			return o.prefer(ctx, c, api.CalendarsPutPrefsInput{Color: own},
				loc.Get("%s shows in your views", o.r.CalendarName(*c)))
		})
}

func hideCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onCalendar(st, &cli.Command{
		Name:  "hide",
		Usage: loc.Get("Hide a calendar from my views; it stays in my list"),
	}, refs.CompleteCalendars(st),
		func(ctx context.Context, _ *cli.Command, o *opened, c *api.CalendarsCalendarOutput) error {
			// The color goes with it: the route sets both.
			return o.prefer(ctx, c, api.CalendarsPutPrefsInput{Hidden: true, Color: c.PrefColor},
				loc.Get("%s hidden from your views", o.r.CalendarName(*c)))
		})
}

func (o *opened) prefer(
	ctx context.Context,
	c *api.CalendarsCalendarOutput,
	prefs api.CalendarsPutPrefsInput,
	done string,
) error {
	res, err := o.r.Client().CalendarsIdPrefsPutWithResponse(ctx, c.Id,
		&api.CalendarsIdPrefsPutParams{XBusypeopleWorkspace: o.r.Workspace()}, prefs)
	if err != nil {
		return o.st.APIError(o.ws, err)
	}
	return o.st.Printer.Message(res.JSON200, done)
}

func subscribeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onCalendar(st, &cli.Command{
		Name:  "subscribe",
		Usage: loc.Get("Add a shared calendar, or another member's, to my list"),
		Description: loc.Get(
			"A shared calendar by its name; another member's by its id, which bp calendar ls --member gives.",
		),
	}, refs.CompleteSharedCalendars(st),
		func(ctx context.Context, _ *cli.Command, o *opened, c *api.CalendarsCalendarOutput) error {
			res, err := o.r.Client().CalendarsIdSubscriptionPutWithResponse(ctx, c.Id,
				&api.CalendarsIdSubscriptionPutParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("%s added to your calendars", o.r.CalendarName(*c)))
		})
}

func unsubscribeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onCalendar(st, &cli.Command{
		Name:  "unsubscribe",
		Usage: loc.Get("Take a calendar out of my list"),
		Description: loc.Get(
			"Its color of mine goes too. My own calendars stay, as the shared ones I manage do: hide them instead.",
		),
	}, refs.CompleteCalendars(st),
		func(ctx context.Context, _ *cli.Command, o *opened, c *api.CalendarsCalendarOutput) error {
			if _, err := o.r.Client().CalendarsIdSubscriptionDeleteWithResponse(ctx, c.Id,
				&api.CalendarsIdSubscriptionDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(c, loc.Get("%s taken out of your calendars", o.r.CalendarName(*c)))
		})
}

// settingFlags are the flags create and update share.
func settingFlags(st *app.State) []cli.Flag {
	loc := st.Locale
	return []cli.Flag{
		&cli.StringFlag{Name: flagDescription, Usage: loc.Get("its `description`, up to 1000 characters")},
		&cli.StringFlag{Name: flagColor, Usage: loc.Get("its `color`, such as #0a6cb0")},
		&cli.StringFlag{
			Name:  flagVisibility,
			Usage: loc.Get("`who` reads its events: public (every member) or private (others see when it is busy)"),
		},
		&cli.BoolFlag{
			Name:  flagMembersEdit,
			Usage: loc.Get("shared: lets every member change its events (=false: no longer)"),
		},
		&cli.BoolFlag{
			Name:  flagNoOverlap,
			Usage: loc.Get("shared: refuses busy events that overlap (=false: no longer)"),
		},
	}
}

func settingCompletion() complete.Spec {
	return complete.Spec{Flags: map[string]complete.Func{flagVisibility: complete.Words(public, private)}}
}

// checkSettings refuses the wrong values of settingFlags before anything
// is sent.
func checkSettings(st *app.State, cmd *cli.Command, shared bool) error {
	loc := st.Locale
	if v := cmd.String(flagVisibility); cmd.IsSet(flagVisibility) && v != public && v != private {
		return app.UsageError{Err: loc.Errorf("--visibility takes public or private")}
	}
	if !shared && (cmd.IsSet(flagMembersEdit) || cmd.IsSet(flagNoOverlap)) {
		return app.UsageError{Err: loc.Errorf("--members-can-edit and --no-overlap are for shared calendars")}
	}
	return checkColor(st, cmd)
}

func checkColor(st *app.State, cmd *cli.Command) error {
	if c := cmd.String(flagColor); c != "" && !colorFormat.MatchString(c) {
		return app.UsageError{Err: st.Locale.Errorf("--color takes a color such as #0a6cb0")}
	}
	return nil
}

// text is the value of a flag, nil when it is not given.
func text(cmd *cli.Command, name string) *string {
	if !cmd.IsSet(name) {
		return nil
	}
	return new(strings.TrimSpace(cmd.String(name)))
}

func boolean(cmd *cli.Command, name string) *bool {
	if !cmd.IsSet(name) {
		return nil
	}
	return new(cmd.Bool(name))
}
