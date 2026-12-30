package refs

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/private"
)

// The most the message routes give at once.
const (
	messagesPage = 200
	foundPage    = 100
	// foundOffset is the last offset the search takes.
	foundOffset = 10000
)

// EventMessageCreated is the type of the change of a chat that posts a
// message, which has its number.
const EventMessageCreated = "message.created"

// describedRunes is how much of a message its completion shows.
const describedRunes = 60

// mentioned finds the mentions of members in the text of a message.
var mentioned = regexp.MustCompile(`<@([0-9a-fA-F-]{36})>`)

// MessageRef is the message ref names in the chat: its number there, as bp
// messages ls shows it, or its id. The message itself is nil for an id,
// which no route reads alone.
func (r *Resolver) MessageRef(
	ctx context.Context,
	chat uuid.UUID,
	ref string,
) (uuid.UUID, *api.ChatsMessageOutput, error) {
	if id, err := uuid.Parse(ref); err == nil {
		return id, nil, nil
	}
	missing := exitcode.New(exitcode.NotFound,
		r.st.Locale.Errorf("no message %s in this chat: see bp messages ls", ref))
	seq, err := strconv.ParseInt(ref, 10, 64)
	if err != nil || seq < 1 {
		return uuid.Nil, nil, missing
	}
	page, err := r.MessagesPage(ctx, chat, api.ChatsIdMessagesGetParams{After: new(seq - 1), Limit: new(int32(1))})
	if err != nil {
		return uuid.Nil, nil, err
	}
	if len(page) > 0 && page[0].Seq == seq {
		if private.ReactionOf(&page[0]) != nil {
			return uuid.Nil, nil, missing
		}
		return page[0].Id, &page[0], nil
	}
	// The replies of threads are not among the chat's messages, only in
	// its changes, which the server keeps for a time.
	events, _, err := r.ChatEvents(ctx, chat, seq-1, 1)
	if IsGone(err) || (err == nil && len(events) == 0) {
		return uuid.Nil, nil, missing
	}
	if err != nil {
		return uuid.Nil, nil, err
	}
	if events[0].Seq != seq || events[0].Type != EventMessageCreated {
		return uuid.Nil, nil, missing
	}
	m, err := AsMessage(events[0].Data)
	if err != nil {
		return uuid.Nil, nil, err
	}
	list := []api.ChatsMessageOutput{*m}
	r.private.Open(ctx, chat, list)
	if private.ReactionOf(&list[0]) != nil {
		return uuid.Nil, nil, missing
	}
	return m.Id, &list[0], nil
}

// MessagesPage reads one page of the messages of the chat, oldest first,
// the replies of threads left out. Those of a private chat are opened; the
// ones that only carry a reaction are among them, for private.Fold.
func (r *Resolver) MessagesPage(
	ctx context.Context,
	chat uuid.UUID,
	params api.ChatsIdMessagesGetParams,
) ([]api.ChatsMessageOutput, error) {
	params.XBusypeopleWorkspace = r.id
	res, err := r.c.ChatsIdMessagesGetWithResponse(ctx, chat, &params)
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	if res.JSON200 == nil {
		return nil, nil
	}
	r.private.Open(ctx, chat, res.JSON200.List)
	return res.JSON200.List, nil
}

// LatestMessages reads the messages of the chat from the latest back, page
// by page, and hands each to add until it returns false; those that only
// carry a reaction too, as MessagesPage.
func (r *Resolver) LatestMessages(
	ctx context.Context,
	chat uuid.UUID,
	size int,
	add func(api.ChatsMessageOutput) bool,
) error {
	params := api.ChatsIdMessagesGetParams{Limit: new(int32(min(max(size, 1), messagesPage)))}
	for {
		page, err := r.MessagesPage(ctx, chat, params)
		if err != nil || len(page) == 0 {
			return err
		}
		for _, m := range slices.Backward(page) {
			if !add(m) {
				return nil
			}
		}
		if len(page) < int(*params.Limit) {
			return nil
		}
		params.Before = &page[0].Seq
	}
}

// MessagesFrom reads the messages of the chat from the number from on,
// oldest first, as MessagesPage.
func (r *Resolver) MessagesFrom(ctx context.Context, chat uuid.UUID, from int64) ([]api.ChatsMessageOutput, error) {
	var list []api.ChatsMessageOutput
	after := from - 1
	for {
		page, err := r.MessagesPage(ctx, chat,
			api.ChatsIdMessagesGetParams{After: &after, Limit: new(int32(messagesPage))})
		if err != nil {
			return nil, err
		}
		list = append(list, page...)
		if len(page) < messagesPage {
			return list, nil
		}
		after = page[len(page)-1].Seq
	}
}

// Messages lists the latest messages of the chat opts asks for, oldest
// first, those since since when it isn't zero.
func (r *Resolver) Messages(
	ctx context.Context,
	chat uuid.UUID,
	opts paging.Options,
	since time.Time,
) ([]api.ChatsMessageOutput, error) {
	size := opts.Limit
	if opts.All {
		size = messagesPage
	}
	list, shown := []api.ChatsMessageOutput{}, 0
	err := r.LatestMessages(ctx, chat, size, func(m api.ChatsMessageOutput) bool {
		if m.CreatedAt.Before(since) || (!opts.All && shown >= opts.Limit) {
			return false
		}
		if private.ReactionOf(&m) == nil {
			shown++
		}
		list = append(list, m)
		return true
	})
	slices.Reverse(list)
	return private.Fold(list), err
}

// Thread reads the thread of the message root of the chat: root, then its
// replies, oldest first, as MessagesPage.
func (r *Resolver) Thread(ctx context.Context, chat, root uuid.UUID) ([]api.ChatsMessageOutput, error) {
	params := api.ChatsIdMessagesMessageIdThreadGetParams{XBusypeopleWorkspace: r.id, Limit: new(int32(messagesPage))}
	var list []api.ChatsMessageOutput
	for {
		res, err := r.c.ChatsIdMessagesMessageIdThreadGetWithResponse(ctx, chat, root, &params)
		if err != nil {
			return nil, r.st.APIError(r.ws, err)
		}
		if list == nil {
			first, errRoot := AsMessage(res.JSON200.Root)
			if errRoot != nil {
				return nil, errRoot
			}
			list = append(list, *first)
		}
		replies := res.JSON200.Replies
		list = append(list, replies...)
		if len(replies) < messagesPage {
			r.private.Open(ctx, chat, list)
			return list, nil
		}
		params.After = &replies[len(replies)-1].Seq
	}
}

// Message reads the message m of the chat as it is now, which the thread it
// is in gives: root is its first message, m itself unless it is a reply.
func (r *Resolver) Message(ctx context.Context, chat, root, m uuid.UUID) (*api.ChatsMessageOutput, error) {
	missing := exitcode.New(exitcode.NotFound,
		r.st.Locale.Errorf("no message %s in this chat: see bp messages ls", m))
	if root != m {
		list, err := r.Thread(ctx, chat, root)
		if err != nil {
			return nil, err
		}
		list = private.Fold(list)
		for i := range list {
			if list[i].Id == m {
				return &list[i], nil
			}
		}
		return nil, missing
	}
	res, err := r.c.ChatsIdMessagesMessageIdThreadGetWithResponse(ctx, chat, root,
		&api.ChatsIdMessagesMessageIdThreadGetParams{XBusypeopleWorkspace: r.id, Limit: new(int32(1))})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	first, err := AsMessage(res.JSON200.Root)
	if err != nil {
		return nil, err
	}
	list := []api.ChatsMessageOutput{*first}
	r.private.Open(ctx, chat, list)
	return &list[0], nil
}

// MessageByID reads the message id of the chat, a reply too, opened in a
// private chat: when only its id is known. No route reads a message alone:
// the one that reads around a message starts, for a page of one, at it, or
// at the first message of its thread.
func (r *Resolver) MessageByID(ctx context.Context, chat, id uuid.UUID) (*api.ChatsMessageOutput, error) {
	page, err := r.MessagesPage(ctx, chat, api.ChatsIdMessagesGetParams{Around: &id, Limit: new(int32(1))})
	if err != nil {
		return nil, err
	}
	switch {
	case len(page) == 0:
		return nil, exitcode.New(exitcode.NotFound,
			r.st.Locale.Errorf("no message %s in this chat: see bp messages ls", id))
	case page[0].Id == id:
		return &page[0], nil
	}
	return r.Message(ctx, chat, page[0].Id, id)
}

// Pins reads the pinned messages of the chat, the latest pinned first.
func (r *Resolver) Pins(ctx context.Context, chat uuid.UUID) ([]api.ChatsPinOutput, error) {
	res, err := r.c.ChatsIdPinsGetWithResponse(ctx, chat, &api.ChatsIdPinsGetParams{XBusypeopleWorkspace: r.id})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	if res.JSON200 == nil {
		return []api.ChatsPinOutput{}, nil
	}
	pins := res.JSON200.List
	list := make([]api.ChatsMessageOutput, len(pins))
	for i := range pins {
		m, errMessage := AsMessage(pins[i].Message)
		if errMessage != nil {
			return nil, errMessage
		}
		list[i] = *m
	}
	r.private.Open(ctx, chat, list)
	for i := range pins {
		if err = FromMessage(&pins[i].Message, &list[i]); err != nil {
			return nil, err
		}
	}
	return pins, nil
}

// ChatEvents reads the changes of the chat after the change after, limit
// at most, oldest first, and tells whether more follow. IsGone tells the
// error of a change too old for the server to have kept the next ones.
func (r *Resolver) ChatEvents(
	ctx context.Context,
	chat uuid.UUID,
	after int64,
	limit int32,
) ([]api.ChatsEventOutput, bool, error) {
	res, err := r.c.ChatsIdEventsGetWithResponse(ctx, chat,
		&api.ChatsIdEventsGetParams{XBusypeopleWorkspace: r.id, After: &after, Limit: &limit})
	if err != nil {
		return nil, false, r.st.APIError(r.ws, err)
	}
	if res.JSON200 == nil {
		return nil, false, nil
	}
	return res.JSON200.List, res.JSON200.More, nil
}

// FoundMessages searches the messages params describes, in the order it
// asks for.
func (r *Resolver) FoundMessages(
	ctx context.Context,
	opts paging.Options,
	params api.ChatsSearchGetParams,
) ([]api.ChatsSearchResultOutput, error) {
	params.XBusypeopleWorkspace = r.id
	list := []api.ChatsSearchResultOutput{}
	for len(list) <= foundOffset {
		size := foundPage
		if !opts.All {
			size = min(size, opts.Limit-len(list))
		}
		if size <= 0 {
			break
		}
		params.Offset, params.Limit = new(int32(len(list))), new(int32(size))
		res, err := r.c.ChatsSearchGetWithResponse(ctx, &params)
		if err != nil {
			return nil, r.st.APIError(r.ws, err)
		}
		list = append(list, res.JSON200.List...)
		if !res.JSON200.More || len(res.JSON200.List) == 0 {
			break
		}
	}
	return list, nil
}

// AsMessage is a message the API gives inside another object (a pin, a
// thread, a change of the chat), whose generated type is its own.
func AsMessage(v any) (*api.ChatsMessageOutput, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err //nolint:wrapcheck // Never of an answer just decoded.
	}
	var m api.ChatsMessageOutput
	if err = json.Unmarshal(data, &m); err != nil {
		return nil, err //nolint:wrapcheck // The JSON error says it all.
	}
	return &m, nil
}

// FromMessage writes m in into, a message inside another object: AsMessage
// the other way round.
func FromMessage[T any](into *T, m *api.ChatsMessageOutput) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err //nolint:wrapcheck // As above.
	}
	var fresh T
	if err = json.Unmarshal(data, &fresh); err != nil {
		return err //nolint:wrapcheck // As above.
	}
	*into = fresh
	return nil
}

// MentionedIDs are the members text, the body of a message, mentions.
func MentionedIDs(text string) []uuid.UUID {
	var ids []uuid.UUID
	for _, found := range mentioned.FindAllStringSubmatch(text, -1) {
		if id, err := uuid.Parse(found[1]); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// MentionNames writes the mentions of text, the body of a message, as @ and
// the name of the member, by id in names, or the id of one it lacks.
func MentionNames(text string, names map[uuid.UUID]string) string {
	return mentioned.ReplaceAllStringFunc(text, func(found string) string {
		id, err := uuid.Parse(strings.Trim(found, "<@>"))
		if err != nil {
			return found
		}
		if name := names[id]; name != "" {
			return PrefixPerson + name
		}
		return PrefixPerson + id.String()
	})
}

// CompleteMessages completes the latest messages of the chat a command line
// names, as chat gives it: their numbers, the latest first, described by
// who wrote what. The replies of threads are left out.
func CompleteMessages(st *app.State, chat func(cmd *cli.Command) string) complete.Func {
	return completeMessages(st, chat, func(m *api.ChatsMessageOutput) bool {
		return m.Kind != api.ChatsMessageOutputKindSystem
	})
}

// CompletePolls is CompleteMessages, of polls only; those that take votes
// when open.
func CompletePolls(st *app.State, chat func(cmd *cli.Command) string, open bool) complete.Func {
	return completeMessages(st, chat, func(m *api.ChatsMessageOutput) bool {
		return m.Poll != nil && (!open || !m.Poll.Closed)
	})
}

// CompleteActions is CompleteMessages, of those with buttons only.
func CompleteActions(st *app.State, chat func(cmd *cli.Command) string) complete.Func {
	return completeMessages(st, chat, func(m *api.ChatsMessageOutput) bool {
		actions, _ := deref(m.Payload)["actions"].([]any)
		return len(actions) > 0
	})
}

// MessageLine is the text of m on one line, cut to most characters.
func MessageLine(text string, most int) string {
	line := []rune(strings.Join(strings.Fields(text), " "))
	if len(line) > most {
		line = append(line[:most:most], '…')
	}
	return string(line)
}

// IsGone tells whether err is a 410: what is asked was dropped by the
// server for its age.
func IsGone(err error) bool {
	e, ok := errors.AsType[*api.APIError](err)
	return ok && e.Status == http.StatusGone
}

// described is what the completion says of m: its text and files, or what
// it is.
func (r *Resolver) described(m *api.ChatsMessageOutput, names map[uuid.UUID]string) string {
	switch {
	case private.Encrypted(m):
		return private.Label(r.st.Locale, m)
	case m.Kind == api.ChatsMessageOutputKindCall:
		return r.st.Locale.Get("a call")
	}
	parts := []string{MentionNames(deref(m.Body), names)}
	for _, f := range deref(m.Files) {
		parts = append(parts, "["+f.Name+"]")
	}
	return MessageLine(strings.Join(parts, " "), describedRunes)
}

// completeMessages completes the messages of a chat that keep takes.
func completeMessages(
	st *app.State,
	chat func(cmd *cli.Command) string,
	keep func(m *api.ChatsMessageOutput) bool,
) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		ref := chat(cmd)
		if ref == "" {
			return nil, nil
		}
		// Not Cached: the message wanted is often the one just posted.
		ws, client, err := st.Session(ctx, "")
		if err != nil {
			return nil, err
		}
		r := New(st, ws, client)
		c, err := r.Chat(ctx, ref)
		if err != nil {
			return nil, err
		}
		list, err := r.MessagesPage(ctx, c.Id, api.ChatsIdMessagesGetParams{Limit: new(int32(app.DefaultLimit))})
		if err != nil {
			return nil, err
		}
		var people []uuid.UUID
		for i := range list {
			people = append(append(people, deref(list[i].Author)), MentionedIDs(deref(list[i].Body))...)
		}
		// Without their names, people show as their ids.
		names, _ := r.MemberNames(ctx, nil, people...)
		values := make([]complete.Value, 0, len(list))
		for _, m := range slices.Backward(list) {
			if m.DeletedAt == nil && private.ReactionOf(&m) == nil && keep(&m) {
				values = append(values, complete.Value{
					Value:       strconv.FormatInt(m.Seq, 10),
					Description: names[deref(m.Author)] + ": " + r.described(&m, names),
				})
			}
		}
		return values, nil
	}
}
