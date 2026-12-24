package me

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/tui"
)

const flagKeepSessions = "keep-sessions"

func passwordCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "password",
		Aliases: []string{"pw"},
		Usage:   loc.Get("Change my password, or set a first one"),
		Description: loc.Get(
			"Asks for the current password and the new one, never taken from the command line: with --stdin, they are its first and second lines (the new one alone for an account without password). My other sessions end, unless --keep-sessions; this one stays.",
		),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagStdin, Usage: loc.Get("reads the passwords from the standard input")},
			&cli.BoolFlag{Name: flagKeepSessions, Usage: loc.Get("keeps my other sessions open")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			if _, ok := st.Printer.Views(); !ok && !cmd.Bool(flagStdin) {
				return st.NeedStdin()
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			user, err := o.user(ctx)
			if err != nil {
				return err
			}
			current, next, err := o.passwords(ctx, cmd.Bool(flagStdin), user.Password)
			if err != nil {
				return err
			}
			// The current one is left out, not empty, for a first password.
			fields := map[string]any{"password": next, "sign_out_other_sessions": !cmd.Bool(flagKeepSessions)}
			if user.Password {
				fields["current_password"] = current
			}
			body, err := json.Marshal(fields)
			if err != nil {
				return loc.Errorf("can't write the request: %v", err)
			}
			if err = o.recently(ctx, func() error {
				_, errPatch := o.c.UsersMePasswordPatchWithBodyWithResponse(ctx, contentJSON, bytes.NewReader(body))
				return errPatch //nolint:wrapcheck // recently explains it.
			}); err != nil {
				return err
			}
			if user.Password {
				return st.Printer.Message(nil, loc.Get("password changed"))
			}
			return st.Printer.Message(nil, loc.Get("password set"))
		},
	}
}

// passwords gets the current password, when there is one, and the new one,
// asked for twice.
func (o *opened) passwords(ctx context.Context, stdin, has bool) (string, string, error) {
	loc := o.st.Locale
	if stdin {
		return o.pipedPasswords(ctx, has)
	}
	env, ok := o.st.Printer.Views()
	if !ok {
		return "", "", o.st.NeedStdin()
	}
	var current string
	var err error
	if has {
		if current, err = tui.Password(ctx, env, loc.Get("Current password")); err != nil {
			return "", "", err //nolint:wrapcheck // The view's own error.
		}
	}
	for {
		next, errAsk := tui.Password(ctx, env, loc.Get("New password"))
		if errAsk != nil {
			return "", "", errAsk //nolint:wrapcheck // The view's own error.
		}
		again, errAsk := tui.Password(ctx, env, loc.Get("The same new password again"))
		if errAsk != nil {
			return "", "", errAsk //nolint:wrapcheck // The view's own error.
		}
		if next != "" && next == again {
			return current, next, nil
		}
		if err = o.st.Printer.Notice(loc.Get("They are not the same, or empty.")); err != nil {
			return "", "", err
		}
	}
}

// pipedPasswords are the passwords on the standard input, a line each.
func (o *opened) pipedPasswords(ctx context.Context, has bool) (string, string, error) {
	loc := o.st.Locale
	text, err := o.st.Secret(ctx, true, "")
	if err != nil {
		return "", "", err
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	switch {
	case has && len(lines) == 2 && lines[0] != "" && lines[1] != "":
		return lines[0], lines[1], nil
	case !has && len(lines) == 1 && lines[0] != "":
		return "", lines[0], nil
	case has:
		return "", "", app.UsageError{
			Err: loc.Errorf("give two lines on the standard input: the current password, then the new one"),
		}
	default:
		return "", "", app.UsageError{Err: loc.Errorf("give the new password alone on the standard input")}
	}
}
