// Package memberscmd is what the members and admins subcommands of bp pg,
// bp p and bp g share: adding and removing several members, or their
// admin role, in a group or a project.
package memberscmd

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
)

// Owner is what members belong to: a project group, a project or a group
// of members.
type Owner struct {
	// Complete completes it, as the first argument.
	Complete complete.Func
	// Find resolves it: its id and name.
	Find func(ctx context.Context, r *refs.Resolver, ref string) (uuid.UUID, string, error)
	// After, when set, runs once the members of the owner found changed.
	After func(ctx context.Context, r *refs.Resolver) error
}

// Change makes one change to one member of an owner.
type Change func(ctx context.Context, c *api.ClientWithResponses, owner, user uuid.UUID, ws api.WorkspaceHeader) error

// Done says what a change did: member in owner, both by name.
type Done func(owner, member string) string

// Command returns a subcommand taking <owner> <member>..., which resolves
// them all first, then makes change to each member and says done once.
func Command(st *app.State, cmd *cli.Command, owner Owner, change Change, done Done) *cli.Command {
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		return run(ctx, st, cmd, owner, change, done)
	}
	return complete.Set(cmd, complete.Spec{
		Args: []complete.Func{owner.Complete},
		Rest: refs.CompleteMembers(st),
	})
}

// NoContent is an answer without a body: its error alone.
func NoContent[R any](_ *R, err error) error {
	return err
}

func run(ctx context.Context, st *app.State, cmd *cli.Command, owner Owner, change Change, done Done) error {
	if cmd.Args().Len() < 2 {
		return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
	}
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return err
	}
	r := refs.New(st, ws, c)
	id, name, err := owner.Find(ctx, r, cmd.Args().First())
	if err != nil {
		return err
	}
	members := make([]*refs.Member, 0, cmd.Args().Len()-1)
	for _, ref := range cmd.Args().Slice()[1:] {
		m, errMember := r.Member(ctx, ref)
		if errMember != nil {
			return errMember
		}
		members = append(members, m)
	}
	lines := make([]string, len(members))
	for i, m := range members {
		if err = change(ctx, c, id, m.ID, r.Workspace()); err != nil {
			return st.APIError(ws, err)
		}
		label := m.Email
		if label == "" {
			label = cmd.Args().Get(i + 1)
		}
		lines[i] = done(name, label)
	}
	if owner.After != nil {
		if err = owner.After(ctx, r); err != nil {
			return err
		}
	}
	return st.Printer.Message(members, strings.Join(lines, "\n"))
}
