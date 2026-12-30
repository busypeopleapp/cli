// Package presence is bp presence: who is there in the workspace, and the
// status of the user.
package presence

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// Command is bp presence.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:     "presence",
		Usage:    loc.Get("See who is there, and set my status"),
		Commands: []*cli.Command{getCommand(st), setCommand(st)},
	}
}

// The statuses, from the most to the least there.
var statuses = []api.RealtimePresenceOutputStatus{"online", "away", "dnd", offline}

const offline api.RealtimePresenceOutputStatus = "offline"

// person is the presence of a member, named.
type person struct {
	api.RealtimePresenceOutput

	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

func getCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "get",
		Usage:     loc.Get("Show who is there: everyone connected, or the members given"),
		ArgsUsage: loc.Get("[member...]"),
		Description: loc.Get(
			"online, away, dnd (do not disturb) or offline. Someone idle on all their devices is away too.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, c, err := st.Session(ctx, "")
			if err != nil {
				return err
			}
			list, err := people(ctx, refs.New(st, ws, c), cmd.Args().Slice())
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("STATUS"), loc.Get("LAST SEEN")).
				Empty(loc.Get("Nobody is connected."))
			for _, p := range list {
				seen := ""
				if p.Status == offline && p.LastSeen != nil {
					seen = conversation.Moment(loc, *p.LastSeen)
				}
				if err = w.Add(p, p.User.String(), p.Name, string(p.Status), seen); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Rest: refs.CompleteMembers(st)})
}

func setCommand(st *app.State) *cli.Command {
	loc := st.Locale
	const online, away, dnd = "online", "away", "dnd"
	return complete.Set(&cli.Command{
		Name:      "set",
		Usage:     loc.Get("Set my status, in all my workspaces"),
		ArgsUsage: "<online|away|dnd>",
		Description: loc.Get(
			"dnd is do not disturb. The status shows while I am connected, until I set online again; I am offline when no app of mine is connected.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, app.Field{Title: loc.Get("My status"), Choices: []tui.Option[string]{
				{Label: loc.Get("online"), Value: online},
				{Label: loc.Get("away"), Value: away},
				{Label: loc.Get("do not disturb"), Value: dnd},
			}})
			if err != nil {
				return err
			}
			if len(args) != 1 || !slices.Contains([]string{online, away, dnd}, args[0]) {
				return app.UsageError{Err: loc.Errorf("expected arguments: %s", cmd.ArgsUsage)}
			}
			ws, c, err := st.Session(ctx, "")
			if err != nil {
				return err
			}
			body := api.RealtimePutPresenceInput{Status: api.RealtimePutPresenceInputStatus(args[0])}
			if _, err = c.RealtimePresencePutWithResponse(ctx, body); err != nil {
				return st.APIError(ws, err)
			}
			return st.Printer.Message(body, loc.Get("status set: %s", args[0]))
		},
	}, complete.Spec{Args: []complete.Func{complete.Words(online, away, dnd)}})
}

// people are the members named, in their order, or everyone who is there,
// by status then by name.
func people(ctx context.Context, r *refs.Resolver, named []string) ([]person, error) {
	var members []refs.Member
	var err error
	if len(named) == 0 {
		if members, err = r.People(ctx); err != nil {
			return nil, err
		}
	}
	for _, name := range named {
		m, errMember := r.Member(ctx, name)
		if errMember != nil {
			return nil, errMember
		}
		members = append(members, *m)
	}
	ids := make([]uuid.UUID, len(members))
	for i, m := range members {
		ids[i] = m.ID
	}
	there, err := r.Presence(ctx, ids...)
	if err != nil {
		return nil, err
	}
	// me and an id have no name yet. Without it, people show as their ids.
	names := map[uuid.UUID]string{}
	for _, m := range members {
		if m.Name != "" {
			names[m.ID] = m.Name
		}
	}
	names, _ = r.MemberNames(ctx, names, ids...)
	var list []person
	for _, m := range members {
		p, member := there[m.ID]
		if !member || (len(named) == 0 && p.Status == offline) {
			continue
		}
		list = append(list, person{
			RealtimePresenceOutput: p, Name: cmp.Or(names[m.ID], m.ID.String()), Email: m.Email,
		})
	}
	if len(named) == 0 {
		slices.SortStableFunc(list, func(a, b person) int {
			return cmp.Or(
				cmp.Compare(slices.Index(statuses, a.Status), slices.Index(statuses, b.Status)),
				strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			)
		})
	}
	return list, nil
}
