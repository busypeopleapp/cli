package events_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/events"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	calendarID = "0199c000-0000-7000-8000-000000000001"
	partyID    = "0199c000-0000-7000-8000-000000000011" // Once, mine.
	standupID  = "0199c000-0000-7000-8000-000000000012" // Every week, mine.
	movedID    = "0199c000-0000-7000-8000-000000000013" // An occurrence of it, changed.
	dayOffID   = "0199c000-0000-7000-8000-000000000014" // Two whole days.
	bobsID     = "0199c000-0000-7000-8000-000000000015" // Every week, Bob's, whose calendar I can't read.
	bobsCalID  = "0199c000-0000-7000-8000-000000000002"
)

// monday is the start of the first occurrence of the series: next year's,
// so that none is past.
var monday = func() time.Time {
	d := time.Date(time.Now().Year()+1, time.March, 1, 9, 0, 0, 0, time.Local)
	for d.Weekday() != time.Monday {
		d = d.AddDate(0, 0, 1)
	}
	return d
}()

// soon is an occurrence of the series the completion offers.
var soon = time.Now().AddDate(0, 0, 2).Truncate(time.Hour)

func week(n int) time.Time { return monday.AddDate(0, 0, 7*n) }

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func event(id, title string, start, end time.Time, more map[string]any) map[string]any {
	e := map[string]any{
		"id": id, "calendar": calendarID, "title": title, "description": "Old text", "location": "Paris",
		"all_day": false, "busy": true, "call_enabled": false, "masked": false, "private": false, "revision": 1,
		"status": "confirmed", "time_zone": "UTC", "uid": "u", "start": stamp(start), "end": stamp(end),
		"created_by": testhelpers.UserID, "created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
	}
	maps.Copy(e, more)
	return e
}

// occurrence is e as the calendars list it, starting at start for an hour.
func occurrence(e map[string]any, start time.Time, more map[string]any) map[string]any {
	o := map[string]any{
		"event": e["id"], "calendar": e["calendar"], "status": "confirmed", "all_day": false, "busy": true,
		"start": stamp(start), "end": stamp(start.Add(time.Hour)), "details": e,
	}
	maps.Copy(o, more)
	return o
}

func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, events.Command)
	mine := map[string]any{
		"id": calendarID, "kind": "personal", "name": nil, "access": "full", "can_edit": true, "can_manage": true,
		"default": true, "hidden": false, "members_can_edit": false, "no_overlap": false,
		"owner": testhelpers.UserID, "subscribed": true, "visibility": "private",
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
	}
	f.Answer("GET /calendars/", http.StatusOK, map[string]any{"list": []any{mine}})
	f.Answer("GET /calendars/"+calendarID, http.StatusOK, mine)
	party := event(partyID, "Party", monday, monday.Add(2*time.Hour), map[string]any{
		"call_enabled":       true,
		"attendees":          []any{map[string]any{"user": testhelpers.BobID, "answer": "accepted", "comment": "Yes!"}},
		"external_attendees": []any{map[string]any{"id": movedID, "email": "Zoe@example.org", "answer": "declined"}},
	})
	standup := event(standupID, "Standup", monday, monday.Add(time.Hour), map[string]any{
		"recurrence": "FREQ=WEEKLY;BYDAY=MO", "call_enabled": true,
		"attendees": []any{map[string]any{"user": testhelpers.UserID, "answer": "accepted"}},
		"occurrence_answers": []any{map[string]any{
			"user": testhelpers.UserID, "occurrence": stamp(week(1)), "answer": "declined",
		}},
	})
	// The third one is on Tuesday.
	moved := event(movedID, "Late standup", week(2).AddDate(0, 0, 1), week(2).AddDate(0, 0, 1).Add(time.Hour),
		map[string]any{"series": standupID, "recurrence_id": stamp(week(2))})
	bobs := event(bobsID, "Bob's review", monday, monday.Add(time.Hour), map[string]any{
		"calendar": bobsCalID, "recurrence": "FREQ=WEEKLY", "created_by": testhelpers.BobID,
	})
	utc := func(d int) time.Time {
		return time.Date(monday.Year(), monday.Month(), monday.Day()+d, 0, 0, 0, 0, time.UTC)
	}
	dayOff := event(dayOffID, "Day off", utc(0), utc(2), map[string]any{"all_day": true})
	for _, e := range []map[string]any{party, standup, moved, bobs, dayOff} {
		id, _ := e["id"].(string)
		f.Answer("GET /calendars/events/"+id, http.StatusOK, e)
		f.Answer("PATCH /calendars/events/"+id, http.StatusOK, e)
		f.Answer("DELETE /calendars/events/"+id, http.StatusNoContent, nil)
		f.Answer("PUT /calendars/events/"+id+"/answer", http.StatusOK, e)
		f.Answer("DELETE /calendars/events/"+id+"/answer", http.StatusNoContent, nil)
	}
	in := func(series string, n int) map[string]any {
		return map[string]any{"series": series, "recurrence_id": stamp(week(n))}
	}
	f.Answer("GET /calendars/"+calendarID+"/events", http.StatusOK, map[string]any{"list": []any{
		occurrence(party, monday, nil),
		occurrence(standup, week(0), in(standupID, 0)),
		occurrence(standup, week(1), in(standupID, 1)),
		occurrence(moved, week(2).AddDate(0, 0, 1), in(standupID, 2)),
		occurrence(standup, soon, map[string]any{"series": standupID, "recurrence_id": stamp(soon)}),
	}})
	f.Answer("GET /calendars/"+bobsCalID+"/events", http.StatusNotFound,
		map[string]any{"type": "NotFound", "message": "calendar does not exist"})
	answered := func(e map[string]any, n int) map[string]any {
		more := in(bobsID, n)
		more["invitation"], more["answer"] = true, "needs_action"
		return occurrence(e, week(n), more)
	}
	f.Answer("GET /calendars/invitations", http.StatusOK, map[string]any{"list": []any{
		answered(bobs, 0), answered(bobs, 1),
	}})
	f.Answer("POST /calendars/"+calendarID+"/events", http.StatusCreated, party)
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

// changed runs bp with args, which make one request, and returns it.
func changed(t *testing.T, args ...string) testhelpers.Call {
	t.Helper()
	f := signedIn(t)
	code, _, stderr := f.Run(t, args...)
	require.Equal(t, exitcode.OK, code, "%s: %s", args, stderr)
	calls := changes(f)
	require.Len(t, calls, 1, args)
	return calls[0]
}

// refused runs bp with args, which change nothing.
func refused(t *testing.T, want int, args ...string) string {
	t.Helper()
	f := signedIn(t)
	code, _, stderr := f.Run(t, args...)
	assert.Equal(t, want, code, "%s: %s", args, stderr)
	assert.Empty(t, changes(f), args)
	return stderr
}

func day(t time.Time) string { return t.Format(time.DateOnly) }

func TestList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "ev", "ls", "--from", day(monday), "--to", day(week(3)))
	require.Equal(t, exitcode.OK, code, stderr)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	require.Len(t, lines, 5, stdout)
	assert.Contains(t, lines[1], partyID+"\t"+day(monday)+" 09:00–10:00\tParty\tParis\tDefault\t\t")
	assert.Contains(t, lines[2], "Standup\tParis\tDefault\t\tevery week: Mon")
	assert.Contains(t, lines[4], movedID)
	assert.Contains(t, lines[4], "Late standup\tParis\tDefault\t\tyes")

	code, stdout, stderr = f.Run(t, "--json", "events", "list", "default", "--from", day(week(1)), "--to", day(week(2)))
	require.Equal(t, exitcode.OK, code, stderr)
	var got []map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &got), stdout)
	require.Len(t, got, 1)
	assert.Equal(t, stamp(week(1)), got[0]["recurrence_id"])

	refused(t, exitcode.Usage, "ev", "ls", "--from", "2026-12-24", "--to", "2026-12-24")
	refused(t, exitcode.Usage, "ev", "ls", "--from", "2026-01-01", "--to", "2027-12-24")
}

func TestShow(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	show := func(args ...string) string {
		code, stdout, stderr := f.Run(t, append([]string{"ev", "show"}, args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
		return stdout
	}
	party := show(partyID)
	assert.Contains(t, party, "When: "+day(monday)+" 09:00–11:00\n")
	assert.Contains(t, party, "accepted · Yes!\nZoe@example.org · declined\n")
	assert.Contains(t, party, "Description: Old text\n")

	assert.Contains(t, show(standupID), "Repeats: every week: Mon\n")
	assert.Contains(t, show(standupID), "My answer: accepted\n")
	// By its day, or the original start, which one moved keeps.
	assert.Contains(t, show(standupID, "--occurrence", day(week(1))), "My answer: declined\n")
	assert.Contains(t, show(standupID, "--occurrence", stamp(week(2))), "Title: Late standup\n")
	assert.Contains(t, show(standupID, "--occurrence", day(week(2).AddDate(0, 0, 1))), "Title: Late standup\n")
	// One of a calendar I can't read, through my invitations.
	assert.Contains(t, show(bobsID, "--occurrence", day(week(1))), "When: "+day(week(1)))

	refused(t, exitcode.NotFound, "ev", "show", standupID, "--occurrence", day(week(1).AddDate(0, 0, 2)))
	refused(t, exitcode.Usage, "ev", "show", partyID, "--occurrence", day(monday))
	refused(t, exitcode.Usage, "ev", "show", "Party")
}

func TestCreate(t *testing.T) {
	t.Parallel()
	start := day(monday)
	c := changed(t, "ev", "create", "Launch", "--start", start+" 14:00", "--duration", "1h30m", "--repeat", "weekly",
		"--attendee", "bob@example.com", "--attendee", "Zoe@example.org", "--call", "--body", "Bring cakes",
		"--location", "Room 2", "--status", "tentative")
	at := time.Date(monday.Year(), monday.Month(), monday.Day(), 14, 0, 0, 0, time.Local)
	assert.Equal(t, map[string]any{
		"title": "Launch", "start": stamp(at), "end": stamp(at.Add(90 * time.Minute)), "all_day": false,
		"time_zone": "UTC", "recurrence": "FREQ=WEEKLY;BYDAY=MO", "attendees": []any{testhelpers.BobID},
		"external_attendees": []any{map[string]any{"email": "zoe@example.org", "can_join_call": nil}},
		"call_enabled":       true, "description": "Bring cakes", "location": "Room 2", "status": "tentative",
	}, c.Body)

	for name, tc := range map[string]struct {
		args       []string
		start, end string
		allDay     bool
	}{
		"an hour":          {[]string{"--start", start + " 14:00"}, stamp(at), stamp(at.Add(time.Hour)), false},
		"until a time":     {[]string{"--start", start + " 14:00", "--end", "18:15"}, stamp(at), stamp(at.Add(255 * time.Minute)), false},
		"a day":            {[]string{"--start", start}, start + "T00:00:00Z", day(monday.AddDate(0, 0, 1)) + "T00:00:00Z", true},
		"until a last day": {[]string{"--start", start, "--end", day(monday.AddDate(0, 0, 2))}, start + "T00:00:00Z", day(monday.AddDate(0, 0, 3)) + "T00:00:00Z", true},
		"two days":         {[]string{"--start", start, "--duration", "2d"}, start + "T00:00:00Z", day(monday.AddDate(0, 0, 2)) + "T00:00:00Z", true},
	} {
		body := changed(t, append([]string{"ev", "add", "X"}, tc.args...)...).Body
		assert.Equal(t, []any{tc.start, tc.end, tc.allDay}, []any{body["start"], body["end"], body["all_day"]}, name)
	}

	for _, args := range [][]string{
		{},
		{"--start", "someday"},
		{"--start", start + " 14:00", "--end", "13:00"},
		{"--start", start + " 14:00", "--end", start},
		{"--start", start + " 14:00", "--all-day"},
		{"--start", start, "--end", start + " 14:00"},
		{"--start", start, "--duration", "2h"},
		{"--start", start, "--call"},
		{"--start", start + " 14:00", "--end", "15:00", "--duration", "1h"},
		{"--start", start + " 14:00", "--status", "maybe"},
	} {
		refused(t, exitcode.Usage, append([]string{"ev", "create", "X"}, args...)...)
	}
	refused(t, exitcode.NotFound, "ev", "create", "X", "--start", start, "--attendee", "nobody")
}

// Only what the flags say changes, and the event keeps how long it lasts.
func TestUpdate(t *testing.T) {
	t.Parallel()
	at := func(d time.Time, hour int) string {
		return stamp(time.Date(d.Year(), d.Month(), d.Day(), hour, 0, 0, 0, time.Local))
	}
	midnight := func(n int) string { return day(monday.AddDate(0, 0, n)) + "T00:00:00Z" }
	timed := func(start, end string) map[string]any {
		return map[string]any{"start": start, "end": end, "all_day": false}
	}
	next := monday.AddDate(0, 0, 3)
	for name, tc := range map[string]struct {
		args []string
		want map[string]any
	}{
		"title":     {[]string{partyID, "--title", "Fest"}, map[string]any{"title": "Fest"}},
		"no place":  {[]string{partyID, "--location", ""}, map[string]any{"location": ""}},
		"time":      {[]string{partyID, "--start", "10:00"}, timed(at(monday, 10), at(monday, 12))},
		"day":       {[]string{partyID, "--start", day(next)}, timed(at(next, 9), at(next, 11))},
		"end":       {[]string{partyID, "--end", "10:00"}, timed(at(monday, 9), at(monday, 10))},
		"no repeat": {[]string{standupID, "--scope", "all", "--repeat", "none"}, map[string]any{"recurrence": ""}},
		"whole days": {[]string{partyID, "--all-day"}, map[string]any{
			"start": midnight(0), "end": midnight(1), "all_day": true, "call_enabled": false,
		}},
		"other days": {[]string{dayOffID, "--start", day(next)}, map[string]any{
			"start": midnight(3), "end": midnight(5), "all_day": true,
		}},
		"hours": {[]string{dayOffID, "--all-day=false", "--start", "9:00"}, map[string]any{
			"start": at(monday, 9), "end": at(monday, 10), "all_day": false, "time_zone": "UTC",
		}},
		"one more": {[]string{partyID, "--attendee", "me,yann@example.org"}, map[string]any{
			"attendees": []any{testhelpers.BobID, testhelpers.UserID},
			"external_attendees": []any{
				map[string]any{"email": "zoe@example.org", "can_join_call": nil},
				map[string]any{"email": "yann@example.org", "can_join_call": nil},
			},
		}},
		"one less": {[]string{partyID, "--remove-attendee", "zoe@example.org"}, map[string]any{
			"external_attendees": []any{},
		}},
	} {
		assert.Equal(t, tc.want, changed(t, append([]string{"ev", "update"}, tc.args...)...).Body, name)
	}

	for _, args := range [][]string{
		{partyID},
		{partyID, "--scope", "one", "--title", "X"},
		{partyID, "--occurrence", day(monday), "--title", "X"},
		{standupID, "--title", "X"}, // One, or all?
		{standupID, "--scope", "some", "--title", "X"},
		{standupID, "--scope", "following", "--title", "X"},
		{standupID, "--occurrence", day(week(1)), "--repeat", "daily"},
		{standupID, "--occurrence", day(week(1)), "--attendee", "bob@example.com"},
		{movedID, "--occurrence", day(week(1)), "--title", "X"},
		{dayOffID, "--start", "9:00"},
		{dayOffID, "--call"},
	} {
		refused(t, exitcode.Usage, append([]string{"ev", "update"}, args...)...)
	}
	refused(t, exitcode.Forbidden, "ev", "update", bobsID, "--scope", "all", "--attendee", "me")
	refused(t, exitcode.NotFound, "ev", "update", partyID, "--remove-attendee", "yann@example.org")
}

// A change is to the occurrence named, by its original start, and starts
// from when that one is.
func TestScopes(t *testing.T) {
	t.Parallel()
	query := func(scope string, original time.Time) string {
		q := "scope=" + scope
		if !original.IsZero() {
			q += "&occurrence=" + strings.ReplaceAll(stamp(original), ":", "%3A")
		}
		return q
	}
	for name, tc := range map[string]struct {
		args  []string
		event string
		query string
		start time.Time
	}{
		"one": {
			[]string{standupID, "--occurrence", day(week(1))}, standupID, query("one", week(1)), week(1),
		},
		"those after": {
			[]string{standupID, "--occurrence", day(week(1)), "--scope", "following"},
			standupID, query("following", week(1)), week(1),
		},
		"those after one moved": {
			[]string{standupID, "--occurrence", stamp(week(2)), "--scope", "following"},
			standupID, query("following", week(2)), week(2),
		},
		"all":              {[]string{standupID, "--scope", "all"}, standupID, query("all", time.Time{}), week(0)},
		"changed":          {[]string{movedID}, movedID, query("one", week(2)), week(2).AddDate(0, 0, 1)},
		"all from changed": {[]string{movedID, "--scope", "all"}, standupID, query("all", time.Time{}), week(0)},
	} {
		c := changed(t, append([]string{"ev", "update", "--start", "11:00"}, tc.args...)...)
		assert.Equal(t, "/calendars/events/"+tc.event, c.Path, name)
		assert.ElementsMatch(t, strings.Split(tc.query, "&"), strings.Split(c.Query, "&"), name)
		assert.Equal(t, stamp(tc.start.Add(2*time.Hour)), c.Body["start"], name)
		assert.Equal(t, stamp(tc.start.Add(3*time.Hour)), c.Body["end"], name)

		c = changed(t, append([]string{"--yes", "ev", "rm"}, tc.args...)...)
		assert.Equal(t, http.MethodDelete, c.Method, name)
		assert.Equal(t, "/calendars/events/"+tc.event, c.Path, name)
		assert.ElementsMatch(t, strings.Split(tc.query, "&"), strings.Split(c.Query, "&"), name)
	}
	refused(t, exitcode.Usage, "--yes", "ev", "rm", standupID)
	refused(t, exitcode.Usage, "ev", "rm", partyID) // Without --yes.
}

func TestAnswer(t *testing.T) {
	t.Parallel()
	c := changed(t, "ev", "answer", bobsID, "maybe", "--comment", "Late")
	assert.Equal(t, map[string]any{"answer": "tentative", "comment": "Late"}, c.Body)
	c = changed(t, "ev", "answer", bobsID, "yes", "--occurrence", day(week(1)))
	assert.Equal(t, map[string]any{"answer": "accepted", "occurrence": stamp(week(1))}, c.Body)
	c = changed(t, "ev", "answer", bobsID, "no", "--remove")
	assert.Equal(t, http.MethodDelete, c.Method)

	refused(t, exitcode.Usage, "ev", "answer", bobsID)
	refused(t, exitcode.Usage, "ev", "answer", bobsID, "perhaps")
	refused(t, exitcode.Usage, "ev", "answer", bobsID, "yes", "--remove")
	refused(t, exitcode.Usage, "ev", "answer", partyID, "yes", "--occurrence", day(monday))
}

// BP_TOKEN alone doesn't say whose it is: bp asks.
func TestToken(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Env = map[string]string{
		"BP_CONFIG_DIR": t.TempDir(), "BP_CACHE_DIR": t.TempDir(), "BP_WORKSPACE": "http://team.example.com",
		"BP_TOKEN": f.Instance.Sessions()[0],
	}
	code, stdout, stderr := f.Run(t, "ev", "show", standupID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "My answer: accepted\n")
	code, _, stderr = f.Run(t, "ev", "update", partyID, "--attendee", "me")
	require.Equal(t, exitcode.OK, code, stderr)
}

// An event that repeats shows once.
func TestInvitations(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "ev", "invitations", "--from", day(monday), "--to", day(week(3)))
	require.Equal(t, exitcode.OK, code, stderr)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	require.Len(t, lines, 2, stdout)
	assert.Contains(t, lines[1], bobsID+"\t"+day(monday)+" 09:00–10:00\tBob's review\tParis\tevery week\tto answer")
	calls := f.Calls()
	assert.Contains(t, calls[len(calls)-1].Query, "answer=needs_action")

	code, _, stderr = f.Run(t, "ev", "inv", "--answer", "any")
	require.Equal(t, exitcode.OK, code, stderr)
	calls = f.Calls()
	assert.NotContains(t, calls[len(calls)-1].Query, "answer=")
	refused(t, exitcode.Usage, "ev", "inv", "--answer", "perhaps")
}

func TestCall(t *testing.T) {
	t.Parallel()
	person := func(id string, more map[string]any) map[string]any {
		p := map[string]any{"user": id, "device": "d", "external": false, "joined_at": stamp(monday), "left_at": nil}
		maps.Copy(p, more)
		return p
	}
	state := func(call any) map[string]any {
		return map[string]any{
			"call":      call,
			"opens_at":  stamp(monday.Add(-15 * time.Minute)),
			"closes_at": stamp(monday),
			"state":     "ongoing",
		}
	}
	f := signedIn(t)
	f.Answer("GET /calendars/events/"+standupID+"/call", http.StatusOK, state(map[string]any{
		"id": movedID, "chat": nil, "ended_at": nil, "ended_by": nil, "event": standupID, "kind": "video",
		"message": nil, "occurrence": nil, "ring": false, "started_at": stamp(monday), "started_by": nil,
		"bots": []any{map[string]any{
			"id": dayOffID, "user": partyID, "integration": partyID, "name": "Acme Notes", "state": "disconnected",
			"invited_at": stamp(monday), "invited_by": nil,
		}},
		"participants": []any{
			person(partyID, map[string]any{"external": true, "name": "Zoe"}),
			person(partyID, map[string]any{"external": true, "name": "Zoe", "device": "other"}),
			person(testhelpers.BobID, map[string]any{"left_at": stamp(monday)}),
		},
	}))
	f.Answer("GET /calendars/events/"+partyID+"/call", http.StatusOK, state(nil))
	f.Answer("POST /calendars/events/"+standupID+"/call/end", http.StatusNoContent, nil)

	args := []string{standupID, "--occurrence", day(week(1))}
	code, stdout, stderr := f.Run(t, append([]string{"ev", "call", "show"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "State: going on\n")
	assert.Contains(t, stdout, "In it: Zoe\n")
	assert.Contains(t, stdout, "Bots: Acme Notes (connection lost)\n")

	code, _, _ = f.Run(t, append([]string{"ev", "call", "end"}, args...)...)
	assert.Equal(t, exitcode.Usage, code)
	assert.Empty(t, changes(f))
	code, _, stderr = f.Run(t, append([]string{"--yes", "ev", "call", "end"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	require.Len(t, changes(f), 1)
	assert.Contains(t, changes(f)[0].Query, "occurrence=")

	code, _, _ = f.Run(t, "--yes", "ev", "call", "end", partyID)
	assert.Equal(t, exitcode.NotFound, code)
}

func TestCallBots(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	call := map[string]any{
		"opens_at": stamp(monday), "closes_at": stamp(monday), "state": "ongoing", "call": map[string]any{
			"id": movedID, "event": standupID, "kind": "video", "started_at": stamp(monday), "participants": []any{},
			"bots": []any{map[string]any{
				"id": dayOffID, "user": partyID, "integration": partyID, "name": "Acme Notes", "state": "invited",
				"invited_at": stamp(monday), "invited_by": nil,
			}},
		},
	}
	path := "/calendars/events/" + standupID + "/call"
	f.Answer("GET "+path, http.StatusOK, call)
	f.Answer("GET /calendars/events/"+partyID+"/call", http.StatusOK, map[string]any{
		"opens_at": stamp(monday), "closes_at": stamp(monday), "state": "open", "call": nil,
	})
	f.Answer("GET api.example.com/workspaces/members", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"user_id": partyID, "email": "", "first_name": "Acme Notes", "kind": "bot",
		"bot": map[string]any{"handle": "acme", "integration": partyID, "can_join_calls": true},
	}}})
	f.Answer("POST "+path+"/bots", http.StatusCreated, call)
	f.Answer("DELETE "+path+"/bots/"+dayOffID, http.StatusNoContent, nil)

	run := func(args ...string) (int, string, string) {
		return f.Run(t, append([]string{"ev", "call", "bots"}, args...)...)
	}
	code, stdout, stderr := run("ls", standupID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Acme Notes\tinvited, not there yet")

	code, _, stderr = run("invite", standupID, "acme", "--occurrence", day(week(1)))
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "Acme Notes invited to the call of Standup")
	code, _, stderr = run("rm", standupID, "--occurrence", day(week(1)))
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "Acme Notes removed from the call of Standup")
	sent := changes(f)
	require.Len(t, sent, 2)
	assert.Equal(t, map[string]any{"bot": partyID}, sent[0].Body)
	for _, c := range sent {
		assert.Contains(t, c.Query, "occurrence=")
	}

	code, _, _ = run("invite", partyID, "acme")
	assert.Equal(t, exitcode.NotFound, code, "no call is going on")
	code, _, _ = run("invite", standupID)
	assert.Equal(t, exitcode.Usage, code)
	assert.Len(t, changes(f), 2)
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "ev", "show", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, standupID+":Standup, "+day(soon))
	code, stdout, stderr = f.Run(t, "ev", "answer", standupID, "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "maybe")
	code, stdout, stderr = f.Run(t, "ev", "rm", standupID, "--occurrence", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, day(soon)+":")
}
