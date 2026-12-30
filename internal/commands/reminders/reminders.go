// Package reminders is bp reminders (rem): the user's reminders (dates of
// pages, to-dos, /remindme from chats, and reminders set alone), those
// they set for others, and setting, marking done, turning off and
// cancelling them. A reminder shows what it is linked to, and those the user
// set for themselves can be edited.
package reminders

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// Command is bp reminders.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        "reminders",
		Aliases:     []string{"rem"},
		Usage:       loc.Get("My reminders, and those I set for others"),
		Description: listDescription(st),
		Flags:       listFlags(st),
		Action:      func(ctx context.Context, cmd *cli.Command) error { return runList(ctx, st, cmd, false) },
		Commands: []*cli.Command{
			listCommand(st),
			countCommand(st),
			showCommand(st),
			addCommand(st),
			editCommand(st),
			doneCommand(st),
			offCommand(st),
			othersCommand(st),
			cancelCommand(st),
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagState: completeState(st)}})
}

// The flags of bp reminders.
const (
	flagState       = "state"
	flagFor         = "for"
	flagChat        = "chat"
	flagMessage     = "message"
	flagNote        = "note"
	flagDescription = "description"
	flagWhen        = "when"
	flagTZ          = "tz"
	flagUndo        = "undo"
)

// The states a list or a count picks.
var states = []string{
	string(api.DocumentsRemindersGetParamsStateOverdue),
	string(api.DocumentsRemindersGetParamsStateUpcoming),
	string(api.DocumentsRemindersGetParamsStateDone),
	string(api.DocumentsRemindersGetParamsStateSent),
	string(api.DocumentsRemindersGetParamsStateDisabled),
}

// opened is a session with its resolver, and the names of the members
// read so far.
type opened struct {
	ws    *session.Workspace
	r     *refs.Resolver
	c     *api.ClientWithResponses
	names map[uuid.UUID]string
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{ws: ws, r: refs.New(st, ws, c), c: c, names: map[uuid.UUID]string{}}, nil
}

func stateFlag(st *app.State) *cli.StringSliceFlag {
	return &cli.StringSliceFlag{
		Name: flagState,
		Usage: st.Locale.Get(
			"only the reminders in these `states`: overdue, upcoming, done, sent or disabled (repeated, or comma-separated)",
		),
	}
}

func completeState(st *app.State) complete.Func {
	loc := st.Locale
	return complete.Static(
		complete.Value{Value: states[0], Description: loc.Get("due, neither done nor turned off")},
		complete.Value{Value: states[1], Description: loc.Get("not due yet")},
		complete.Value{Value: states[2], Description: loc.Get("done, latest first")},
		complete.Value{Value: states[3], Description: loc.Get("sent")},
		complete.Value{Value: states[4], Description: loc.Get("turned off before sent")},
	)
}

// statesOf reads --state, repeated or comma-separated: the states asked,
// in the order of states; none without it.
func statesOf(st *app.State, cmd *cli.Command) ([]string, error) {
	var asked []string
	for _, v := range cmd.StringSlice(flagState) {
		for s := range strings.SplitSeq(v, ",") {
			s = strings.TrimSpace(s)
			if !slices.Contains(states, s) {
				return nil, app.UsageError{
					Err: st.Locale.Errorf("--state takes overdue, upcoming, done, sent or disabled, not %s", s),
				}
			}
			asked = append(asked, s)
		}
	}
	return slices.DeleteFunc(slices.Clone(states), func(s string) bool { return !slices.Contains(asked, s) }), nil
}

// disjoint tells whether no reminder is in two of picked: overdue,
// upcoming and done never overlap; sent and disabled, kept by the API for
// older clients, overlap with them.
func disjoint(picked []string) bool {
	return len(picked) < 2 || !slices.ContainsFunc(picked, func(s string) bool {
		return s == string(api.DocumentsRemindersGetParamsStateSent) ||
			s == string(api.DocumentsRemindersGetParamsStateDisabled)
	})
}

func countCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:  "count",
		Usage: loc.Get("Count my reminders"),
		Flags: []cli.Flag{stateFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 0 {
				return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
			}
			picked, err := statesOf(st, cmd)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			n, err := o.count(ctx, st, picked)
			if err != nil {
				return err
			}
			return st.Printer.Value(api.DocumentsRemindersCountOutput{Count: n}, strconv.FormatInt(n, 10))
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagState: completeState(st)}})
}

// count counts the reminders in the states picked, all without any: a
// count per state when they don't overlap, else the reminders listed.
func (o *opened) count(ctx context.Context, st *app.State, picked []string) (int64, error) {
	if !disjoint(picked) {
		list, err := o.fetchStates(ctx, st, pagingAll, picked)
		return int64(len(list)), err
	}
	if len(picked) == 0 {
		picked = []string{""}
	}
	var n int64
	for _, s := range picked {
		params := &api.DocumentsRemindersCountGetParams{XBusypeopleWorkspace: o.r.Workspace()}
		if s != "" {
			params.State = new(api.DocumentsRemindersCountGetParamsState(s))
		}
		res, err := o.c.DocumentsRemindersCountGetWithResponse(ctx, params)
		if err != nil {
			return 0, st.APIError(o.ws, err)
		}
		n += res.JSON200.Count
	}
	return n, nil
}

// fetchStates reads the user's reminders in the states picked, all
// without any: one list per state, merged by when they are due, each
// reminder once, opts.Limit at most unless opts.All.
func (o *opened) fetchStates(
	ctx context.Context,
	st *app.State,
	opts paging.Options,
	picked []string,
) ([]api.DocumentsReminderOutput, error) {
	if len(picked) == 0 {
		return o.fetch(ctx, st, opts, nil, false)
	}
	var list []api.DocumentsReminderOutput
	for _, s := range picked {
		part, err := o.fetch(ctx, st, opts, &s, false)
		if err != nil {
			return nil, err
		}
		for _, r := range part {
			if !slices.ContainsFunc(list, func(l api.DocumentsReminderOutput) bool { return l.Id == r.Id }) {
				list = append(list, r)
			}
		}
	}
	if len(picked) > 1 {
		slices.SortStableFunc(list, func(a, b api.DocumentsReminderOutput) int { return a.DueAt.Compare(b.DueAt) })
	}
	if !opts.All && len(list) > opts.Limit {
		list = list[:opts.Limit]
	}
	return list, nil
}

// fetch reads the reminders opts asks for: the user's in a state (nil
// for all), or with others those they set for others.
func (o *opened) fetch(
	ctx context.Context,
	st *app.State,
	opts paging.Options,
	s *string,
	others bool,
) ([]api.DocumentsReminderOutput, error) {
	var list []api.DocumentsReminderOutput
	err := paging.Fetch(ctx, opts,
		func(ctx context.Context, rng string) (paging.Page[api.DocumentsReminderOutput], error) {
			body, contentRange, err := o.page(ctx, rng, s, others)
			if err != nil {
				return paging.Page[api.DocumentsReminderOutput]{}, err
			}
			return paging.Page[api.DocumentsReminderOutput]{Items: body.List, ContentRange: contentRange}, nil
		},
		func(r api.DocumentsReminderOutput) error {
			list = append(list, r)
			return nil
		})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	o.locate(ctx, list...)
	return list, nil
}

// locate reads where the documents without a name of list are: comments and
// descriptions have none of their own.
func (o *opened) locate(ctx context.Context, list ...api.DocumentsReminderOutput) {
	var ids []uuid.UUID
	for _, r := range list {
		if r.Document != nil && deref(r.DocumentName) == "" {
			ids = append(ids, *r.Document)
		}
	}
	o.r.Locate(ctx, ids...)
}

// place is where the document of r is: a page the reminder names, else what
// locate read of it. It is false without a document, or for one unknown.
func (o *opened) place(r *api.DocumentsReminderOutput) (refs.Place, bool) {
	if r.Document == nil {
		return refs.Place{}, false
	}
	if name := conversation.Clean(deref(r.DocumentName)); name != "" {
		return refs.Place{Profile: refs.ProfilePage, Label: name, Link: o.r.BlockLink(*r.Document, r.Block)}, true
	}
	p, ok := o.r.Place(*r.Document)
	p.Label = conversation.Clean(p.Label)
	if ok && p.Profile != refs.ProfileComment {
		// The block of a comment is in the comment, not where it shows.
		p.Link = o.r.BlockLink(*r.Document, r.Block)
	}
	return p, ok
}

// page reads one page of reminders, as fetch, with its Content-Range.
func (o *opened) page(
	ctx context.Context,
	rng string,
	s *string,
	others bool,
) (*api.DocumentsRemindersOutput, string, error) {
	if others {
		res, err := o.c.DocumentsRemindersOthersGetWithResponse(ctx,
			&api.DocumentsRemindersOthersGetParams{XBusypeopleWorkspace: o.r.Workspace(), Range: &rng})
		if err != nil {
			return nil, "", err
		}
		body, err := paging.Raw(res.JSON200, res.Body) // 206 is not in the spec.
		return body, res.HTTPResponse.Header.Get("Content-Range"), err
	}
	params := &api.DocumentsRemindersGetParams{XBusypeopleWorkspace: o.r.Workspace(), Range: &rng}
	if s != nil {
		params.State = new(api.DocumentsRemindersGetParamsState(*s))
	}
	res, err := o.c.DocumentsRemindersGetWithResponse(ctx, params)
	if err != nil {
		return nil, "", err
	}
	body, err := paging.Raw(res.JSON200, res.Body) // 206 is not in the spec.
	return body, res.HTTPResponse.Header.Get("Content-Range"), err
}

// reminderID reads a reminder's id.
func reminderID(st *app.State, s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.UUID{}, app.UsageError{Err: st.Locale.Errorf("%s is not a reminder id: see bp rem ls", s)}
	}
	return id, nil
}

// due is when r is due, as shown: its day, and its time unless it is
// for the whole day.
func due(loc i18n.Locale, r api.DocumentsReminderOutput) string {
	if r.Time == nil {
		return i18n.ISODay(loc, r.Date)
	}
	return i18n.Moment(loc, r.DueAt.Local())
}

// dueSaid is due in words, for a message.
func dueSaid(loc i18n.Locale, r api.DocumentsReminderOutput) string {
	if r.Time == nil {
		return inWords(loc, r.Date)
	}
	return i18n.DateTime(loc, r.DueAt.Local())
}

// what is what r reminds of, on one line: its note, else its page, comment
// or description, else its chat.
func (o *opened) what(st *app.State, r api.DocumentsReminderOutput) string {
	if note := conversation.Clean(deref(r.Note)); note != "" {
		return note
	}
	if p, ok := o.place(&r); ok {
		return p.Label
	}
	switch {
	case r.Chat != nil:
		return chatName(st, &r)
	case r.Document != nil:
		return st.Locale.Get("Untitled page")
	}
	return ""
}

// chatName is the chat of r, as the reminder alone names it.
func chatName(st *app.State, r *api.DocumentsReminderOutput) string {
	if name := conversation.Clean(deref(r.ChatName)); name != "" {
		return "#" + name
	}
	return st.Locale.Get("a direct chat")
}

// source says where r comes from.
func (o *opened) source(st *app.State, r api.DocumentsReminderOutput) string {
	loc := st.Locale
	switch r.Source {
	case "mention":
		p, _ := o.place(&r)
		switch p.Profile {
		case refs.ProfileComment:
			return loc.Get("comment")
		case refs.ProfileTaskDescription:
			return loc.Get("task")
		case refs.ProfileMilestoneDescription:
			return loc.Get("milestone")
		}
		return loc.Get("page")
	case sourceTodo:
		return loc.Get("to-do")
	case sourceChat:
		return loc.Get("chat")
	case sourceNote:
		return loc.Get("note")
	}
	return r.Source
}

// stateOf says where r stands, at now: done, turned off, overdue (due,
// sent or not) or upcoming.
func stateOf(st *app.State, r api.DocumentsReminderOutput, now time.Time) string {
	loc := st.Locale
	switch {
	case r.Done:
		return loc.Get("done")
	case r.Disabled:
		return loc.Get("off")
	case r.DueAt.Before(now):
		return loc.Get("overdue")
	}
	return loc.Get("upcoming")
}
