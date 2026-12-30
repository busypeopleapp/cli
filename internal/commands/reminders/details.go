package reminders

import (
	"context"
	"errors"
	"strconv"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// details are a reminder shown over the list, with what it is linked to.
type details struct {
	reminder shown
	title    string
	fields   []output.Field
	// editable is that its text and its date can change.
	editable bool
	pager    *tui.Pager
}

// detailsMsg is the reminder to show, read.
type detailsMsg struct{ details *details }

// showDetails reads what r is linked to, then shows it. It hands the
// terminal over: the keys of a private chat may need their passphrase.
func (v *View) showDetails(r api.DocumentsReminderOutput) tea.Cmd {
	var d *details
	return tui.Exec(v.ctx, v.env, func(ctx context.Context, _ tui.Env) error {
		// Why a message can't be read is left to bp rem show.
		link, _ := v.o.linked(ctx, v.st, &r)
		d = v.describe(ctx, r, link)
		return nil
	}, func(err error) tea.Msg {
		if err != nil {
			return tui.StatusMsg{Text: err.Error(), Level: tui.StatusBad}
		}
		return detailsMsg{details: d}
	})
}

// describe reads the names r shows, and whether it can be edited.
func (v *View) describe(ctx context.Context, r api.DocumentsReminderOutput, link *linked) *details {
	s := shown{DocumentsReminderOutput: r, Link: link}
	return &details{
		reminder: s, title: v.o.title(v.st, s), fields: v.o.fields(ctx, v.st, s),
		editable: v.o.editable(ctx, v.st, &r) == nil,
	}
}

// open shows d, with the keys that act on it.
func (v *View) open(d *details) {
	loc := v.st.Locale
	r, link := d.reminder.DocumentsReminderOutput, d.reminder.Link
	bound := func(k key.Binding, enabled bool, run func() tea.Cmd) tui.Action {
		return tui.Action{
			Key: k, Run: func(int) tea.Cmd { return run() }, Enabled: func(int) bool { return enabled },
		}
	}
	action := func(k, help string, enabled bool, run func() tea.Cmd) tui.Action {
		return bound(key.NewBinding(key.WithKeys(k), key.WithHelp(k, help)), enabled, run)
	}
	// What it is linked to opens with the keys of the buttons of messages,
	// and in bp with Enter too.
	places := conversation.Places(loc)
	inBP, onWeb := places[0], places[1]
	inBP.SetKeys(append(inBP.Keys(), "enter")...)
	done, off := loc.Get("done"), loc.Get("off")
	if r.Done {
		done = loc.Get("not done")
	}
	if r.Disabled {
		off = loc.Get("back on")
	}
	d.pager = tui.NewPager(v.env, d.title, "\n"+tui.Card(v.env.Theme, "", d.fields, "")).
		Wrap().
		QuitHelp(loc.Get("back")).
		Actions(
			bound(inBP, v.opens(&r), func() tea.Cmd { return v.openLinked(r) }),
			bound(onWeb, link != nil, func() tea.Cmd { return v.openWeb(d) }),
			action("e", loc.Get("edit"), d.editable, func() tea.Cmd { return v.edit(d) }),
			action("d", done, r.Source != sourceTodo, func() tea.Cmd { return v.done(r) }),
			action("x", off, !r.Sent, func() tea.Cmd { return v.off(r) }),
		)
	v.details = d
}

// opens tells whether openLinked can show what r is linked to: not a comment
// whose page or task isn't known (an older server doesn't say), nor a page
// that can't be read.
func (v *View) opens(r *api.DocumentsReminderOutput) bool {
	if r.Document == nil {
		return r.Chat != nil
	}
	p, ok := v.o.place(r)
	return ok && (p.Profile != refs.ProfileComment || p.Page != uuid.Nil || p.Task != 0)
}

// openLinked opens the page or the description of r in the reader, the
// comments of the page or task its comment is on, or its chat as bp chat
// does.
func (v *View) openLinked(r api.DocumentsReminderOutput) tea.Cmd {
	var command []string
	p, _ := v.o.place(&r)
	switch {
	case r.Document == nil:
		command = []string{"chat", r.Chat.String()}
	case p.Page != uuid.Nil:
		command = []string{"docs", "comments", verbList, p.Page.String()}
	case p.Task != 0:
		command = []string{"tasks", "comments", verbList, strconv.FormatInt(p.Task, 10)}
	default:
		return v.openPage(r, v.st.Printer.OpenMarkdown)
	}
	said := ""
	return tui.Exec(v.ctx, v.env, func(ctx context.Context, _ tui.Env) error {
		var err error
		said, err = v.st.RunInside(ctx, command...)
		return err
	}, func(err error) tea.Msg {
		if err != nil && !errors.Is(err, tui.ErrAborted) {
			return tui.StatusMsg{Text: err.Error(), Level: tui.StatusBad}
		}
		return tui.StatusMsg{Text: said, Level: tui.StatusInfo}
	})
}

// openWeb opens in the browser what d is linked to, at its block or message.
func (v *View) openWeb(d *details) tea.Cmd {
	return func() tea.Msg {
		link := v.o.webLink(&d.reminder.DocumentsReminderOutput, d.reminder.Link)
		if v.st.OpenURL == nil {
			return tui.StatusMsg{Text: link.URL, Level: tui.StatusInfo}
		}
		if err := v.st.OpenURL(link.URL); err != nil {
			return tui.StatusMsg{
				Text: v.st.Locale.Get("Can't open the browser (%v): %s", err, link.URL), Level: tui.StatusBad,
			}
		}
		return tui.StatusMsg{Text: link.Opened(v.st.Locale), Level: tui.StatusGood}
	}
}

// edit asks for the changes of d in a form, makes them, then reads the list
// and the details again.
func (v *View) edit(d *details) tea.Cmd {
	picked := v.picked
	var msg tea.Msg
	return tui.Exec(v.ctx, v.env, func(ctx context.Context, env tui.Env) error {
		// As it is now: the list may be old.
		r, err := v.o.reminder(ctx, v.st, d.reminder.Id)
		if isGone(err) {
			msg = v.gone(picked, err)
			return nil
		}
		if err != nil {
			return err
		}
		if err = v.o.editable(ctx, v.st, r); err != nil {
			return err
		}
		c, err := v.o.askChanges(ctx, v.st, env, r)
		if err != nil || c == (changes{}) {
			return err
		}
		r, err = v.o.edit(ctx, v.st, r, c)
		if isGone(err) {
			msg = v.gone(picked, err)
			return nil
		}
		if err != nil {
			return err
		}
		msg = v.reload(
			picked,
			d,
			r,
			v.st.Locale.Get("Reminder changed: %s, %s", v.o.what(v.st, *r), dueSaid(v.st.Locale, *r)),
		)
		return nil
	}, func(err error) tea.Msg {
		if err != nil && !errors.Is(err, tui.ErrAborted) {
			return tui.StatusMsg{Text: err.Error(), Level: tui.StatusBad}
		}
		return msg
	})
}
