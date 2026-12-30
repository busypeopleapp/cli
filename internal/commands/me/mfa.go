package me

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/charmbracelet/colorprofile"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

const (
	kindWebAuthn = "webauthn"
	kindBrowser  = "trusted_browser"
)

// factor is a second factor, or a browser trusted to skip it.
type factor struct {
	ID       uuid.UUID  `json:"id"`
	Kind     string     `json:"kind"`
	Name     string     `json:"name"`
	Created  time.Time  `json:"created"`
	LastUsed *time.Time `json:"last_used"`
	Expires  *time.Time `json:"expires,omitempty"`
}

func mfaCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "mfa",
		Usage: loc.Get("Manage my second factors: authenticator app, security keys, recovery codes"),
		Description: loc.Get(
			"Security keys and passkeys are added in the web app: they need a browser. Changes need a recent sign-in: see bp me confirm.",
		),
		Commands: []*cli.Command{
			mfaListCommand(st), mfaTOTPCommand(st), mfaCodesCommand(st), mfaDeleteCommand(st),
		},
	}
}

func mfaListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    verbList,
		Aliases: []string{aliasList},
		Usage:   loc.Get("List my second factors, and the browsers that skip them"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			all, err := o.mfa(ctx)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("KIND"), loc.Get("NAME"), loc.Get("ADDED"), loc.Get("LAST USED"),
				loc.Get("EXPIRES")).
				Empty(loc.Get("No second factor: add one with bp me mfa totp."))
			for _, f := range factors(all) {
				expires := ""
				if f.Expires != nil {
					expires = conversation.Moment(loc, *f.Expires)
				}
				if err = w.Add(f, f.ID.String(), kindName(st, f.Kind), f.Name, conversation.Moment(loc, f.Created),
					moment(st, f.LastUsed), expires); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func mfaTOTPCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "totp",
		Usage: loc.Get("Add an authenticator app"),
		Description: loc.Get(
			"Shows a QR code to scan with the app, and its key to type instead, then asks for a code the app shows (a line of the standard input in scripts). My first factor comes with recovery codes, shown only then.",
		),
		Flags: []cli.Flag{&cli.StringFlag{
			Name: flagName, Usage: loc.Get("the `name` of the app among my factors (default: Authenticator app)"),
		}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			return o.addTOTP(ctx, strings.TrimSpace(cmd.String(flagName)))
		},
	}
}

func (o *opened) addTOTP(ctx context.Context, name string) error {
	loc := o.st.Locale
	var e *api.MfaEnrollmentOutput
	if err := o.recently(ctx, func() error {
		res, err := o.c.UsersMeMfaTotpPostWithResponse(ctx)
		if err == nil {
			e = res.JSON200
		}
		return err //nolint:wrapcheck // recently explains it.
	}); err != nil {
		return err
	}
	if err := o.showEnrollment(e); err != nil {
		return err
	}
	in := api.MfaPostTOTPConfirmInput{Ceremony: e.Ceremony}
	if name != "" {
		in.Name = &name
	}
	_, views := o.st.Printer.Views()
	for {
		code, err := o.askCode(ctx)
		if err != nil {
			return err
		}
		in.Code = strings.ReplaceAll(code, " ", "")
		added, err := o.confirmTOTP(ctx, in)
		if err == nil {
			return o.showAdded(added)
		}
		if !errors.Is(err, errCode) {
			return err
		}
		if !views {
			return loc.Errorf("this is not the code the app shows: nothing was added")
		}
		if err = o.st.Printer.Notice(loc.Get("This is not the code the app shows: try the next one.")); err != nil {
			return err
		}
	}
}

// showEnrollment shows what to give the authenticator app, on stderr.
func (o *opened) showEnrollment(e *api.MfaEnrollmentOutput) error {
	loc := o.st.Locale
	lines := []string{loc.Get("Scan this with the authenticator app, or type its key there."), ""}
	if env, ok := o.st.Printer.Views(); ok && env.Profile >= colorprofile.ANSI {
		if drawn := tui.QR(e.Uri, env.Width); drawn != "" {
			lines = append(lines, drawn)
		}
	}
	lines = append(lines, loc.Get("Key: %s", e.Secret), loc.Get("Until %s.", conversation.Moment(loc, e.Expires)))
	return o.st.Printer.Notice(strings.Join(lines, "\n"))
}

// confirmTOTP adds the authenticator app; a code that doesn't match is
// errCode.
func (o *opened) confirmTOTP(ctx context.Context, in api.MfaPostTOTPConfirmInput) (*api.MfaConfirmOutput, error) {
	var added *api.MfaConfirmOutput
	err := o.recently(ctx, func() error {
		res, err := o.c.UsersMeMfaTotpConfirmPostWithResponse(ctx, in)
		if err == nil {
			added = res.JSON201
		}
		// Not the session's 401: a wrong code.
		if errors.Is(err, api.ErrUnauthorized) {
			return errCode
		}
		return err //nolint:wrapcheck // recently explains it.
	})
	return added, err
}

// errCode is a code of the authenticator app that doesn't match.
var errCode = errors.New("the code does not match")

func (o *opened) showAdded(added *api.MfaConfirmOutput) error {
	text := o.st.Locale.Get("%s added", added.Factor.Name)
	if len(added.RecoveryCodes) == 0 {
		return o.st.Printer.Message(added, text)
	}
	return o.showCodes(added, text, added.RecoveryCodes)
}

// showCodes tells what was done, then the recovery codes, alone on stdout.
func (o *opened) showCodes(raw any, text string, codes []string) error {
	if mode := o.st.Printer.Mode(); mode == output.Interactive || mode == output.Plain {
		if err := o.st.Printer.Message(nil, text); err != nil {
			return err
		}
		if err := o.st.Printer.Notice(o.st.Locale.Get(
			"Each recovery code signs me in once, without my second factor. Keep them somewhere safe: they are shown only now.",
		)); err != nil {
			return err
		}
	}
	return o.st.Printer.Value(raw, strings.Join(codes, "\n"))
}

func mfaCodesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "recovery-codes",
		Aliases: []string{"codes"},
		Usage:   loc.Get("Replace my recovery codes, and print the new ones"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			if err := st.Confirm(ctx, loc.Get("Replace my recovery codes? Those I have stop working.")); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			var made *api.MfaRecoveryCodesOutput
			if err = o.recently(ctx, func() error {
				res, errMade := o.c.UsersMeMfaRecoveryCodesPostWithResponse(ctx)
				if errMade == nil {
					made = res.JSON201
				}
				return errMade //nolint:wrapcheck // recently explains it.
			}); err != nil {
				return err
			}
			return o.showCodes(made, loc.Get("recovery codes replaced"), made.RecoveryCodes)
		},
	}
}

func mfaDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "delete",
		Aliases:   []string{"rm"},
		Usage:     loc.Get("Remove a second factor, or stop trusting a browser"),
		ArgsUsage: loc.Get("<factor>"),
		Description: loc.Get(
			"By its name or its id. Without the last factor, the recovery codes and the trusted browsers go too.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Factor"), Required: true, Complete: completeFactors(st)})
			if err != nil {
				return err
			}
			ref, err := oneArg(st, cmd, args)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			all, err := o.mfa(ctx)
			if err != nil {
				return err
			}
			f, err := refs.Pick(loc, ref, factors(all), func(f factor) (uuid.UUID, []string) {
				return byName(f.ID, f.Name)
			}, loc.Errorf("no second factor %s: see bp me mfa ls", ref))
			if err != nil {
				return err
			}
			return o.deleteFactor(ctx, f, len(all.Factors) == 1)
		},
	}, complete.Spec{Args: []complete.Func{completeFactors(st)}})
}

func (o *opened) deleteFactor(ctx context.Context, f *factor, last bool) error {
	loc := o.st.Locale
	question := loc.Get("Remove %s?", f.Name)
	switch {
	case f.Kind == kindBrowser:
		question = loc.Get("Stop trusting %s? Its next sign-in asks for a second factor.", f.Name)
	case last:
		question = loc.Get("Remove %s, my last second factor? My recovery codes and trusted browsers go too.", f.Name)
	}
	if err := o.st.Confirm(ctx, question); err != nil {
		return err
	}
	if f.Kind == kindBrowser {
		if _, err := o.c.UsersMeTrustedBrowsersBrowserIdDeleteWithResponse(ctx, f.ID); err != nil {
			return o.r.APIError(err)
		}
		return o.st.Printer.Message(f, loc.Get("%s is no longer trusted", f.Name))
	}
	if err := o.recently(ctx, func() error {
		_, err := o.c.UsersMeMfaFactorIdDeleteWithResponse(ctx, f.ID)
		return err //nolint:wrapcheck // recently explains it.
	}); err != nil {
		return err
	}
	return o.st.Printer.Message(f, loc.Get("%s removed", f.Name))
}

// factors are the second factors, then the trusted browsers.
func factors(all *api.MfaGetOutput) []factor {
	list := make([]factor, 0, len(all.Factors)+len(all.TrustedBrowsers))
	for _, f := range all.Factors {
		list = append(list, factor{ID: f.Id, Kind: f.Kind, Name: f.Name, Created: f.Created, LastUsed: f.LastUsed})
	}
	for _, b := range all.TrustedBrowsers {
		list = append(list, factor{
			ID: b.Id, Kind: kindBrowser, Name: cmp.Or(b.UserAgent, b.Id.String()), Created: b.Created,
			LastUsed: &b.LastUsed, Expires: &b.Expires,
		})
	}
	return list
}

func kindName(st *app.State, kind string) string {
	switch kind {
	case kindTOTP:
		return st.Locale.Get("authenticator app")
	case kindWebAuthn:
		return st.Locale.Get("security key")
	case kindBrowser:
		return st.Locale.Get("trusted browser")
	default:
		return kind
	}
}

func completeFactors(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "me-factors" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			res, err := r.Client().UsersMeMfaGetWithResponse(ctx)
			if err != nil {
				return nil, err //nolint:wrapcheck // Completion says nothing of errors.
			}
			var values []complete.Value
			for _, f := range factors(res.JSON200) {
				values = append(values, refs.Named(f.ID, f.Name, kindName(st, f.Kind)))
			}
			return values, nil
		})
}
