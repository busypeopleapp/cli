package calendar_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/calendar"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	mineID   = "0199c000-0000-7000-8000-000000000001"
	roomID   = "0199c000-0000-7000-8000-000000000002" // Subscribed, shared.
	secretID = "0199c000-0000-7000-8000-000000000003" // Hidden, Bob's private one.
	otherID  = "0199c000-0000-7000-8000-000000000004" // Shared, not subscribed.
	eventID  = "0199c000-0000-7000-8000-000000000011"
	lunchID  = "0199c000-0000-7000-8000-000000000012"
	dayOffID = "0199c000-0000-7000-8000-000000000013"
	phoneID  = "0199c000-0000-7000-8000-000000000021"
)

func cal(id, kind string, name any, more map[string]any) map[string]any {
	c := map[string]any{
		"id": id, "kind": kind, "name": name, "access": "full", "can_edit": false, "can_manage": false,
		"default": false, "hidden": false, "members_can_edit": false, "no_overlap": false, "owner": nil,
		"subscribed": true, "visibility": "public",
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
	}
	maps.Copy(c, more)
	return c
}

func mine() map[string]any {
	return cal(mineID, "personal", nil, map[string]any{
		"default": true, "can_edit": true, "can_manage": true, "owner": testhelpers.UserID, "visibility": "private",
	})
}

func room(more map[string]any) map[string]any {
	c := cal(roomID, "shared", "Room", map[string]any{"color": "#0a6cb0", "pref_color": "#ff0000"})
	maps.Copy(c, more)
	return c
}

func event(id, calendar, title string, start, end time.Time, more map[string]any) map[string]any {
	stamp := map[string]any{
		"id": id, "calendar": calendar, "title": title, "description": "", "location": "Paris", "all_day": false,
		"busy": true, "call_enabled": false, "masked": false, "private": false, "revision": 1, "status": "confirmed",
		"time_zone": "UTC", "uid": "u", "start": start, "end": end,
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
	}
	e := map[string]any{
		"event": id, "calendar": calendar, "status": "confirmed", "all_day": false, "busy": true,
		"start": start, "end": end, "details": stamp,
	}
	maps.Copy(e, more)
	return e
}

// signedIn is bp on a workspace with my default calendar, a shared one, a
// hidden one and one to subscribe to.
func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, calendar.Command)
	f.Answer("GET /calendars/", http.StatusOK, map[string]any{"list": []any{
		mine(), room(nil), cal(secretID, "personal", nil, map[string]any{
			"hidden": true, "access": "busy", "owner": testhelpers.BobID, "visibility": "private",
		}),
	}})
	f.Answer("GET /calendars/shared", http.StatusOK, map[string]any{"list": []any{
		room(nil), cal(otherID, "shared", "Holidays", map[string]any{"subscribed": false}),
	}})
	f.Answer("GET /calendars/members/"+testhelpers.BobID, http.StatusOK, map[string]any{"list": []any{
		cal(secretID, "personal", nil, map[string]any{"access": "busy", "owner": testhelpers.BobID}),
	}})
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.Local)
	meeting := event(eventID, roomID, "Launch", day.Add(9*time.Hour), day.Add(10*time.Hour), nil)
	invited := event(eventID, roomID, "Launch", day.Add(9*time.Hour), day.Add(10*time.Hour), map[string]any{
		"answer": "needs_action", "invitation": true,
	})
	busy := event(lunchID, roomID, "", day.Add(12*time.Hour), day.Add(13*time.Hour), map[string]any{"details": nil})
	allDay := func(first, last int) map[string]any {
		return event(dayOffID, mineID, "Day off", time.Date(2026, 12, first, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 12, last+1, 0, 0, 0, 0, time.UTC), map[string]any{"all_day": true})
	}
	// The all-day ones of the days around are not of the week asked.
	f.Answer("GET /calendars/"+mineID+"/events", http.StatusOK, map[string]any{"list": []any{
		allDay(20, 20), invited, allDay(24, 25), allDay(28, 28),
	}})
	f.Answer("GET /calendars/"+roomID+"/events", http.StatusOK, map[string]any{"list": []any{meeting, busy}})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"user_id": testhelpers.BobID, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin",
		},
	}})
	return f
}

// changes are the requests that change something.
func changes(f *testhelpers.SignedIn) []testhelpers.Call {
	var list []testhelpers.Call
	for _, c := range f.Calls() {
		if c.Method != http.MethodGet {
			list = append(list, c)
		}
	}
	return list
}

// The events of a week: once each, the days without a time first, those of
// a hidden calendar left out.
func TestAgenda(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "cal", "--date", "2026-12-24")
	require.Equal(t, exitcode.OK, code, stderr)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	require.Len(t, lines, 4, stdout)
	assert.Contains(t, lines[1], "2026-12-24 – 2026-12-25\tDay off\tParis\tDefault")
	assert.Contains(t, lines[2], "2026-12-24 09:00–10:00\tLaunch\tParis\tDefault\tto answer")
	assert.Contains(t, lines[3], "2026-12-24 12:00–13:00\tbusy\t\tRoom")

	code, stdout, stderr = f.Run(t, "--json", "calendar", "--day", "--date", "2026-12-24")
	require.Equal(t, exitcode.OK, code, stderr)
	var got []map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &got), stdout)
	require.Len(t, got, 3)
	assert.Equal(t, "Room", got[2]["calendar_name"])

	for _, args := range [][]string{{"--day", "--month"}, {"--date", "someday"}} {
		code, _, _ = f.Run(t, append([]string{"cal"}, args...)...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestListAndShow(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "cal", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Default\tme\tmanage it\tyes")
	assert.Contains(t, stdout, "Room\tthe workspace\tread its events\tyes\t#ff0000")
	assert.Contains(t, stdout, "private calendar\tBob Martin\tsee when it is busy\thidden")
	code, stdout, stderr = f.Run(t, "cal", "ls", "--shared")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Holidays\tthe workspace\tread its events\tno")
	code, stdout, stderr = f.Run(t, "cal", "ls", "--member", "bob@example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, secretID)
	code, _, _ = f.Run(t, "cal", "ls", "--shared", "--member", "bob@example.com")
	assert.Equal(t, exitcode.Usage, code)

	code, stdout, stderr = f.Run(t, "cal", "show")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, mineID, "my default one")
	assert.NotContains(t, stdout, "overlaps", "for shared ones")
	code, stdout, stderr = f.Run(t, "cal", "show", "holidays")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, otherID, "a shared one, not in my list")
	assert.Contains(t, stdout, "Refuses overlaps: no")
	code, _, stderr = f.Run(t, "cal", "show", "nothing")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no calendar nothing")
}

func TestCreateUpdateDelete(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /calendars/", http.StatusCreated, cal(otherID, "shared", "Boat", nil))
	f.Answer("PATCH /calendars/"+roomID, http.StatusOK, room(map[string]any{"name": "Big room"}))
	f.Answer("DELETE /calendars/"+roomID, http.StatusNoContent, nil)

	code, _, stderr := f.Run(t, "cal", "create", "Boat", "--shared", "--no-overlap", "--color", "#00ff00",
		"--visibility", "public")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "calendar Boat created")
	code, _, stderr = f.Run(t, "cal", "update", "room", "--name", "Big room", "--members-can-edit=false",
		"--description", "")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "calendar Big room changed")
	sent := changes(f)
	require.Len(t, sent, 2)
	assert.Equal(t, map[string]any{
		"name": "Boat", "shared": true, "no_overlap": true, "color": "#00ff00", "visibility": "public",
	}, sent[0].Body)
	assert.Equal(t, map[string]any{"name": "Big room", "members_can_edit": false, "description": ""}, sent[1].Body)

	for _, args := range [][]string{
		{"create", "Boat", "--no-overlap"},
		{"create", "Boat", "--color", "blue"},
		{"create", "Boat", "--visibility", "open"},
		{"update", "default", "--members-can-edit"},
		{"update", "room"},
		{"rm", "room"},
	} {
		code, _, _ = f.Run(t, append([]string{"cal"}, args...)...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
	assert.Len(t, changes(f), 2, "nothing is sent")
	code, _, stderr = f.Run(t, "--yes", "cal", "rm", "room")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "calendar Room deleted")
}

func TestMyList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PUT /calendars/"+roomID+"/prefs", http.StatusOK, room(nil))
	f.Answer("PUT /calendars/"+otherID+"/subscription", http.StatusOK, cal(otherID, "shared", "Holidays", nil))
	f.Answer("DELETE /calendars/"+roomID+"/subscription", http.StatusNoContent, nil)
	for _, args := range [][]string{
		{"hide", "room"},
		{"display", "room"},
		{"display", "room", "--color", "#00ff00"},
		{"display", "room", "--color", ""},
		{"subscribe", "Holidays"},
		{"unsubscribe", "room"},
	} {
		code, _, stderr := f.Run(t, append([]string{"cal"}, args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
	}
	sent := changes(f)
	require.Len(t, sent, 6)
	assert.Equal(t, map[string]any{"hidden": true, "color": "#ff0000"}, sent[0].Body, "my color stays")
	assert.Equal(t, map[string]any{"hidden": false, "color": "#ff0000"}, sent[1].Body)
	assert.Equal(t, map[string]any{"hidden": false, "color": "#00ff00"}, sent[2].Body)
	assert.Empty(t, sent[3].Body["color"], "the calendar's color again")
}

func TestFeed(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	feed := map[string]any{"created_at": "2026-12-01T10:00:00Z", "last_used_at": nil, "url": nil}
	f.Answer("GET /calendars/"+mineID+"/feed", http.StatusOK, feed)
	f.Answer("POST /calendars/"+mineID+"/feed", http.StatusCreated, map[string]any{
		"created_at": "2026-12-01T10:00:00Z", "last_used_at": nil, "url": "https://api.example.com/feed/secret",
	})
	f.Answer("DELETE /calendars/"+mineID+"/feed", http.StatusNoContent, nil)
	code, stdout, stderr := f.Run(t, "cal", "feed", "show", "default")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Last read: never")
	code, stdout, stderr = f.Run(t, "cal", "feed", "create", "default")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "https://api.example.com/feed/secret\n", stdout)
	code, _, _ = f.Run(t, "cal", "feed", "revoke", "default")
	assert.Equal(t, exitcode.Usage, code, "asks first")
	code, _, stderr = f.Run(t, "--yes", "cal", "feed", "revoke", "default")
	require.Equal(t, exitcode.OK, code, stderr)
}

func TestAppPasswords(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	phone := map[string]any{"id": phoneID, "name": "Phone", "created_at": "2026-12-01T10:00:00Z", "last_used_at": nil}
	f.Answer("GET /calendars/app-passwords", http.StatusOK, map[string]any{"list": []any{phone}})
	f.Answer("POST /calendars/app-passwords", http.StatusCreated, map[string]any{
		"id": phoneID, "name": "Tablet", "created_at": "2026-12-01T10:00:00Z", "last_used_at": nil,
		"password": "abcd-efgh", "username": "ada@example.com", "server_url": "https://api.example.com/caldav",
	})
	f.Answer("DELETE /calendars/app-passwords/"+phoneID, http.StatusNoContent, nil)
	code, stdout, stderr := f.Run(t, "cal", "app-passwords", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Phone")
	code, stdout, stderr = f.Run(t, "cal", "app-passwords", "add", "Tablet")
	require.Equal(t, exitcode.OK, code, stderr)
	for _, text := range []string{"abcd-efgh", "ada@example.com", "https://api.example.com/caldav"} {
		assert.Contains(t, stdout, text)
	}
	code, _, _ = f.Run(t, "--yes", "cal", "app-passwords", "rm", "Watch")
	assert.Equal(t, exitcode.NotFound, code)
	code, _, stderr = f.Run(t, "--yes", "cal", "app-passwords", "rm", "phone")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "app password Phone revoked")
}

func TestStats(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /calendars/stats", http.StatusOK, map[string]any{
		"buckets": []any{1.5, 0, 2}, "events": 4, "hours": 3.5,
	})
	for _, c := range []struct{ flag, query, bucket string }{
		{"--week", "period=week&start=2026-12-21", "2026-12-23: 2 h"},
		{"--month", "period=month&start=2026-12-01", "2026-12-03: 2 h"},
		{"--year", "period=year&start=2026-01-01", "2026-03: 2 h"},
	} {
		code, stdout, stderr := f.Run(t, "cal", "stats", c.flag, "--date", "2026-12-24")
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Contains(t, stdout, c.bucket)
		assert.Contains(t, stdout, "Time: 3.5 h")
		calls := f.Calls()
		assert.Contains(t, calls[len(calls)-1].Query, c.query)
		assert.Contains(t, calls[len(calls)-1].Query, "time_zone=")
	}
	code, _, _ := f.Run(t, "cal", "stats", "--week", "--year")
	assert.Equal(t, exitcode.Usage, code)
}

func TestFree(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	start := time.Date(2026, 12, 24, 14, 0, 0, 0, time.Local)
	f.Answer("GET /calendars/members/"+testhelpers.BobID+"/next-free", http.StatusOK, map[string]any{
		"duration": 45, "start": start, "end": start.Add(45 * time.Minute), "searched_until": "2027-01-23T10:00:00Z",
	})
	f.Answer("GET /calendars/members/"+testhelpers.UserID+"/next-free", http.StatusOK, map[string]any{
		"duration": 45, "start": nil, "end": nil, "searched_until": "2027-01-23T10:00:00Z",
	})
	code, stdout, stderr := f.Run(
		t,
		"cal",
		"free",
		"bob@example.com",
		"--duration",
		"45m",
		"--after",
		"2026-12-24 08:00",
	)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "2026-12-24 14:00 – 14:45\n", stdout)
	calls := f.Calls()
	assert.Contains(t, calls[len(calls)-1].Query, "duration=45")
	assert.Contains(t, calls[len(calls)-1].Query, "from=2026-12-24T")
	code, _, stderr = f.Run(t, "cal", "free", "me")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no free time of 45 minutes before 2027-01-23")
	for _, args := range [][]string{{"--duration", "7m"}, {"--duration", "2d"}, {"--after", "later"}} {
		code, _, _ = f.Run(t, append([]string{"cal", "free", "me"}, args...)...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	complete := func(args ...string) string {
		_, stdout, _ := f.Run(t, append(args, "--generate-shell-completion")...)
		return stdout
	}
	shown := complete("cal", "show")
	for _, value := range []string{"default", "Room", secretID} {
		assert.Contains(t, shown, value)
	}
	subscribe := complete("cal", "subscribe")
	assert.Contains(t, subscribe, "Holidays")
	assert.NotContains(t, subscribe, "Room", "in my list already")
}
