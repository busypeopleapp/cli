package home_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/home"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const calendarID = "0199b000-0000-7000-8000-000000000a01"

var summary = map[string]any{
	"invitations": 1, "mentions": 0, "notifications_unread": 3, "reminders_due": 0,
	"reviews_due": 0, "tasks_due_today": 0, "tasks_overdue": 2,
}

func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, home.Command)
	f.Answer("GET /home/summary", http.StatusOK, summary)
	return f
}

func TestDashboard(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /calendars/", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"id": calendarID, "default": true, "name": "Ada", "created_at": "2026-12-01T10:00:00Z"},
	}})
	f.Answer("GET /calendars/"+calendarID+"/events", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"event": calendarID, "calendar": calendarID, "status": "confirmed", "all_day": true,
			"start": "2026-12-22T00:00:00Z", "end": "2026-12-23T00:00:00Z", "busy": true,
			"details": map[string]any{"title": "Release day", "masked": false},
		},
		map[string]any{
			"event": calendarID, "calendar": calendarID, "status": "cancelled", "all_day": true,
			"start": "2026-12-23T00:00:00Z", "end": "2026-12-24T00:00:00Z", "busy": true,
			"details": map[string]any{"title": "Called off", "masked": false},
		},
		map[string]any{
			"event": calendarID, "calendar": calendarID, "status": "confirmed", "all_day": true,
			"start": "2026-12-24T00:00:00Z", "end": "2026-12-25T00:00:00Z", "busy": true, "details": nil,
		},
	}})

	code, stdout, stderr := f.Run(t, "home")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "## Needs me\n\n- 2 overdue tasks\n- 1 invitation to answer\n- 3 unread notifications\n")
	assert.Contains(t, stdout, "## My tasks\n\n- #1 Write the notes · store\n- #2 Ship the cart · store\n")
	assert.Contains(t, stdout, "all day Release day\n")
	assert.Contains(t, stdout, "all day busy\n", "an event whose details are hidden")
	assert.NotContains(t, stdout, "Called off")
	calls := f.Calls()
	assert.Contains(t, calls[len(calls)-1].Query, "from=")

	code, stdout, stderr = f.Run(t, "h", "--jq", ".summary.tasks_overdue, (.events | length)")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "2\n2\n", stdout)

	code, _, _ = f.Run(t, "home", "extra")
	assert.Equal(t, exitcode.Usage, code)
}

// TestDashboardPartialList shows the first of my tasks when there are more:
// the server answers 206.
func TestDashboardPartialList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /calendars/", http.StatusOK, map[string]any{"list": []any{}})
	f.Answer("GET /projects/tasks/mine", http.StatusPartialContent, map[string]any{"list": []any{
		map[string]any{
			"id": calendarID, "number": 7, "name": "Water the plants",
			"project": map[string]any{"id": testhelpers.StoreID, "slug": "store", "name": "Store"},
		},
	}})
	code, stdout, stderr := f.Run(t, "home")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "- #7 Water the plants · store\n")
}

func TestDashboardWithoutCalendars(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /calendars/", http.StatusForbidden, map[string]any{"type": "Forbidden", "message": "off"})
	code, stdout, stderr := f.Run(t, "home")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "No event in the next 7 days.")
}

func TestSummaryAndPulse(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "home", "summary")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Overdue tasks: 2\n")
	assert.Contains(t, stdout, "Unread notifications: 3\n")

	f.Answer("GET /home/pulse", http.StatusOK, map[string]any{
		"open_tasks": 12, "done_this_week": 4, "reviews_waiting": 1, "events_this_week": 5,
		"projects": []any{map[string]any{
			"id": testhelpers.StoreID, "slug": "store", "name": "Store", "opened_tasks_count": 1,
			"sprint": map[string]any{
				"number": 2, "tasks_count": 5, "done_tasks_count": 3,
				"start_date": "2026-12-14", "end_date": "2026-12-27",
			},
		}},
	})
	code, stdout, stderr = f.Run(t, "home", "pulse")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "- **Open tasks:** 12\n- **Done this week:** 4\n")
	assert.Contains(t, stdout, "- **store** Store · 1 open task · sprint 2: 3/5 done, 2026-12-14 to 2026-12-27\n")
}

func TestTeamAndReadFirst(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	member := map[string]any{
		"id": testhelpers.BobID, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin",
		"kind": "member", "account": "active",
	}
	f.Answer("GET /home/team", http.StatusOK, map[string]any{
		"groups": []any{map[string]any{
			"id": testhelpers.GroupID, "name": "Engineering", "members_count": 2, "members": []any{member},
		}},
		"projects": []any{},
		"people":   []any{member},
	})
	code, stdout, stderr := f.Run(t, "home", "team")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "## Groups\n\n- Engineering · 2 members\n\n## People\n\n- Bob Martin <bob@example.com>\n", stdout)

	f.Answer("GET /home/start-here", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"id": testhelpers.StoreID, "name": "Welcome", "access": "view", "profile": "page",
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-05T10:00:00Z", "labels": []any{},
		"from": []any{
			map[string]any{"kind": "workspace", "id": nil},
			map[string]any{"kind": "project", "id": testhelpers.StoreID, "slug": "store", "name": "Store"},
		},
	}}})
	code, stdout, stderr = f.Run(t, "home", "rf")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "ID\tNAME\tFROM\tUPDATED\n"+testhelpers.StoreID+"\tWelcome\tworkspace, store\t2026-12-05\n", stdout)
}
