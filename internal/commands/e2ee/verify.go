package e2ee

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

const flagCode = "code"

// safety is the safety code with somebody.
type safety struct {
	User     uuid.UUID `json:"user"`
	Name     string    `json:"name"`
	Code     string    `json:"code"`
	Verified bool      `json:"verified"`
}

// verification is somebody verified.
type verification struct {
	User uuid.UUID `json:"user"`
	Name string    `json:"name"`
	// Changed is an identity they changed since: to verify again.
	Changed    bool      `json:"changed"`
	VerifiedAt time.Time `json:"verified_at"`
}

func verifyCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onMember(st, &cli.Command{
		Name:  "verify",
		Usage: loc.Get("Check that nobody stands between somebody and me, by comparing our safety code"),
		Description: loc.Get(
			"Compare the code with the one their app shows, face to face or in a call. In scripts, the code is only shown, unless --code gives the one they see: the same marks them verified.",
		),
		Flags: []cli.Flag{&cli.StringFlag{
			Name: flagCode, Usage: loc.Get("the `code` they see: marks them verified when it is the same"),
		}},
	}, func(ctx context.Context, cmd *cli.Command, o *opened, m *refs.Member) error {
		return o.verify(ctx, cmd, m)
	})
}

func unverifyCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onMember(st, &cli.Command{
		Name:  "unverify",
		Usage: loc.Get("No longer show somebody as verified"),
	}, func(ctx context.Context, _ *cli.Command, o *opened, m *refs.Member) error {
		if _, err := o.d.Client.E2eeVerificationsUserIdDeleteWithResponse(ctx, m.ID); err != nil {
			return o.explain(err)
		}
		name := o.nameOf(ctx, m)
		return st.Printer.Message(safety{User: m.ID, Name: name}, loc.Get("%s is no longer verified", name))
	})
}

func verificationsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "verifications",
		Aliases: []string{"ver"},
		Usage:   loc.Get("List the people I verified, and those whose identity changed since"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, _, err := locate(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.verifications(ctx)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("VERIFIED"), loc.Get("NOTE")).
				Empty(loc.Get("Nobody verified."))
			for _, v := range list {
				note := ""
				if v.Changed {
					note = loc.Get("identity changed since: verify again")
				}
				if err = w.Add(v, v.User.String(), v.Name, conversation.Moment(loc, v.VerifiedAt), note); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

// onMember completes cmd, whose only argument is a member, asked for
// without it in the interactive mode, and gives them to run.
func onMember(
	st *app.State, cmd *cli.Command,
	run func(ctx context.Context, cmd *cli.Command, o *opened, m *refs.Member) error,
) *cli.Command {
	cmd.ArgsUsage = st.Locale.Get("<member>")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		args, err := st.Args(ctx, cmd,
			app.Field{Title: st.Locale.Get("Member"), Required: true, Complete: refs.CompleteMembers(st)})
		if err != nil {
			return err
		}
		if len(args) != 1 {
			return usage(st, cmd)
		}
		o, err := openReady(ctx, st)
		if err != nil {
			return err
		}
		m, err := o.r.Member(ctx, args[0])
		if err != nil {
			return err
		}
		if m.ID == o.d.User {
			return app.UsageError{Err: st.Locale.Errorf("this is about somebody else than me")}
		}
		return run(ctx, cmd, o, m)
	}
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{refs.CompleteMembers(st)}})
}

func (o *opened) verify(ctx context.Context, cmd *cli.Command, m *refs.Member) error {
	loc := o.st.Locale
	p, err := o.d.Peer(ctx, m.ID)
	if err != nil {
		return o.explain(err)
	}
	s := safety{User: m.ID, Name: o.nameOf(ctx, m), Code: strings.Join(p.Lines(), " ")}
	env, asks := o.st.Printer.Views()
	switch {
	case cmd.IsSet(flagCode):
		if s.Verified = p.Same(cmd.String(flagCode)); !s.Verified {
			return exitcode.New(exitcode.Conflict, loc.Errorf(
				"the codes are not the same: %s may not be who I am writing to. Nothing was marked", s.Name))
		}
	case asks:
		// --yes is not enough: it would mark a code nobody compared.
		if err = o.st.Printer.Notice(strings.Join(append(
			[]string{loc.Get("Safety code with %s:", s.Name), ""}, append(p.Lines(), "")...,
		), "\n")); err != nil {
			return err
		}
		if s.Verified, err = tui.Confirm(ctx, env, loc.Get("Does %s see the same code?", s.Name), false); err != nil {
			return err
		}
		if !s.Verified {
			return exitcode.New(exitcode.Failure, loc.Errorf("nothing done"))
		}
	default:
		return o.st.Printer.Object(s, []output.Field{
			{Label: loc.Get("Member"), Value: s.Name},
			{Label: loc.Get("Safety code"), Value: s.Code},
		})
	}
	if err = o.d.Verify(ctx, p); err != nil {
		return o.explain(err)
	}
	return o.st.Printer.Message(s, loc.Get("%s is verified", s.Name))
}

// nameOf names a member found, one given by id being looked up.
func (o *opened) nameOf(ctx context.Context, m *refs.Member) string {
	return cmp.Or(m.Name, m.Email, o.people(ctx, m.ID)[m.ID])
}

// verifications are the people the user verified.
func (o *opened) verifications(ctx context.Context) ([]verification, error) {
	res, err := o.d.Client.E2eeVerificationsGetWithResponse(ctx)
	if err != nil {
		return nil, o.explain(err)
	}
	ids := make([]uuid.UUID, 0, len(res.JSON200.List))
	for _, v := range res.JSON200.List {
		ids = append(ids, v.Peer)
	}
	names := o.people(ctx, ids...)
	list := make([]verification, 0, len(ids))
	for _, v := range res.JSON200.List {
		list = append(
			list,
			verification{User: v.Peer, Name: names[v.Peer], Changed: v.Changed, VerifiedAt: v.VerifiedAt},
		)
	}
	return list, nil
}
