package messages

import (
	"context"
	"errors"
	"strconv"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/botforms"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/formview"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// flagNoBrowser prints a link rather than opening it.
const flagNoBrowser = "no-browser"

func actCommand(st *app.State) *cli.Command {
	loc := st.Locale
	cmd := onMessage(st, &cli.Command{
		Name:      "act",
		Usage:     loc.Get("Use a button under the message of a bot"),
		ArgsUsage: loc.Get("<chat> <message> <button>"),
		Description: loc.Get(
			"A button is named by its number, as bp messages ls shows it with where it leads. One that tells the bot something does so at once. The others lead to a page of BusyPeople or a site. In interactive mode, bp asks where to open what it can show itself: o in bp, w on the web; the rest opens in the browser, as everything does with --web. Otherwise the link is printed.\n\nOne that opens a form of the bot asks its questions on a terminal, then waits for the bot. Leaving keeps the form open, and the same button opens it again. In the plain and JSON modes, the form is printed: bp forms submit sends it.",
		),
		Flags: []cli.Flag{
			refs.WebFlag(st),
			&cli.BoolFlag{Name: flagNoBrowser, Usage: loc.Get("Print the link rather than opening it")},
			formview.WaitFlag(st),
		},
	}, 3, 3, func(ctx context.Context, cmd *cli.Command, o *opened, t target) error {
		n, err := strconv.Atoi(cmd.Args().Get(2))
		if err != nil {
			return app.UsageError{Err: loc.Errorf(
				"%s is not the number of a button: see bp messages ls", cmd.Args().Get(2))}
		}
		m, err := o.current(ctx, t)
		if err != nil {
			return err
		}
		a, err := o.calls.Action(ctx, m, n)
		if err != nil {
			return err
		}
		if a.Target == conversation.TargetForm {
			return o.fill(ctx, cmd, m, a)
		}
		link, err := o.calls.Use(ctx, m, a)
		if err != nil {
			return err
		}
		if link == nil {
			return st.Printer.Message(nil, loc.Get("button %d of the message %d used: %s", n, m.Seq, a.Name))
		}
		return show(ctx, st, cmd, a, link)
	})
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{
		refs.CompleteChats(st), refs.CompleteActions(st, argChat), completeButtons(st),
	}})
}

// fill opens the form of the button a of m, or goes on with it: its
// questions on a terminal, as it is otherwise.
func (o *opened) fill(ctx context.Context, cmd *cli.Command, m *api.ChatsMessageOutput, a *conversation.Action) error {
	loc := o.st.Locale
	c := botforms.Client{St: o.st, WS: o.ws, R: o.r}
	s, err := c.Open(ctx, m.Chat, m.Id, a.Key)
	if err != nil {
		return err
	}
	limit := cmd.Duration(formview.FlagWait)
	env, views := o.st.Printer.Views()
	if !views {
		return formview.WaitAndPrint(ctx, c, s, limit)
	}
	if s, err = (&formview.Filler{Forms: c, Env: env, Wait: limit}).Fill(ctx, s); err != nil {
		return err
	}
	if err = o.st.Printer.Message(nil, formview.Ending(loc, s)); err != nil {
		return err
	}
	opens, ok := conversation.Opens(s.Open)
	if !ok {
		return nil
	}
	opens.Name = o.text.Leads(opens)
	link, err := o.calls.Use(ctx, m, opens)
	if err != nil {
		return err
	}
	return show(ctx, o.st, cmd, opens, link)
}

// show opens link, where a leads: in bp or on the web, asked in the
// interactive mode when bp can show it and no flag tells.
func show(ctx context.Context, st *app.State, cmd *cli.Command, a *conversation.Action, link *refs.Link) error {
	web, printOnly := cmd.Bool(refs.FlagWeb), cmd.Bool(flagNoBrowser)
	if env, views := st.Printer.Views(); views && !web && !printOnly && a.Viewable() {
		chosen, err := tui.Choose(ctx, env, a.Name, conversation.Places(env.Locale)...)
		if err != nil {
			return err
		}
		if chosen == 0 {
			return st.RunCommand(ctx, a.Command(link)...)
		}
	}
	return refs.Browse(st, *link, printOnly || (st.Printer.Mode() != output.Interactive && !web))
}

// current is the message t names as it is now.
func (o *opened) current(ctx context.Context, t target) (*api.ChatsMessageOutput, error) {
	if t.message != nil && t.message.ThreadRoot == nil {
		return t.message, nil // Just read; a reply comes from an older change.
	}
	m, err := o.r.Message(ctx, o.chat.Id, t.root(), t.id)
	if code, ok := errors.AsType[*exitcode.Error](err); ok && t.message == nil &&
		code.ExitCode() == exitcode.NotFound {
		// Maybe a reply, which no route finds by its id alone.
		return nil, exitcode.New(exitcode.NotFound, o.st.Locale.Errorf(
			"no message %s in this chat; name a reply by its number", t.ref))
	}
	return m, err
}

// completeButtons completes the buttons that work of the message a command
// line names: their numbers, described by their name and where they lead.
func completeButtons(st *app.State) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		if cmd.Args().Len() < 2 {
			return nil, nil
		}
		ws, c, err := st.Session(ctx, "")
		if err != nil {
			return nil, err
		}
		o := &opened{st: st, ws: ws, r: refs.New(st, ws, c), text: conversation.NewText(st.Locale)}
		if o.chat, err = o.r.Chat(ctx, cmd.Args().First()); err != nil {
			return nil, err
		}
		t, err := o.target(ctx, cmd.Args().Get(1))
		if err != nil {
			return nil, err
		}
		m, err := o.current(ctx, t)
		if err != nil {
			return nil, err
		}
		o.administer(ctx, *m)
		var values []complete.Value
		for _, a := range o.text.Shown(m) {
			if a.Usable() {
				values = append(values, complete.Value{
					Value: strconv.Itoa(a.Number), Description: a.Name + " → " + o.text.Leads(&a),
				})
			}
		}
		return values, nil
	}
}

// administer reads whether the user is an admin of the workspace, when
// messages have buttons only admins see. They stay hidden when it can't be
// read.
func (o *opened) administer(ctx context.Context, messages ...api.ChatsMessageOutput) {
	if !o.text.Admin && conversation.ForAdmins(o.st.Locale, messages...) {
		o.text.Admin, _ = o.r.Administers(ctx)
	}
}
