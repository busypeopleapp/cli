package notifications

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
)

// The flags of bp n email set.
const (
	flagDigest = "digest"
	flagAt     = "at"
	flagPerDay = "per-day"
)

// The email digest's modes.
var digestModes = []string{
	string(api.NotificationsPutEmailPrefsInputModeDaily),
	string(api.NotificationsPutEmailPrefsInputModeBatched),
	string(api.NotificationsPutEmailPrefsInputModeOff),
}

// clock is a time of day, HH:MM.
var clock = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// maxPerDay is the most batched emails a day.
const maxPerDay = 24

func emailCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "email",
		Usage: loc.Get("The email digest of my unread notifications"),
		Description: loc.Get(
			"daily sends one email a day at a time of yours (08:00 by default); batched sends up to a number of emails a day (4 by default), none while you are online; off sends none.",
		),
		Commands: []*cli.Command{emailGetCommand(st), emailSetCommand(st)},
	}
}

func emailGetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "get",
		Aliases: []string{"show"},
		Usage:   loc.Get("Show how my unread notifications are emailed"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 0 {
				return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			prefs, err := o.emailPrefs(ctx, st)
			if err != nil {
				return err
			}
			return st.Printer.Object(prefs, prefsFields(st, prefs))
		},
	}
}

func emailSetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:  "set",
		Usage: loc.Get("Change how my unread notifications are emailed"),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagDigest, Usage: loc.Get("the digest's `mode`: daily, batched or off")},
			&cli.StringFlag{Name: flagAt, Usage: loc.Get("when the daily email goes, as `HH:MM` in my time zone")},
			&cli.IntFlag{Name: flagPerDay, Usage: loc.Get("the most batched emails a `day`, 1 to 24")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return runEmailSet(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{flagDigest: complete.Static(
		complete.Value{Value: digestModes[0], Description: loc.Get("one email a day")},
		complete.Value{Value: digestModes[1], Description: loc.Get("a few emails a day, none while online")},
		complete.Value{Value: digestModes[2], Description: loc.Get("no email")},
	)}})
}

func runEmailSet(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() != 0 {
		return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
	}
	if !cmd.IsSet(flagDigest) && !cmd.IsSet(flagAt) && !cmd.IsSet(flagPerDay) {
		return app.UsageError{Err: loc.Errorf("give --digest, --at or --per-day")}
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	prefs, err := o.emailPrefs(ctx, st)
	if err != nil {
		return err
	}
	in := api.NotificationsPutEmailPrefsInput{
		Mode:          api.NotificationsPutEmailPrefsInputMode(prefs.Mode),
		DailyTime:     prefs.DailyTime,
		BatchedPerDay: prefs.BatchedPerDay,
	}
	if cmd.IsSet(flagDigest) {
		in.Mode = api.NotificationsPutEmailPrefsInputMode(cmd.String(flagDigest))
		if !in.Mode.Valid() {
			return app.UsageError{Err: loc.Errorf("--digest takes daily, batched or off")}
		}
	}
	if cmd.IsSet(flagAt) {
		if in.DailyTime = cmd.String(flagAt); !clock.MatchString(in.DailyTime) {
			return app.UsageError{Err: loc.Errorf("--at takes a time of day, such as 08:30")}
		}
	}
	if cmd.IsSet(flagPerDay) {
		if in.BatchedPerDay = int64(cmd.Int(flagPerDay)); in.BatchedPerDay < 1 || in.BatchedPerDay > maxPerDay {
			return app.UsageError{Err: loc.Errorf("--per-day takes a number from 1 to 24")}
		}
	}
	res, err := o.c.NotificationsEmailPutWithResponse(ctx,
		&api.NotificationsEmailPutParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
	if err != nil {
		return o.mailingError(st, err)
	}
	return st.Printer.Object(res.JSON200, prefsFields(st, *res.JSON200))
}

// emailPrefs reads the email digest preferences.
func (o *opened) emailPrefs(ctx context.Context, st *app.State) (api.NotificationsEmailPrefsOutput, error) {
	res, err := o.c.NotificationsEmailGetWithResponse(ctx,
		&api.NotificationsEmailGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return api.NotificationsEmailPrefsOutput{}, o.mailingError(st, err)
	}
	return *res.JSON200, nil
}

// mailingError says so when the instance sends no emails (501).
func (o *opened) mailingError(st *app.State, err error) error {
	var apiErr *api.APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotImplemented {
		return st.Locale.Errorf("%s sends no emails: there is no digest to set", o.ws.Host)
	}
	return st.APIError(o.ws, err)
}

// prefsFields are the email preferences as labeled values.
func prefsFields(st *app.State, p api.NotificationsEmailPrefsOutput) []output.Field {
	loc := st.Locale
	return []output.Field{
		{Label: loc.Get("Digest"), Value: p.Mode},
		{Label: loc.Get("Daily at"), Value: i18n.ISOClock(loc, p.DailyTime)},
		{Label: loc.Get("Batched, per day"), Value: strconv.FormatInt(p.BatchedPerDay, 10)},
	}
}
