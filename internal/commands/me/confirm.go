package me

import (
	"context"
	"errors"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagCode      = "code"
	flagBrowser   = "browser"
	flagNoBrowser = "no-browser"

	// typeRecentAuth is the type of the error of a change that needs a
	// recent sign-in.
	typeRecentAuth = "RecentAuthRequired"

	kindTOTP = "totp"

	byPassword = "password"
	byCode     = "code"
	byBrowser  = "browser"
)

func confirmCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "confirm",
		Usage: loc.Get("Confirm it is me, for the changes that need a recent sign-in"),
		Description: loc.Get(
			"Good for five minutes. In a terminal, those changes ask for it by themselves; a script runs this first, with my password (--stdin) or a code of my authenticator app (--code). Otherwise the browser asks, with any method I sign in with.",
		),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagStdin, Usage: loc.Get("reads my password from the standard input")},
			&cli.StringFlag{Name: flagCode, Usage: loc.Get("a `code` of my authenticator app")},
			&cli.BoolFlag{Name: flagBrowser, Usage: loc.Get("confirms in the browser, without asking how")},
			&cli.BoolFlag{
				Name:  flagNoBrowser,
				Usage: loc.Get("don't open the browser: open the link on any device, then type the code it shows"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			_, views := st.Printer.Views()
			switch {
			case cmd.Bool(flagStdin):
				password, errSecret := st.Secret(ctx, true, "")
				if errSecret != nil {
					return errSecret
				}
				err = o.confirmWith(ctx, api.SessionsPostReauthInput{Password: &password})
			case cmd.IsSet(flagCode):
				err = o.confirmWith(ctx, api.SessionsPostReauthInput{Code: new(cmd.String(flagCode))})
			case cmd.Bool(flagNoBrowser), cmd.Bool(flagBrowser), !views:
				err = o.confirmInBrowser(ctx, cmd.Bool(flagNoBrowser))
			default:
				err = o.confirm(ctx)
			}
			if err != nil {
				return o.wrong(err)
			}
			return st.Printer.Message(nil, loc.Get("confirmed, for five minutes"))
		},
	}
}

// recently does a change that may need a recent sign-in: when it does, the
// user confirms it is them, then it is done again. Where nothing can be
// asked, the error tells how to.
func (o *opened) recently(ctx context.Context, change func() error) error {
	err := change()
	if !needsRecent(err) {
		return o.apiError(err)
	}
	loc := o.st.Locale
	if _, ok := o.st.Printer.Views(); !ok {
		return exitcode.New(exitcode.Forbidden,
			loc.Errorf("this needs a recent sign-in: run bp me confirm first, good for five minutes"))
	}
	if err = o.st.Printer.Notice(loc.Get("This needs a recent sign-in: confirm it is you.")); err != nil {
		return err
	}
	if err = o.confirm(ctx); err != nil {
		return o.wrong(err)
	}
	return o.apiError(change())
}

// confirm asks how to confirm it is the user, then does it. A wrong
// password or code is asked again.
func (o *opened) confirm(ctx context.Context) error {
	loc := o.st.Locale
	env, ok := o.st.Printer.Views()
	if !ok {
		return o.st.NeedStdin()
	}
	ways, err := o.ways(ctx)
	if err != nil {
		return err
	}
	way := byBrowser
	if len(ways) > 1 {
		if way, err = tui.Pick(ctx, env, loc.Get("Confirm it is you with"), ways); err != nil {
			return err //nolint:wrapcheck // The view's own error.
		}
	}
	if way == byBrowser {
		return o.confirmInBrowser(ctx, false)
	}
	for {
		in, errAsk := o.askProof(ctx, env, way)
		if errAsk != nil {
			return errAsk
		}
		if err = o.confirmWith(ctx, in); !errors.Is(err, api.ErrUnauthorized) {
			return err
		}
		if err = o.st.Printer.Notice(o.wrong(err).Error()); err != nil {
			return err
		}
	}
}

// ways are the ways the user has to confirm it is them.
func (o *opened) ways(ctx context.Context) ([]tui.Option[string], error) {
	loc := o.st.Locale
	user, err := o.user(ctx)
	if err != nil {
		return nil, err
	}
	factors, err := o.mfa(ctx)
	if err != nil {
		return nil, err
	}
	var ways []tui.Option[string]
	if user.Password {
		ways = append(ways, tui.Option[string]{Label: loc.Get("My password"), Value: byPassword})
	}
	for _, f := range factors.Factors {
		if f.Kind == kindTOTP {
			ways = append(ways, tui.Option[string]{Label: loc.Get("A code of my authenticator app"), Value: byCode})
			break
		}
	}
	ways = append(ways, tui.Option[string]{Label: loc.Get("In the browser"), Value: byBrowser})
	return ways, nil
}

// askProof asks for the password, or a code of the authenticator app.
func (o *opened) askProof(ctx context.Context, env tui.Env, way string) (api.SessionsPostReauthInput, error) {
	if way == byPassword {
		password, err := tui.Password(ctx, env, o.st.Locale.Get("My password"))
		return api.SessionsPostReauthInput{Password: &password}, err //nolint:wrapcheck // The view's own error.
	}
	code, err := o.askCode(ctx)
	return api.SessionsPostReauthInput{Code: &code}, err
}

func (o *opened) confirmWith(ctx context.Context, in api.SessionsPostReauthInput) error {
	_, err := o.c.SessionsReauthPostWithResponse(ctx, in)
	return err //nolint:wrapcheck // Explained by wrong.
}

func (o *opened) confirmInBrowser(ctx context.Context, noBrowser bool) error {
	loc := o.st.Locale
	return session.SignIn{ //nolint:wrapcheck // Explained by wrong.
		Origin:    o.ws.URL,
		API:       o.c,
		NoBrowser: noBrowser,
		OpenURL:   o.st.OpenURL,
		Show: func(link string, opened bool) error {
			text := loc.Get("Open this link to confirm it is you:")
			switch {
			case noBrowser:
				text = loc.Get("Open this link on any device, confirm it is you, then type the code the page shows:")
			case opened:
				text = loc.Get("Confirm it is you in your browser. If it didn't open, open this link:")
			}
			if err := o.st.Printer.Notice(text); err != nil {
				return err
			}
			return o.st.Printer.Notice(link)
		},
		ReadCode: func(ctx context.Context) (string, error) {
			return o.st.Ask(ctx, loc.Get("Code"), "XXXX-XXXX-XXXX",
				loc.Errorf("no code given: type the code the page shows"))
		},
	}.Confirm(ctx)
}

// askCode asks for a code of the authenticator app.
func (o *opened) askCode(ctx context.Context) (string, error) {
	loc := o.st.Locale
	return o.st.Ask(ctx, loc.Get("Code of the authenticator app"), "000000",
		loc.Errorf("no code given: type the code the authenticator app shows"))
}

// wrong explains the error of a confirmation: a 401 is what was given, not
// the session.
func (o *opened) wrong(err error) error {
	if errors.Is(err, api.ErrUnauthorized) {
		return exitcode.New(exitcode.Forbidden, o.st.Locale.Errorf("that is not right: nothing was confirmed"))
	}
	return o.apiError(err)
}

// apiError is app.State.APIError, and nil for none.
func (o *opened) apiError(err error) error {
	if err == nil {
		return nil
	}
	return o.r.APIError(err)
}

func needsRecent(err error) bool {
	apiErr, ok := errors.AsType[*api.APIError](err)
	return ok && apiErr.Type == typeRecentAuth
}
