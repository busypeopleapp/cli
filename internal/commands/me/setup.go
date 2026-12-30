package me

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
)

const (
	flagSkip    = "skip"
	flagUnskip  = "unskip"
	flagDismiss = "dismiss"
	flagReset   = "reset"
)

func setupCommand(st *app.State) *cli.Command {
	loc := st.Locale
	completeSteps := func(context.Context, *cli.Command) ([]complete.Value, error) {
		values := make([]complete.Value, len(steps))
		for i, key := range steps {
			values[i] = complete.Value{Value: key, Description: stepName(st, key)}
		}
		return values, nil
	}
	return complete.Set(&cli.Command{
		Name:  "setup",
		Usage: loc.Get("Show what is left to set up for me in this workspace"),
		Description: loc.Get(
			"The checklist of the web app's home, each step read from what I did. One change at a time: skip a step, bring it back, hide the checklist (--dismiss=false shows it again), or start it over.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagSkip, Usage: loc.Get("skips this `step`")},
			&cli.StringFlag{Name: flagUnskip, Usage: loc.Get("brings this skipped `step` back")},
			&cli.BoolFlag{Name: flagDismiss, Usage: loc.Get("hides the checklist")},
			&cli.BoolFlag{Name: flagReset, Usage: loc.Get("starts the checklist over")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			change, changes := setupChange(cmd)
			if changes > 1 {
				return app.UsageError{Err: loc.Errorf("one change at a time: --skip, --unskip, --dismiss or --reset")}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			if changes == 0 {
				res, errGet := o.c.UsersMeOnboardingGetWithResponse(ctx,
					&api.UsersMeOnboardingGetParams{XBusypeopleWorkspace: o.r.Workspace()})
				if errGet != nil {
					return st.APIError(o.ws, errGet)
				}
				return showSetup(ctx, st, res.JSON200)
			}
			res, err := o.c.UsersMeOnboardingPatchWithResponse(ctx,
				&api.UsersMeOnboardingPatchParams{XBusypeopleWorkspace: o.r.Workspace()}, change)
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("checklist changed"))
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagSkip: completeSteps, flagUnskip: completeSteps}})
}

// setupChange is the change the flags ask for, and how many there are.
func setupChange(cmd *cli.Command) (api.UsersPatchOnboardingInput, int) {
	var in api.UsersPatchOnboardingInput
	n := 0
	if cmd.IsSet(flagSkip) {
		in.Skip = new(cmd.String(flagSkip))
		n++
	}
	if cmd.IsSet(flagUnskip) {
		in.Unskip = new(cmd.String(flagUnskip))
		n++
	}
	if cmd.IsSet(flagDismiss) {
		in.Dismiss = new(cmd.Bool(flagDismiss))
		n++
	}
	if cmd.Bool(flagReset) {
		in.Reset = new(true)
		n++
	}
	return in, n
}

func showSetup(ctx context.Context, st *app.State, list *api.UsersOnboardingOutput) error {
	loc := st.Locale
	switch list.State {
	case "completed":
		if err := st.Printer.Notice(loc.Get("Everything is set up, or skipped.")); err != nil {
			return err
		}
	case "dismissed":
		if err := st.Printer.Notice(loc.Get("The checklist is hidden: --dismiss=false shows it again.")); err != nil {
			return err
		}
	case "active":
	}
	w := st.Printer.List(loc.Get("STEP"), loc.Get("WHAT"), loc.Get("STATUS"), loc.Get("SINCE"))
	for _, s := range list.Steps {
		status, since := loc.Get("to do"), s.DoneAt
		switch s.Status {
		case "done":
			status = loc.Get("done")
		case "skipped":
			status, since = loc.Get("skipped"), s.SkippedAt
		case "todo":
		}
		when := ""
		if since != nil {
			when = conversation.Moment(loc, *since)
		}
		if err := w.Add(s, s.Key, stepName(st, s.Key), status, when); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

const (
	stepProfile     = "profile"
	stepTimeZone    = "time_zone"
	stepEncryption  = "encryption"
	stepCalls       = "calls"
	stepPalette     = "palette"
	stepProjects    = "projects"
	stepCalendarApp = "calendar_app"
	stepHello       = "hello"
)

var steps = []string{
	stepProfile, stepTimeZone, stepEncryption, stepCalls, stepPalette, stepProjects, stepCalendarApp, stepHello,
}

// stepName says what a step is, and the command that does it when there is
// one.
func stepName(st *app.State, key string) string {
	loc := st.Locale
	switch key {
	case stepProfile:
		return loc.Get("My name")
	case stepTimeZone:
		return loc.Get("My time zone (bp me update --timezone)")
	case stepEncryption:
		return loc.Get("End-to-end encryption (bp e2ee setup)")
	case stepCalls:
		return loc.Get("Camera, microphone and speaker, in an app")
	case stepPalette:
		return loc.Get("The command palette, in the web app")
	case stepProjects:
		return loc.Get("A first project (bp projects ls)")
	case stepCalendarApp:
		return loc.Get("A calendar app (bp cal app-passwords add)")
	case stepHello:
		return loc.Get("A first message in a channel (bp messages send)")
	default:
		return key
	}
}
