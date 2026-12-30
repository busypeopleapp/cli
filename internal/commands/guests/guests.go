// Package guests is bp guests: the people from outside the workspace its
// members invited to pages and calls, for its admins.
package guests

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagState = "state"

	statePending  = "pending"
	stateAccepted = "accepted"
	stateExpired  = "expired"
	stateRevoked  = "revoked"
)

// Command is bp guests.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "guests",
		Usage: loc.Get("List the guests of the workspace, and revoke them"),
		Description: loc.Get(
			"Guests are people from outside the workspace, invited by email to a page or a call. This is for the admins of the workspace, whoever sent the invitation; bp d guests and bp calls guests invite them, and manage those of one page or call.",
		),
		Commands: []*cli.Command{listCommand(st), revokeCommand(st)},
	}
}

type invitation = api.GuestsInvitationOutput

// opened is a session on the workspace.
type opened struct {
	st *app.State
	r  *refs.Resolver
	c  *api.ClientWithResponses
	// names are the members who invited the guests read, by id.
	names map[uuid.UUID]string
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{st: st, r: refs.New(st, ws, c), c: c}, nil
}

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    "list",
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the guests, the last invited first"),
		Description: loc.Get(
			"One line for each invitation. In the interactive mode, a view: Enter shows an invitation, d revokes it.",
		),
		Flags: append(app.ListFlags(loc), &cli.StringFlag{
			Name: flagState,
			Usage: loc.Get(
				"only the invitations in this `state`: pending (not come in yet), accepted, expired or revoked",
			),
		}),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 0 {
				return app.UsageError{Err: loc.Errorf("this command takes no argument")}
			}
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			state := cmd.String(flagState)
			switch state {
			case "", statePending, stateAccepted, stateExpired, stateRevoked:
			default:
				return app.UsageError{Err: loc.Errorf("--%s takes one of: %s", flagState, strings.Join(states(), ", "))}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list := func(ctx context.Context) ([]invitation, error) { return o.list(ctx, state, opts.Options) }
			found, err := list(ctx)
			if err != nil {
				return err
			}
			if env, ok := st.Printer.Views(); ok && len(found) > 0 {
				return o.view(ctx, env, found, list)
			}
			w := st.Printer.List(append([]string{loc.Get("ID")}, columns(st)...)...).Empty(loc.Get("No guest."))
			for _, g := range found {
				if err = w.Add(g, append([]string{g.Id.String()}, o.row(g)...)...); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagState: complete.Words(states()...)}})
}

func revokeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "revoke",
		Aliases:   []string{"rm"},
		Usage:     loc.Get("Revoke the invitations of guests"),
		ArgsUsage: loc.Get("<guest>..."),
		Description: loc.Get(
			"An email revokes all the invitations of the guest that still work, an id only that one. Their links stop working at once.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(
				ctx,
				cmd,
				app.Field{Title: loc.Get("Guest"), Required: true, Complete: completeGuests(st)},
			)
			if err != nil {
				return err
			}
			if len(args) == 0 || args[0] == "" {
				return app.UsageError{Err: loc.Errorf("expected arguments: %s", cmd.ArgsUsage)}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			found, err := o.find(ctx, args)
			if err != nil {
				return err
			}
			if err = st.Confirm(ctx, o.question(found)); err != nil {
				return err
			}
			return app.Each(ctx, st, found, func(ctx context.Context, g invitation) (any, string, error) {
				text, errRevoke := o.revoke(ctx, g)
				return g, text, errRevoke
			})
		},
	}, complete.Spec{Rest: completeGuests(st)})
}

func states() []string { return []string{statePending, stateAccepted, stateExpired, stateRevoked} }

// list reads the invitations in state, any when empty, and the names of
// who sent them.
func (o *opened) list(ctx context.Context, state string, opts paging.Options) ([]invitation, error) {
	params := api.GuestsGetParams{XBusypeopleWorkspace: o.r.Workspace()}
	if state != "" {
		params.State = new(api.GuestsGetParamsState(state))
	}
	found := []invitation{}
	var by []uuid.UUID
	err := paging.Fetch(ctx, opts,
		func(ctx context.Context, rng string) (paging.Page[invitation], error) {
			p := params
			p.Range = &rng
			res, err := o.c.GuestsGetWithResponse(ctx, &p)
			if err != nil {
				return paging.Page[invitation]{}, o.r.APIError(err)
			}
			return paging.Page[invitation]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(g invitation) error {
			found = append(found, g)
			if g.InvitedBy != nil {
				by = append(by, *g.InvitedBy)
			}
			return nil
		})
	if err != nil {
		return nil, err //nolint:wrapcheck // The API's error.
	}
	o.names, err = o.r.MemberNames(ctx, o.names, by...)
	return found, err
}

// working are the invitations that still open something.
func (o *opened) working(ctx context.Context) ([]invitation, error) {
	pending, err := o.list(ctx, statePending, paging.Options{All: true})
	if err != nil {
		return nil, err
	}
	accepted, err := o.list(ctx, stateAccepted, paging.Options{All: true})
	return append(pending, accepted...), err
}

// find finds the invitations args name, by id or by email: all those of
// an email, each once.
func (o *opened) find(ctx context.Context, args []string) ([]invitation, error) {
	all, err := o.working(ctx)
	if err != nil {
		return nil, err
	}
	var found []invitation
	taken := map[uuid.UUID]bool{}
	for _, ref := range args {
		known := false
		for _, g := range all {
			if !strings.EqualFold(g.Email, ref) && !strings.EqualFold(g.Id.String(), ref) {
				continue
			}
			known = true
			if !taken[g.Id] {
				taken[g.Id] = true
				found = append(found, g)
			}
		}
		if !known {
			return nil, exitcode.New(exitcode.NotFound,
				o.st.Locale.Errorf("no invitation of %s still works: see bp guests ls", ref))
		}
	}
	return found, nil
}

func (o *opened) question(list []invitation) string {
	names := make([]string, len(list))
	for i, g := range list {
		names[i] = o.st.Locale.Get("%s to %s", g.Email, o.opens(g))
	}
	return o.st.Locale.Get("Revoke the invitation of %s? The link stops working at once.", strings.Join(names, ", "))
}

func (o *opened) revoke(ctx context.Context, g invitation) (string, error) {
	if _, err := o.c.GuestsIdDeleteWithResponse(ctx, g.Id,
		&api.GuestsIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
		return "", o.r.APIError(err)
	}
	return o.st.Locale.Get("invitation of %s to %s revoked", g.Email, o.opens(g)), nil
}

// opens is what an invitation opens: a page, or the call of a channel or
// of an event.
func (o *opened) opens(g invitation) string {
	loc := o.st.Locale
	switch {
	case g.Document != nil:
		return g.Document.Name
	case g.Chat != nil:
		return loc.Get("the call of #%s", g.Chat.Name)
	case g.Event != nil && g.Event.Title != nil:
		return loc.Get("the call of %s", *g.Event.Title)
	default:
		return loc.Get("the call of an event")
	}
}

func (o *opened) state(g invitation) string {
	loc := o.st.Locale
	switch string(g.State) {
	case statePending:
		return loc.Get("pending")
	case stateAccepted:
		return loc.Get("accepted")
	case stateExpired:
		return loc.Get("expired")
	case stateRevoked:
		return loc.Get("revoked")
	}
	return string(g.State)
}

func works(g invitation) bool {
	return string(g.State) == statePending || string(g.State) == stateAccepted
}

func columns(st *app.State) []string {
	loc := st.Locale
	return []string{
		loc.Get("EMAIL"), loc.Get("NAME"), loc.Get("OPENS"), loc.Get("STATE"), loc.Get("INVITED"), loc.Get("BY"),
	}
}

func (o *opened) row(g invitation) []string {
	return []string{g.Email, g.Name, o.opens(g), o.state(g), conversation.Moment(o.st.Locale, g.CreatedAt), o.by(g)}
}

// by is who sent an invitation.
func (o *opened) by(g invitation) string {
	if g.InvitedBy == nil {
		return ""
	}
	return o.names[*g.InvitedBy]
}

// view opens the interactive list of invitations, read again with list.
func (o *opened) view(
	ctx context.Context, env tui.Env, found []invitation, list func(ctx context.Context) ([]invitation, error),
) error {
	loc := o.st.Locale
	return tui.Records[invitation]{ //nolint:wrapcheck // The view's own error.
		Title: loc.Get("Guests"), Columns: columns(o.st), Row: o.row, List: list,
		Open: func(g invitation) tea.Cmd {
			return o.st.Printer.OpenMarkdown(ctx, env, g.Email, func(context.Context) (string, error) {
				return output.FieldsMarkdown(o.fields(g)), nil
			}, nil, nil)
		},
		Actions: []tui.RecordAction[invitation]{{
			Key: "d", Help: loc.Get("revoke"), Enabled: works,
			Run: func(ctx context.Context, env tui.Env, g invitation) (string, error) {
				if err := o.st.ConfirmIn(ctx, env, o.question([]invitation{g})); err != nil {
					return "", err //nolint:wrapcheck // An aborted form, as is.
				}
				return o.revoke(ctx, g)
			},
		}},
	}.Show(ctx, env, found)
}

// fields are the details of an invitation; the empty ones don't show.
func (o *opened) fields(g invitation) []output.Field {
	loc := o.st.Locale
	fields := []output.Field{
		{Label: loc.Get("ID"), Value: g.Id.String()},
		{Label: loc.Get("Email"), Value: g.Email},
		{Label: loc.Get("Name"), Value: g.Name},
		{Label: loc.Get("Opens"), Value: o.opens(g)},
		{Label: loc.Get("State"), Value: o.state(g)},
		{Label: loc.Get("Invited"), Value: conversation.Moment(loc, g.CreatedAt)},
		{Label: loc.Get("Invited by"), Value: o.by(g)},
	}
	if g.Document != nil && g.CanApprove {
		fields = append(fields, output.Field{Label: loc.Get("Approval"), Value: loc.Get("they may approve the page")})
	}
	if g.OpenedAt != nil {
		fields = append(fields, output.Field{Label: loc.Get("Came in"), Value: conversation.Moment(loc, *g.OpenedAt)})
	}
	if g.ExpiresAt != nil {
		fields = append(fields, output.Field{Label: loc.Get("Expires"), Value: conversation.Moment(loc, *g.ExpiresAt)})
	}
	if g.RevokedAt != nil {
		fields = append(fields, output.Field{Label: loc.Get("Revoked"), Value: conversation.Moment(loc, *g.RevokedAt)})
	}
	return fields
}

// completeGuests completes the guests whose invitation still works: their
// emails.
func completeGuests(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "guests" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			o := &opened{st: st, r: r, c: r.Client()}
			all, err := o.working(ctx)
			if err != nil {
				return nil, err
			}
			opens := map[string][]string{}
			var emails []string
			for _, g := range all {
				if opens[g.Email] == nil {
					emails = append(emails, g.Email)
				}
				opens[g.Email] = append(opens[g.Email], o.opens(g))
			}
			values := make([]complete.Value, len(emails))
			for i, email := range emails {
				values[i] = complete.Value{Value: email, Description: strings.Join(opens[email], ", ")}
			}
			return values, nil
		})
}
