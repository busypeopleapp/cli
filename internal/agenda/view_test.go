package agenda_test

import (
	"context"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/agenda"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/testhelpers"
)

const mineID = "0199c000-0000-7000-8000-000000000001"

// christmas is the day the tests open on, a Thursday.
func christmas() time.Time { return time.Date(2026, 12, 24, 0, 0, 0, 0, time.Local) }

func event(n int, title string, start, end time.Time, details, more map[string]any) map[string]any {
	id := "0199c000-0000-7000-8000-0000000001" + string(rune('0'+n/10)) + string(rune('0'+n%10))
	d := map[string]any{
		"id": id, "calendar": mineID, "title": title, "description": "", "location": "", "start": start, "end": end,
		"status": "confirmed", "created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
	}
	maps.Copy(d, details)
	e := map[string]any{
		"event":    id,
		"calendar": mineID,
		"status":   "confirmed",
		"all_day":  false,
		"start":    start,
		"end":      end,
		"details":  d,
	}
	maps.Copy(e, more)
	return e
}

// user types in a view.
type user struct {
	t    *testing.T
	v    *agenda.View
	quit bool
	// opened are the links the browser opened.
	opened []string
}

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

func (u *user) screen() string {
	text := ansi.Strip(u.v.View().Content)
	lines := strings.Split(text, "\n")
	assert.Len(u.t, lines, 24, "the whole screen, no more")
	for _, line := range lines {
		assert.LessOrEqual(u.t, ansi.StringWidth(line), 80, line)
	}
	return text
}

// with runs do on the agenda of a fake instance.
func with(t *testing.T, span agenda.Span, do func(u *user, f *testhelpers.SignedIn)) {
	t.Helper()
	on(t, span, "", do)
}

// on is with, on a view that follows the realtime socket of an address,
// which do starts, unless it is empty.
func on(t *testing.T, span agenda.Span, socket string, do func(u *user, f *testhelpers.SignedIn)) {
	t.Helper()
	var f *testhelpers.SignedIn
	f = testhelpers.SignIn(t, func(st *app.State) *cli.Command {
		return &cli.Command{Name: "probe", Action: func(ctx context.Context, _ *cli.Command) error {
			ws, c, err := st.Session(ctx, "")
			if err != nil {
				return err
			}
			if socket != "" {
				ws.APIURL = socket
			}
			u := &user{t: t, v: agenda.New(ctx, testhelpers.TUIEnv(t),
				agenda.Client{St: st, WS: ws, R: refs.New(st, ws, c)},
				agenda.Options{Span: span, Day: christmas(), Watch: socket != ""})}
			st.OpenURL = func(link string) error { u.opened = append(u.opened, link); return nil }
			if socket == "" {
				u.run(u.v.Init())
			}
			do(u, f)
			return nil
		}}
	})
	f.Answer("GET /calendars/", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"id": mineID, "kind": "personal", "name": "Work", "can_manage": true, "default": true, "color": "#0a6cb0",
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
	}}})
	at := func(day, hour int) time.Time {
		return christmas().AddDate(0, 0, day-24).Add(time.Duration(hour) * time.Hour)
	}
	f.Answer("GET /calendars/"+mineID+"/events", http.StatusOK, map[string]any{"list": []any{
		event(1, "Stand-up", at(22, 9), at(22, 10), nil, nil),
		event(2, "Launch\nparty", at(24, 9), at(24, 10), map[string]any{
			"location": "Paris", "description": "Bring \x1b[31mcakes", "created_by": testhelpers.BobID,
			"attendees": []any{map[string]any{"user": testhelpers.UserID, "answer": "tentative", "comment": "Late"}},
			"external_attendees": []any{map[string]any{
				"id": mineID, "email": "zoe@example.org", "answer": "accepted",
			}},
			"recurrence": "FREQ=WEEKLY",
		}, map[string]any{"answer": "tentative"}),
		event(3, "Night train", at(24, 22), at(26, 7), nil, map[string]any{"status": "cancelled"}),
		event(
			4,
			"Holiday",
			time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC),
			nil,
			map[string]any{"all_day": true},
		),
		event(5, "Later", at(30, 9), at(30, 10), nil, nil),
	}})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"user_id": testhelpers.UserID, "email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace",
		},
		map[string]any{
			"user_id": testhelpers.BobID, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin",
		},
	}})
	f.Answer("POST /realtime/tickets", http.StatusCreated, map[string]any{
		"ticket": "T1", "expires_at": "2999-01-01T00:00:00Z",
	})
	code, _, stderr := f.Run(t, "probe")
	require.Equal(t, exitcode.OK, code, stderr)
}

func reads(f *testhelpers.SignedIn) int {
	n := 0
	for _, c := range f.Calls() {
		if strings.HasSuffix(c.Path, "/events") {
			n++
		}
	}
	return n
}

func TestWeek(t *testing.T) {
	t.Parallel()
	with(t, agenda.Week, func(u *user, f *testhelpers.SignedIn) {
		screen := u.screen()
		assert.Contains(t, screen, "Week 52, Dec 21, 2026 – Dec 27, 2026")
		assert.Contains(t, screen, "Mon Dec 21, 2026")
		assert.Contains(t, screen, "› ● 9:00 AM–10:00 AM  Launch party  Paris · maybe", "the day it opens on")
		assert.Contains(t, screen, "10:00 PM →        Night train  cancelled")
		assert.Contains(t, screen, "→ 7:00 AM         Night train")
		assert.Equal(t, 1, strings.Count(screen, "Holiday"))
		assert.Less(t, strings.Index(screen, "Fri Dec 25, 2026"), strings.Index(screen, "Holiday"))
		assert.NotContains(t, screen, "Later", "next week")

		u.press(tea.KeyUp)
		assert.Contains(t, u.screen(), "› ● 9:00 AM–10:00 AM  Stand-up", "over the days without an event")
		u.press(tea.KeyUp)
		assert.Contains(t, u.screen(), "› ● 9:00 AM–10:00 AM  Stand-up", "the first one")
		assert.Equal(t, 1, reads(f))
		u.press('n')
		assert.Contains(t, u.screen(), "› ● 9:00 AM–10:00 AM  Later")
		assert.Equal(t, 2, reads(f))
		u.press('q')
		assert.True(t, u.quit)
	})
}

func TestOpen(t *testing.T) {
	t.Parallel()
	with(t, agenda.Day, func(u *user, _ *testhelpers.SignedIn) {
		assert.Contains(t, u.screen(), "Thu Dec 24, 2026")
		u.press(tea.KeyEnter)
		screen := u.screen()
		for _, text := range []string{
			"Dec 24, 2026 9:00 AM–10:00 AM", "Paris", "Bob Martin", "Ada Lovelace · maybe · Late", "zoe@example.org · accepted",
			"every week", "Bring cakes", "Work",
		} {
			assert.Contains(t, screen, text)
		}
		assert.NotContains(t, u.v.View().Content, "\x1b[31mcakes", "nothing drives the terminal")
		u.press(tea.KeyEscape)
		assert.False(t, u.quit)
		assert.Contains(t, u.screen(), "Night train")
		u.press(tea.KeyRight)
		assert.Contains(t, u.screen(), "all day           Holiday")
	})
}

// o opens the event in bp and W in the browser; w is the week.
func TestOpenKeys(t *testing.T) {
	t.Parallel()
	with(t, agenda.Day, func(u *user, _ *testhelpers.SignedIn) {
		u.press('o')
		assert.Contains(t, u.screen(), "Bring cakes")
		assert.Empty(t, u.opened)
		u.press('W')
		require.Len(t, u.opened, 1)
		assert.Contains(t, u.opened[0], "/calendar?event=")
		u.press(tea.KeyEscape, 'w')
		assert.Contains(t, u.screen(), "Mon Dec 21, 2026")
		assert.Len(t, u.opened, 1)
	})
}

func TestMonth(t *testing.T) {
	t.Parallel()
	with(t, agenda.Month, func(u *user, f *testhelpers.SignedIn) {
		screen := u.screen()
		assert.Contains(t, screen, "December 2026")
		assert.Contains(t, screen, "●Launch p…")
		u.v.Update(tea.WindowSizeMsg{Width: 140, Height: 24})
		assert.Contains(t, ansi.Strip(u.v.View().Content), "●9:00 AM Launch p", "with its hour when there is room")
		u.v.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		assert.Contains(t, screen, "Holiday")
		u.press(tea.KeyRight)
		assert.Equal(t, 1, reads(f), "the same month")
		u.press(tea.KeyEnter)
		assert.Contains(t, u.screen(), "Fri Dec 25, 2026")
		u.press('m', 'n')
		assert.Contains(t, u.screen(), "January 2027")
	})
}

func TestMove(t *testing.T) {
	t.Parallel()
	day := time.Date(2027, 1, 31, 0, 0, 0, 0, time.Local)
	assert.Equal(t, "2027-02-28", agenda.Month.Move(day, 1).Format(time.DateOnly))
	assert.Equal(t, "2026-12-31", agenda.Month.Move(day, -1).Format(time.DateOnly))
	from, to := agenda.Week.Range(day)
	assert.Equal(t, "2027-01-25", from.Format(time.DateOnly), "a Sunday ends its week")
	assert.Equal(t, "2027-02-01", to.Format(time.DateOnly))
}

// The days of an all-day event are the same in every time zone; an event
// that ends at midnight is not of the next day.
func TestWhen(t *testing.T) {
	t.Parallel()
	loc := testhelpers.Locale(t, "en")
	utc := func(day int) time.Time { return time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC) }
	e := api.CalendarsOccurrenceOutput{Event: uuid.New(), AllDay: true, Start: utc(24), End: utc(25)}
	assert.Equal(t, "2026-12-24, all day", agenda.When(loc, e))
	e.End = utc(27)
	assert.Equal(t, "2026-12-24 – 2026-12-26", agenda.When(loc, e))
	e = api.CalendarsOccurrenceOutput{
		Start: christmas().Add(22 * time.Hour), End: christmas().AddDate(0, 0, 1),
	}
	assert.Equal(t, "2026-12-24 22:00–00:00", agenda.When(loc, e))
	e.End = e.End.Add(time.Hour)
	assert.Equal(t, "2026-12-24 22:00 – 2026-12-25 01:00", agenda.When(loc, e))
}
