package chatview_test

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/chatview"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	bobID     = testhelpers.BobID
	generalID = "0199c000-0000-7000-8000-000000000001"
	designID  = "0199c000-0000-7000-8000-000000000002"
	directID  = "0199c000-0000-7000-8000-000000000003"
)

func id(n int) string {
	return fmt.Sprintf("0199f000-0000-7000-8000-%012d", n)
}

// server is the chats of the fake instance: the messages of general, which
// the routes change.
type server struct {
	mu       sync.Mutex
	messages []map[string]any
	// calls are the requests that change something: "POST /path body".
	calls []string
	// refuse, when set, is the error of the messages posted.
	refuse bool
	// socket, when set, is the address of a realtime socket: the view
	// watches it, and do starts it.
	socket string
	// peer is the presence of the person of the direct chat, offline
	// when empty.
	peer string
	// admin is that the user is an admin of the workspace, and onlySends
	// that the direct chat is with a bot that only sends messages.
	admin, onlySends bool
	// opened are the links the browser opened.
	opened []string
	// shown are the arguments of the bp docs run from the view.
	shown []string
	// forms is the form of a button, once sent or not.
	forms func(sent bool) any
	// refusal is the type of the 409 that buttons and forms sent get, if any.
	refusal string
	// bot is that Bob is a bot.
	bot bool
	// colors is that the terminal shows colors.
	colors bool
}

func (s *server) add(n int, author, body string, more map[string]any) {
	m := map[string]any{
		"id": id(n), "chat": generalID, "seq": n, "author": author, "kind": "text", "body": body,
		"created_at": "2026-12-20T10:00:00Z", "via_app": nil, "thread_root": nil,
	}
	maps.Copy(m, more)
	s.messages = append(s.messages, m)
}

func (s *server) find(message string) map[string]any {
	i := slices.IndexFunc(s.messages, func(m map[string]any) bool { return m["id"] == message })
	return s.messages[i]
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// changing records a request, then answers what do returns.
func (s *server) changing(status int, do func(r *http.Request, body map[string]any) any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		body := map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		sent := ""
		if text, ok := body["body"].(string); ok {
			sent = " " + text
		}
		if seq, ok := body["seq"].(float64); ok {
			sent = " " + strconv.Itoa(int(seq))
		}
		if options, ok := body["options"].([]any); ok {
			sent = " " + fmt.Sprint(options)
		}
		if key, ok := body["key"].(string); ok {
			sent = " " + key
		}
		s.calls = append(s.calls, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/chats/"+generalID)+sent)
		if s.refuse {
			answer(w, http.StatusForbidden, map[string]any{"type": "Forbidden", "message": "archived"})
			return
		}
		v := do(r, body)
		if status == http.StatusNoContent {
			w.WriteHeader(status)
			return
		}
		answer(w, status, v)
	}
}

// page answers the messages of general, but the replies.
func (s *server) page(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := r.URL.Query()
	number := func(name string, none int) int {
		if n, err := strconv.Atoi(q.Get(name)); err == nil {
			return n
		}
		return none
	}
	after, before, limit := number("after", -1), number("before", 1000), number("limit", 50)
	page := []map[string]any{}
	for _, m := range s.messages {
		if n, _ := m["seq"].(int); n > after && n < before && m["thread_root"] == nil {
			page = append(page, m)
		}
	}
	if !q.Has("after") && len(page) > limit {
		page = page[len(page)-limit:]
	}
	answer(w, http.StatusOK, map[string]any{"list": page})
}

// thread answers a message and its replies.
func (s *server) thread(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	replies := []any{}
	for _, m := range s.messages {
		if m["thread_root"] == r.PathValue("id") {
			replies = append(replies, m)
		}
	}
	answer(w, http.StatusOK, map[string]any{"root": s.find(r.PathValue("id")), "replies": replies})
}

// serve answers the routes of the messages of general.
func (s *server) serve(f *testhelpers.SignedIn) {
	route := "/chats/" + generalID + "/messages"
	f.Instance.Handle("GET "+route, s.page)
	f.Instance.Handle("GET "+route+"/{id}/thread", s.thread)
	f.Instance.Handle("POST "+route, s.changing(http.StatusCreated, func(_ *http.Request, body map[string]any) any {
		text, _ := body["body"].(string)
		s.add(100+len(s.messages), testhelpers.UserID, text, map[string]any{
			"thread_root": body["thread_root"], "reply_to": body["reply_to"],
		})
		return s.messages[len(s.messages)-1]
	}))
	f.Instance.Handle("PATCH "+route+"/{id}", s.changing(http.StatusOK, func(r *http.Request, body map[string]any) any {
		m := s.find(r.PathValue("id"))
		m["body"], m["edited_at"] = body["body"], "2026-12-20T10:01:00Z"
		return m
	}))
	f.Instance.Handle(
		"DELETE "+route+"/{id}",
		s.changing(http.StatusNoContent, func(r *http.Request, _ map[string]any) any {
			s.find(r.PathValue("id"))["deleted_at"] = "2026-12-20T10:01:00Z"
			return nil
		}),
	)
	f.Instance.Handle(
		"PUT "+route+"/{id}/pin",
		s.changing(http.StatusNoContent, func(r *http.Request, _ map[string]any) any {
			s.find(r.PathValue("id"))["pinned"] = true
			return nil
		}),
	)
	voted := s.changing(http.StatusNoContent, func(r *http.Request, body map[string]any) any {
		poll, _ := s.find(r.PathValue("id"))["poll"].(map[string]any)
		poll["my_votes"] = body["options"]
		options, _ := poll["options"].([]any)
		for i, o := range options {
			votes := 0
			if chosen, ok := body["options"].([]any); ok && slices.Contains(chosen, any(float64(i))) {
				votes = 1
			}
			o.(map[string]any)["votes"] = votes //nolint:forcetypeassert // Made by option.
		}
		return nil
	})
	f.Instance.Handle("PUT "+route+"/{id}/votes", voted)
	f.Instance.Handle("DELETE "+route+"/{id}/votes", voted)
	reactions := func(users ...any) func(r *http.Request, _ map[string]any) any {
		return func(r *http.Request, _ map[string]any) any {
			list := []any{}
			if len(users) > 0 {
				list = append(list, map[string]any{"emoji": r.PathValue("emoji"), "users": users})
			}
			s.find(r.PathValue("id"))["reactions"] = list
			return nil
		}
	}
	f.Instance.Handle(
		"PUT "+route+"/{id}/reactions/{emoji}",
		s.changing(http.StatusNoContent, reactions(testhelpers.UserID)),
	)
	f.Instance.Handle("DELETE "+route+"/{id}/reactions/{emoji}", s.changing(http.StatusNoContent, reactions()))
	read := s.changing(http.StatusOK, func(_ *http.Request, body map[string]any) any {
		return map[string]any{"last_read_seq": body["seq"]}
	})
	f.Instance.Handle("POST /chats/{chat}/read", read)
	f.Instance.Handle("POST /chats/{chat}/threads/{root}/read", read)
}

// probe is a command that runs do on a view of the chats, whose socket is
// at the address socket, if any. Its printer is of options, if given.
func probe(t *testing.T, socket string, do func(u *user), options ...output.Options) app.CommandFunc {
	t.Helper()
	return func(st *app.State) *cli.Command {
		return &cli.Command{Name: "probe", Action: func(ctx context.Context, _ *cli.Command) error {
			ws, c, err := st.TransferSession(ctx, "")
			if err != nil {
				return err
			}
			if socket != "" {
				ws.APIURL = socket
			}
			for _, o := range options {
				if st.Printer, err = output.New(io.Discard, o); err != nil {
					return err
				}
			}
			v := chatview.New(ctx, testhelpers.TUIEnv(t),
				conversation.Client{St: st, WS: ws, R: refs.New(st, ws, c)}, chatview.Options{Watch: socket != ""})
			u := &user{t: t, v: v}
			if socket == "" {
				u.run(v.Init())
			}
			do(u)
			return nil
		}}
	}
}

// with runs do on a view of the chats of a fake instance: general, whose
// messages are s's, design and a direct chat.
func with(t *testing.T, s *server, do func(u *user)) {
	t.Helper()
	var options []output.Options
	if s.colors {
		options = append(options, output.Options{Terminal: true, Profile: colorprofile.TrueColor})
	}
	f := testhelpers.SignIn(t, probe(t, s.socket, do, options...), s.docs)
	chat := func(id, kind, visibility string, name any, more map[string]any) map[string]any {
		c := map[string]any{
			"id": id, "kind": kind, "visibility": visibility, "state": "open", "name": name,
			"members_can_invite": true, "is_default": false, "last_seq": 100, "messages_count": 4, "members_count": 2,
			"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
			"membership": map[string]any{
				"user": testhelpers.UserID, "role": "member", "joined_at": "2026-12-01T10:00:00Z", "last_read_seq": 2,
				"notify": "all", "muted": false, "hidden": false,
			},
		}
		maps.Copy(c, more)
		return c
	}
	f.Answer("GET /chats/", http.StatusOK, map[string]any{"list": []any{
		chat(generalID, "channel", "public", "general", map[string]any{"description": "For everyone"}),
		chat(designID, "channel", "public", "design", nil),
		chat(directID, "direct", "private", nil, map[string]any{"peer": bobID}),
	}})
	f.Answer("GET /chats/sync", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"chat":          generalID,
			"last_read_seq": 2,
			"last_seq":      100,
			"unread":        1,
			"mentions":      0,
			"threads":       0,
		},
		map[string]any{"chat": designID, "last_read_seq": 0, "last_seq": 9, "unread": 7, "mentions": 2, "threads": 0},
	}})
	bob := map[string]any{"user_id": bobID, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin"}
	if s.onlySends || s.bot {
		bob["bot"] = map[string]any{"integration": id(900), "direct_chats_read_only": s.onlySends}
	}
	people := map[string]any{"list": []any{
		map[string]any{
			"user_id":    testhelpers.UserID,
			"email":      "ada@example.com",
			"first_name": "Ada",
			"last_name":  "Lovelace",
			"is_admin":   s.admin,
		},
		bob,
	}}
	f.Answer("GET /workspaces/members_batch", http.StatusOK, people)
	f.Answer("GET /realtime/presence", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"user": bobID, "status": cmp.Or(s.peer, "offline"), "last_seen": nil},
	}})
	f.Answer("POST /realtime/tickets", http.StatusCreated, map[string]any{
		"ticket": "T1", "expires_at": "2999-01-01T00:00:00Z",
	})
	f.Answer("GET /chats/"+designID+"/messages", http.StatusOK, map[string]any{"list": []any{}})
	news := map[string]any{
		"id": id(800), "chat": directID, "seq": 1, "author": bobID, "kind": "text", "body": "News",
		"created_at": "2026-12-20T10:00:00Z", "via_app": nil, "thread_root": nil,
	}
	direct := []any{}
	if s.onlySends {
		direct = append(direct, news)
	}
	f.Answer("GET /chats/"+directID+"/messages", http.StatusOK, map[string]any{"list": direct})
	s.serve(f)
	s.serveActions(f)
	code, _, stderr := f.Run(t, "probe")
	require.Equal(t, exitcode.OK, code, stderr)
}

// general is a server with three messages in general, and a reply.
func general() *server {
	s := &server{}
	s.add(1, testhelpers.UserID, "Hello <@"+bobID+">", nil)
	s.add(2, bobID, "Is the **release** out?\nTell me", map[string]any{"thread_replies_count": 1})
	s.add(3, testhelpers.UserID, "Since nine", map[string]any{"thread_root": id(2)})
	s.add(4, bobID, "Lunch?", map[string]any{"reply_to": id(2)})
	return s
}

// user types in a view.
type user struct {
	t    *testing.T
	v    *chatview.View
	quit bool
}

// run runs cmd and what follows from it.
func (u *user) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			u.run(c)
		}
	case tea.QuitMsg:
		u.quit = true
	default:
		_, next := u.v.Update(msg)
		u.run(next)
	}
}

func (u *user) press(codes ...rune) {
	for _, code := range codes {
		k := tea.Key{Code: code}
		if code >= ' ' && code < 0x7f {
			k.Text = string(code)
		}
		_, cmd := u.v.Update(tea.KeyPressMsg(k))
		u.run(cmd)
	}
}

// alt presses a key with Alt.
func (u *user) alt(code rune) {
	_, cmd := u.v.Update(tea.KeyPressMsg{Code: code, Mod: tea.ModAlt})
	u.run(cmd)
}

func (u *user) screen() string {
	text := ansi.Strip(u.v.View().Content)
	lines := strings.Split(text, "\n")
	assert.Len(u.t, lines, 24, "the whole screen, no more")
	for _, line := range lines {
		assert.LessOrEqual(u.t, ansi.StringWidth(line), 80, line)
	}
	return text
}

func TestShow(t *testing.T) {
	t.Parallel()
	s := general()
	with(t, s, func(u *user) {
		screen := u.screen()
		assert.Contains(t, screen, "#general  For everyone")
		assert.Contains(t, screen, "Hello @Bob Martin")
		assert.Contains(t, screen, "Is the release out?")
		assert.NotContains(t, screen, "out? Tell me", "the line break is kept")
		assert.Contains(t, screen, "1 reply in its thread")
		assert.NotContains(t, screen, "Since nine", "a reply shows in its thread")
		assert.Contains(t, screen, "· 4 · answers 2")
		assert.Less(t, strings.Index(screen, "── new"), strings.Index(screen, "Lunch?"))
		assert.Greater(t, strings.Index(screen, "── new"), strings.Index(screen, "Is the release"))
		assert.Regexp(t, `#design +@2`, screen)
		assert.Contains(t, screen, "Bob Martin   ", "the direct chat, by who it is with")
		assert.Equal(t, []string{"POST /read 4"}, s.calls, "read once")
	})
}

// What comes while the terminal is away is not marked read until it is
// back.
func TestAway(t *testing.T) {
	t.Parallel()
	s := general()
	with(t, s, func(u *user) {
		s.calls = nil
		u.v.Update(tea.BlurMsg{})
		s.add(5, bobID, "Anyone?", nil)
		u.alt(tea.KeyDown)
		u.alt(tea.KeyUp)
		assert.Contains(t, u.screen(), "Anyone?")
		assert.Empty(t, s.calls)
		_, cmd := u.v.Update(tea.FocusMsg{})
		u.run(cmd)
		assert.Equal(t, []string{"POST /read 5"}, s.calls)
	})
}

func TestWrite(t *testing.T) {
	t.Parallel()
	s := general()
	with(t, s, func(u *user) {
		s.calls = nil
		u.press([]rune("Yes @mar")...)
		u.press(tea.KeyTab)
		assert.Contains(t, u.screen(), `Yes @"Bob Martin"`)
		u.press([]rune("go")...)
		u.alt(tea.KeyEnter)
		u.press([]rune("now")...)
		u.press(tea.KeyEnter)
		assert.Equal(t, "POST /messages Yes <@"+bobID+"> go\nnow", s.calls[0])
		assert.Contains(t, u.screen(), "Yes @Bob Martin go")
		assert.NotContains(t, u.screen(), `@"Bob Martin"`, "the text is gone from under the messages")

		u.press(tea.KeyEnter)
		assert.NotContains(t, s.calls[len(s.calls)-1], "/messages", "nothing to send")

		// What the server refuses stays to be sent again.
		s.refuse = true
		u.press([]rune("Again")...)
		u.press(tea.KeyEnter)
		assert.Contains(t, u.screen(), "Again")
		s.refuse = false
		u.press(tea.KeyEnter)
		assert.Contains(t, s.calls, "POST /messages Again")

		// A text left in a chat waits there.
		u.press([]rune("draft")...)
		u.alt(tea.KeyDown)
		assert.Contains(t, u.screen(), "No message.")
		assert.NotContains(t, u.screen(), "draft")
		u.alt(tea.KeyUp)
		assert.Contains(t, u.screen(), "draft")
	})
}

func TestMessages(t *testing.T) {
	t.Parallel()
	s := general()
	with(t, s, func(u *user) {
		s.calls = nil
		u.press(tea.KeyUp)
		assert.Contains(t, u.screen(), "▌ Bob Martin")
		u.press('e')
		assert.Contains(t, u.screen(), "only a message of yours")
		u.press('+', '4')
		assert.Contains(t, u.screen(), "🎉 1")
		u.press('+', '4')
		assert.NotContains(t, u.screen(), "🎉 1", "the same again takes it back")
		u.press('p')
		assert.Contains(t, u.screen(), "answers 2 · pinned")
		u.press('r')
		assert.Contains(t, u.screen(), "Answering Bob Martin: Lunch?")
		u.press([]rune("Yes")...)
		u.press(tea.KeyEnter)
		assert.Contains(t, u.screen(), "answers 4")

		// The message of mine that names Bob, changed.
		u.press(tea.KeyUp)
		u.press('g', 'e')
		assert.Contains(t, u.screen(), `Hello @"Bob Martin"`)
		assert.Contains(t, u.screen(), "Changing 1")
		u.press('!', tea.KeyEnter)
		assert.Contains(t, s.calls, "PATCH /messages/"+id(1)+" Hello <@"+bobID+">!")

		s.calls = nil
		u.press(tea.KeyUp, 'g', 'd')
		assert.Contains(t, u.screen(), "Delete the message 1? y/n")
		u.press('n')
		assert.Empty(t, s.calls)
		u.press('d', 'y')
		assert.Equal(t, []string{"DELETE /messages/" + id(1)}, s.calls)
		assert.Contains(t, u.screen(), "deleted")
		u.press('q')
		assert.True(t, u.quit)
	})
}

// ballot adds the poll n to s, whose votes are what the routes got.
func (s *server) ballot(n int, multiple bool, options ...any) {
	s.add(n, bobID, "Which?", map[string]any{"kind": "poll", "poll": map[string]any{
		"anonymous": false, "closed": false, "multiple": multiple, "open_options": false, "options": options,
	}})
}

func option(text string) any {
	return map[string]any{"text": text, "votes": 0}
}

func TestVote(t *testing.T) {
	t.Parallel()
	s := general()
	s.ballot(5, false, option("Pizza"), option("Soup"))
	with(t, s, func(u *user) {
		assert.Contains(t, u.screen(), "1. Pizza: 0 votes")
		s.calls = nil
		u.press(tea.KeyUp, 'v')
		assert.Contains(t, u.screen(), "Vote:")
		u.press('3')
		assert.Empty(t, s.calls, "no such option")
		u.press('2')
		assert.Equal(t, []string{"PUT /messages/" + id(5) + "/votes [1]"}, s.calls)
		assert.Contains(t, u.screen(), "2. Soup: 1 vote ✓")
		u.press('v', '2')
		assert.Equal(t, "DELETE /messages/"+id(5)+"/votes", s.calls[1], "the same again takes it back")
		assert.NotContains(t, u.screen(), "✓")

		u.press('k', 'v')
		assert.Contains(t, u.screen(), "only a poll takes votes")
	})
}

func TestVoteSeveral(t *testing.T) {
	t.Parallel()
	s := general()
	options := make([]any, 12)
	for i := range options {
		options[i] = option(fmt.Sprintf("Option %d", i+1))
	}
	s.ballot(5, true, options...)
	with(t, s, func(u *user) {
		s.calls = nil
		u.press(tea.KeyUp, 'v', '3', '1')
		assert.Contains(t, u.screen(), "Vote: 3 1_", "1, or the start of 12")
		u.press('2', '1', tea.KeyEnter, '3')
		assert.Contains(t, u.screen(), "Vote: 1 12")
		assert.Empty(t, s.calls)
		u.press(tea.KeyEnter)
		assert.Equal(t, []string{"PUT /messages/" + id(5) + "/votes [11 0]"}, s.calls)
		u.press('v', '4', tea.KeyEscape)
		assert.Len(t, s.calls, 1, "left")
	})
}

func TestThread(t *testing.T) {
	t.Parallel()
	s := general()
	with(t, s, func(u *user) {
		u.press(tea.KeyUp, tea.KeyUp, tea.KeyEnter)
		screen := u.screen()
		assert.Contains(t, screen, "Thread of 2 in #general")
		assert.Contains(t, screen, "Since nine")
		assert.NotContains(t, screen, "Lunch?")
		assert.Contains(t, s.calls, "POST /threads/"+id(2)+"/read 3")
		u.press([]rune("Thanks")...)
		u.press(tea.KeyEnter)
		assert.Equal(t, id(2), s.messages[len(s.messages)-1]["thread_root"])
		assert.Contains(t, u.screen(), "Thanks")
		u.press(tea.KeyEscape, tea.KeyEscape)
		assert.Contains(t, u.screen(), "Lunch?")
		assert.NotContains(t, u.screen(), "Thanks")
	})
}

func TestChats(t *testing.T) {
	t.Parallel()
	with(t, general(), func(u *user) {
		u.press(tea.KeyTab, '/', 'm', 'a', 'r')
		assert.NotContains(t, u.screen(), "#design")
		u.press(tea.KeyEnter)
		screen := u.screen()
		assert.Contains(t, screen, "#design", "the whole list again")
		assert.Contains(t, screen, "encrypted, closed here")
		assert.Contains(t, screen, "bp e2ee setup")
		u.press('x', tea.KeyEnter)
		assert.Contains(t, u.screen(), "bp e2ee setup")

		// A narrow terminal shows the chats, then the messages.
		_, cmd := u.v.Update(tea.WindowSizeMsg{Width: 50, Height: 24})
		u.run(cmd)
		assert.NotContains(t, u.screen(), "#design")
		u.press(tea.KeyTab)
		assert.Contains(t, u.screen(), "#design")
		assert.NotContains(t, u.screen(), "end-to-end")
		u.press(tea.KeyUp, tea.KeyEnter)
		assert.Contains(t, u.screen(), "No message.")
	})
}

// Older messages are read when the user scrolls past the first, and what
// was on the screen stays there.
func TestOlder(t *testing.T) {
	t.Parallel()
	s := &server{}
	for n := 1; n <= 70; n++ {
		s.add(n, bobID, fmt.Sprintf("Message %d.", n), nil)
	}
	with(t, s, func(u *user) {
		assert.Contains(t, u.screen(), "Message 70.")
		for range 30 {
			u.press(tea.KeyPgUp)
			if strings.Contains(u.screen(), "Message 21.") {
				break
			}
		}
		assert.Contains(t, u.screen(), "Message 21.")
		assert.Contains(t, u.screen(), "more below")
		s.add(71, bobID, "Message 71.", nil)
		u.press(tea.KeyPgUp)
		assert.Contains(t, u.screen(), "Message 20.")
		for range 30 {
			u.press(tea.KeyPgUp)
		}
		assert.Contains(t, u.screen(), "Message 1.")
	})
}
