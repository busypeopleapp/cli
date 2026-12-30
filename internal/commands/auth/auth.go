// Package auth is bp auth: signing in to workspaces and to an instance's
// administration, through the browser, and managing those sessions.
package auth

import (
	"context"
	"errors"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/session"
)

// Command returns bp auth.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "auth",
		Aliases: []string{"a"},
		Usage:   loc.Get("Sign in to workspaces and manage their sessions"),
		Description: loc.Get(
			`Signs in through the browser, with any sign-in method of the workspace and its second factor. Sessions last 31 days without use. Tokens are kept in the OS keychain, or in the tokens folder of the config folder when there is none.`,
		),
		Commands: []*cli.Command{
			workspaceCommand(st),
			instanceCommand(st),
			listCommand(st),
			useCommand(st),
			statusCommand(st),
			refreshCommand(st),
			logoutCommand(st),
			tokenCommand(st),
		},
	}
}

// client returns the API client of ws's stored session, as it is: the
// commands of bp auth manage sessions, so they refresh none by themselves.
func client(ctx context.Context, st *app.State, ws *session.Workspace) (*api.ClientWithResponses, error) {
	token, err := st.Tokens().Get(ws.Host)
	if errors.Is(err, session.ErrNoToken) {
		return nil, st.SignInAgain(ws)
	}
	if err != nil {
		return nil, err
	}
	c, err := session.NewClient(ctx, st.HTTP, ws.APIURL, ws.ID, st.DeviceName, func(context.Context) (string, error) {
		return token, nil
	})
	if err != nil {
		return nil, st.APIError(ws, err)
	}
	return c, nil
}

// kind tells what a session is about.
func kind(st *app.State, ws *session.Workspace) string {
	if ws.Admin {
		return st.Locale.Get("instance administration")
	}
	return st.Locale.Get("workspace")
}

// date is a time as shown to the user, in their time zone.
func date(loc i18n.Locale, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return i18n.ExactMoment(loc, t.Local())
}
