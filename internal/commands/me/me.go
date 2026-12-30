// Package me is bp me: my profile in the workspace, my account and how I
// sign in, the apps I connected, and my data.
package me

import (
	"context"
	"strconv"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// Command is bp me.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "me",
		Usage: loc.Get("Show my profile, and manage my account: password, second factors, sessions, apps, data"),
		Description: loc.Get(
			"Alone, shows my profile in this workspace. My encryption identity and my devices are in bp e2ee, my status in bp presence.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			return show(ctx, st)
		},
		Commands: []*cli.Command{
			updateCommand(st),
			pictureCommand(st),
			passwordCommand(st),
			confirmCommand(st),
			sessionsCommand(st),
			mfaCommand(st),
			identitiesCommand(st),
			appsCommand(st),
			setupCommand(st),
			exportCommand(st),
			eraseCommand(st),
		},
	}
}

const (
	verbList  = "list"
	aliasList = "ls"
	flagStdin = "stdin"
	flagName  = "name"
)

// profile is me, for the JSON modes: my account on the instance, my
// membership of the workspace, and my second factors.
type profile struct {
	User   *account                             `json:"user"`
	Member *api.WorkspacesWorkspaceMemberOutput `json:"member"`
	MFA    *api.MfaGetOutput                    `json:"mfa"`
}

// account is my account on the instance.
type account struct {
	ID            uuid.UUID `json:"id"`
	Email         string    `json:"email"`
	Locale        string    `json:"locale"`
	TimeZone      *string   `json:"time_zone"`
	Password      bool      `json:"password"`
	InstanceAdmin bool      `json:"instance_admin"`
}

// opened is a session on the workspace.
type opened struct {
	st *app.State
	ws *session.Workspace
	r  *refs.Resolver
	c  *api.ClientWithResponses
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{st: st, ws: ws, r: refs.New(st, ws, c), c: c}, nil
}

// user is my account.
func (o *opened) user(ctx context.Context) (*account, error) {
	res, err := o.c.SessionsGetWithResponse(ctx)
	if err != nil {
		return nil, o.r.APIError(err)
	}
	if res.JSON200 == nil || res.JSON200.User == nil {
		return nil, o.st.SignInAgain(o.ws)
	}
	u := res.JSON200.User
	return &account{
		ID: u.Id, Email: string(u.Email), Locale: u.Locale, TimeZone: u.TimeZone, Password: u.Password,
		InstanceAdmin: u.InstanceAdmin,
	}, nil
}

func (o *opened) mfa(ctx context.Context) (*api.MfaGetOutput, error) {
	res, err := o.c.UsersMeMfaGetWithResponse(ctx)
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200, nil
}

func show(ctx context.Context, st *app.State) error {
	loc := st.Locale
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	var p profile
	if p.User, err = o.user(ctx); err != nil {
		return err
	}
	res, err := o.c.WorkspacesMembersUserIdGetWithResponse(ctx, p.User.ID,
		&api.WorkspacesMembersUserIdGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return st.APIError(o.ws, err)
	}
	p.Member = res.JSON200
	if p.MFA, err = o.mfa(ctx); err != nil {
		return err
	}
	role := loc.Get("member")
	if p.Member.IsAdmin {
		role = loc.Get("admin of the workspace")
	}
	picture := loc.Get("none")
	if p.Member.Picture != nil {
		picture = p.Member.Picture.Id.String()
	}
	factors := loc.Get("none")
	if n := len(p.MFA.Factors); n > 0 {
		factors = loc.Get("%d, and %d recovery codes left", n, p.MFA.RecoveryCodesLeft)
	}
	return st.Printer.Object(p, []output.Field{
		{Label: loc.Get("Name"), Value: refs.MemberName(*p.Member)},
		{Label: loc.Get("Email"), Value: p.User.Email},
		{Label: loc.Get("Workspace"), Value: loc.Get("%s (%s)", o.ws.Name, o.ws.Host)},
		{Label: loc.Get("Role"), Value: role},
		{Label: loc.Get("Position"), Value: deref(p.Member.Position)},
		{Label: loc.Get("Member since"), Value: i18n.Day(loc, p.Member.Since.Local())},
		{Label: loc.Get("Picture"), Value: picture},
		{Label: loc.Get("Language"), Value: p.User.Locale},
		{Label: loc.Get("Time zone"), Value: zoneName(st, p.User.TimeZone)},
		{Label: loc.Get("Password"), Value: yesNo(st, p.User.Password)},
		{Label: loc.Get("Second factors"), Value: factors},
	})
}

// zoneName is a time zone of a profile; none is that of the device.
func zoneName(st *app.State, zone *string) string {
	if deref(zone) == "" {
		return st.Locale.Get("the one of the device")
	}
	return *zone
}

func yesNo(st *app.State, b bool) string {
	if b {
		return st.Locale.Get("yes")
	}
	return st.Locale.Get("no")
}

// moment is when something was used; never when nil.
func moment(st *app.State, t *time.Time) string {
	if t == nil {
		return st.Locale.Get("never")
	}
	return conversation.Moment(st.Locale, *t)
}

// count is n as a cell of a table.
func count(n int64) string { return strconv.FormatInt(n, 10) }

// noArgs refuses arguments a command doesn't take.
func noArgs(st *app.State, cmd *cli.Command) error {
	if cmd.Args().Present() {
		return app.UsageError{Err: st.Locale.Errorf("unexpected argument: %s", cmd.Args().First())}
	}
	return nil
}

// oneArg is the only argument of a command.
func oneArg(st *app.State, cmd *cli.Command, args []string) (string, error) {
	if len(args) != 1 || args[0] == "" {
		return "", app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
	}
	return args[0], nil
}

// byName are the id and the names of an item, for refs.Pick.
func byName(id uuid.UUID, names ...string) (uuid.UUID, []string) { return id, names }

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}
