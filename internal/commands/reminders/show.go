package reminders

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/refs"
)

// maxExtract is how much of a message a reminder shows, in characters.
const maxExtract = 140

// defaultClock is when a reminder without a time is sent.
const defaultClock = "09:00"

// kindMessage is the kind of what a reminder about a message is linked to.
const kindMessage = "message"

// shown is a reminder as bp rem show gives it in JSON: the API's, with what
// it is linked to.
type shown struct {
	api.DocumentsReminderOutput

	Link *linked `json:"link"`
}

// linked is what a reminder is linked to: a page, a comment, a description, a
// chat, or a message of a chat.
type linked struct {
	// Kind is page, comment, task_description, milestone_description, chat or
	// message.
	Kind string `json:"kind"`
	// Name is the page's or the chat's, the person's for a direct chat; a
	// comment and a description, without any, say what they are.
	Name string `json:"name"`
	URL  string `json:"url"`
	// Author and Extract are those of the message.
	Author  string `json:"author,omitempty"`
	Extract string `json:"extract,omitempty"`
}

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "show",
		Aliases:   []string{"view"},
		Usage:     loc.Get("Show a reminder, its description and what it is linked to"),
		ArgsUsage: loc.Get("<reminder id>"),
		Description: loc.Get(
			"One of my reminders, or one I set for someone: its page, its chat or the message it is about come with the address that opens them.",
		),
		Flags:  []cli.Flag{refs.WebFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error { return runShow(ctx, st, cmd) },
	}, complete.Spec{Args: []complete.Func{completeShown(st)}})
}

func runShow(ctx context.Context, st *app.State, cmd *cli.Command) error {
	id, err := reminderArg(ctx, st, cmd, completeShown(st))
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	r, err := o.reminder(ctx, st, id)
	if err != nil {
		return err
	}
	link, trouble := o.linked(ctx, st, r)
	if cmd.Bool(refs.FlagWeb) {
		return refs.Browse(st, o.webLink(r, link), false)
	}
	if trouble != nil {
		if err = st.Printer.Notice(trouble.Error()); err != nil {
			return err
		}
	}
	s := shown{DocumentsReminderOutput: *r, Link: link}
	return st.Printer.Titled(s, output.Field{Label: st.Locale.Get("Title"), Value: o.title(st, s)},
		o.fields(ctx, st, s))
}

// webLink is where r, linked to link, leads on the web: the user's reminders
// for one that stands alone.
func (o *opened) webLink(r *api.DocumentsReminderOutput, link *linked) refs.Link {
	switch {
	case link == nil:
		return o.r.RemindersLink()
	case r.Document != nil:
		if p, ok := o.place(r); ok {
			return p.Link
		}
		return o.r.PageLink(*r.Document)
	}
	return refs.Link{Kind: refs.KindChat, ID: r.Chat.String(), URL: link.URL}
}

// reminder reads one of the user's reminders, or one they set for someone.
func (o *opened) reminder(ctx context.Context, st *app.State, id uuid.UUID) (*api.DocumentsReminderOutput, error) {
	res, err := o.c.DocumentsRemindersReminderIdGetWithResponse(ctx, id,
		&api.DocumentsRemindersReminderIdGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	switch {
	case status(err) == http.StatusNotFound:
		return nil, exitcode.New(exitcode.NotFound, st.Locale.Errorf(
			"no reminder %s of mine or that I set for someone, or I can't see its page or its chat any more: see bp rem ls",
			id,
		))
	case status(err) == http.StatusMethodNotAllowed:
		return nil, o.tooOld(st)
	case err != nil:
		return nil, st.APIError(o.ws, err)
	}
	o.locate(ctx, *res.JSON200)
	return res.JSON200, nil
}

// tooOld is the error of a server without the descriptions of reminders. It
// has the address of a reminder, to change it, but doesn't give one there.
func (o *opened) tooOld(st *app.State) error {
	return exitcode.New(exitcode.ServerTooOld, st.Locale.Errorf(
		"the server of %s is too old: its reminders have no description, and can't be shown alone nor edited",
		o.ws.Host,
	))
}

// linked reads what r is linked to, nil for a reminder that stands alone. A
// message deleted, or that can't be read, leaves its chat; the error is then
// why the messages of a private chat can't be read on this machine.
func (o *opened) linked(ctx context.Context, st *app.State, r *api.DocumentsReminderOutput) (*linked, error) {
	switch {
	case r.Document != nil:
		if p, ok := o.place(r); ok {
			return &linked{Kind: p.Profile, Name: p.Label, URL: p.Link.URL}, nil
		}
		return &linked{
			Kind: refs.KindPage, Name: st.Locale.Get("Untitled page"), URL: o.r.PageLink(*r.Document).URL,
		}, nil
	case r.Chat == nil:
		return nil, nil //nolint:nilnil // It is linked to nothing.
	}
	l := &linked{Kind: refs.KindChat, Name: chatName(st, r), URL: o.r.ChatLink(*r.Chat).URL}
	c, err := o.r.Chat(ctx, r.Chat.String())
	if err != nil {
		return l, nil //nolint:nilerr // Left since: the reminder says enough.
	}
	l.Name = conversation.Clean(o.r.ChatNames(ctx, *c)[c.Id])
	if r.Message == nil {
		return l, nil
	}
	errFollow := o.r.Private().Follow(ctx, c)
	m, err := o.r.MessageByID(ctx, c.Id, *r.Message)
	if err != nil || m.DeletedAt != nil || private.Encrypted(m) || private.ReactionOf(m) != nil {
		return l, cmp.Or(errFollow, o.r.Private().Problem())
	}
	text := conversation.NewText(st.Locale)
	// Without their names, people show as their ids.
	text.Names, _ = o.r.MemberNames(ctx, nil, conversation.People(*m)...)
	l.Kind, l.URL = kindMessage, o.r.MessageLink(m).URL
	l.Author, l.Extract = conversation.Clean(text.Author(m)), conversation.Clean(text.Line(m, maxExtract))
	return l, nil
}

// fields are what the reminder s shows under its title, its description last
// and set apart.
func (o *opened) fields(ctx context.Context, st *app.State, s shown) []output.Field {
	loc := st.Locale
	var fields []output.Field
	add := func(label, text string) {
		if text != "" {
			fields = append(fields, output.Field{Label: label, Value: text})
		}
	}
	add(loc.Get("Id"), s.Id.String())
	theirs := moment(&s.DocumentsReminderOutput)
	at := func(t time.Time) string {
		return i18n.DateTime(loc, t.Local()) //nolint:gosmopolitan // Shown to the user, in their time.
	}
	add(loc.Get("When"), inWords(loc, theirs))
	me := o.me(ctx)
	zone := loc.Get("the one of the member reminded")
	if s.User == me {
		zone = loc.Get("the one of my profile")
	}
	add(loc.Get("Time zone"), cmp.Or(conversation.Clean(deref(s.Zone)), zone))
	if here := s.DueAt.Local().Format(isoMoment); here != theirs && here != theirs+" "+defaultClock {
		add(loc.Get("Here"), at(s.DueAt))
	}
	add(loc.Get("State"), stateOf(st, s.DocumentsReminderOutput, time.Now()))
	if s.SentAt != nil {
		add(loc.Get("Sent"), at(*s.SentAt))
	}
	// A name that can't be read shows as the one of a member gone.
	names, _ := o.r.MemberNames(ctx, nil, others(me, s.User, deref(s.CreatedBy))...)
	person := func(id uuid.UUID) string {
		if id == me {
			return loc.Get("me")
		}
		return cmp.Or(conversation.Clean(names[id]), loc.Get("Former member"))
	}
	if s.CreatedBy != nil {
		add(loc.Get("Set by"), person(*s.CreatedBy))
	}
	if s.User != me {
		add(loc.Get("For"), person(s.User))
	}
	if s.Link != nil {
		fields = append(fields, s.Link.fields(st)...)
	}
	if description := conversation.CleanLines(deref(s.Description)); description != "" {
		fields = append(fields, output.Field{}, output.Field{Label: loc.Get("Description"), Value: description})
	}
	return fields
}

// fields are what l shows, with the address that opens it.
func (l *linked) fields(st *app.State) []output.Field {
	loc := st.Locale
	var fields []output.Field
	add := func(label, text string) {
		if text != "" {
			fields = append(fields, output.Field{Label: label, Value: text})
		}
	}
	switch l.Kind {
	case refs.ProfilePage:
		add(loc.Get("Page"), l.Name)
	case refs.KindChat, kindMessage:
		add(loc.Get("Chat"), l.Name)
	default:
		add(loc.Get("About"), l.Name)
	}
	switch {
	case l.Kind != kindMessage:
	case l.Author == "": // Of the chat itself.
		add(loc.Get("Message"), l.Extract)
	default:
		add(loc.Get("Message"), l.Author+": "+l.Extract)
	}
	add(loc.Get("Link"), l.URL)
	return fields
}

// title is what the reminder s reminds of: its note, else the name of what
// it is linked to.
func (o *opened) title(st *app.State, s shown) string {
	if deref(s.Note) == "" && s.Link != nil {
		return s.Link.Name
	}
	return o.what(st, s.DocumentsReminderOutput)
}

// moment is when r is set for, in its own time zone: its day, and its time
// unless it is for the whole day.
func moment(r *api.DocumentsReminderOutput) string {
	if r.Time == nil {
		return r.Date
	}
	return r.Date + " " + *r.Time
}

// isoMoment is a date and time as moment writes it.
const isoMoment = time.DateOnly + " 15:04"

// inWords is a date of moment as people of loc write it, else as it is.
func inWords(loc i18n.Locale, date string) string {
	if t, err := time.Parse(time.DateOnly, date); err == nil {
		return i18n.Date(loc, t)
	}
	if t, err := time.Parse(isoMoment, date); err == nil {
		return i18n.DateTime(loc, t)
	}
	return date
}

// me is the user, the zero id when it can't be read.
func (o *opened) me(ctx context.Context) uuid.UUID {
	m, err := o.r.Member(ctx, refs.Me)
	if err != nil {
		return uuid.UUID{}
	}
	return m.ID
}

// reminderArg is the only argument of cmd, a reminder's id, asked in
// interactive mode among those of completion.
func reminderArg(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	completion complete.Func,
) (uuid.UUID, error) {
	args, err := st.Args(ctx, cmd,
		app.Field{Title: st.Locale.Get("Reminder"), Required: true, Complete: completion})
	if err != nil {
		return uuid.UUID{}, err
	}
	if len(args) != 1 {
		return uuid.UUID{}, app.UsageError{Err: st.Locale.Errorf("%s takes one reminder id", cmd.FullName())}
	}
	return reminderID(st, args[0])
}

// others are the members of ids but me, and the zero id.
func others(me uuid.UUID, ids ...uuid.UUID) []uuid.UUID {
	return slices.DeleteFunc(ids, func(id uuid.UUID) bool { return id == me || id == uuid.Nil })
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
