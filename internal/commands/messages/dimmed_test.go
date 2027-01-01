package messages_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/messages"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/testhelpers"
)

// dimmedList are messages of a bot and of Bob, by number: those of the bot
// whose payload says true are dimmed.
func dimmedList() []any {
	of := func(n int, author, body string, payload any) map[string]any {
		return message(n, body, map[string]any{"author": author, "payload": payload})
	}
	return []any{
		of(1, botID, "**Asked** by Ana", map[string]any{"dimmed": true}),
		of(2, botID, "Still to do", nil),
		of(3, botID, "Shown again", map[string]any{"dimmed": false}),
		of(4, botID, "Odd", map[string]any{"dimmed": "true"}),
		of(5, bobID, "A person", map[string]any{"dimmed": true}),
	}
}

// colored is bp messages on a terminal, with colors or not, which writes to
// out.
func colored(out *bytes.Buffer, colors bool) app.CommandFunc {
	return func(st *app.State) *cli.Command {
		cmd := messages.Command(st)
		cmd.Before = func(ctx context.Context, _ *cli.Command) (context.Context, error) {
			var err error
			st.Printer, err = output.New(out, output.Options{
				Terminal: true, Profile: colorprofile.TrueColor, NoColor: !colors, Locale: st.Locale,
			})
			return ctx, err
		}
		return cmd
	}
}

// onColors runs bp messages on a terminal and gives what it shows.
func onColors(t *testing.T, colors bool, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	f := testhelpers.SignIn(t, colored(&out, colors))
	serveDimmed(f)
	code, _, stderr := f.Run(t, append([]string{"msg"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.False(t, strings.ContainsAny(out.String(), "\x1c\x1d"), "no mark is left")
	return out.String()
}

func serveDimmed(f *testhelpers.SignedIn) {
	serveBot(f, false, nil)
	list := dimmedList()
	f.Answer("GET "+route, http.StatusOK, map[string]any{"list": list})
	f.Answer("GET "+route+"/"+id(1)+"/thread", http.StatusOK, map[string]any{"root": list[0], "replies": list[1:]})
	f.Answer("GET "+route+"/"+id(1)+"/edits", http.StatusOK, map[string]any{
		"message": list[0],
		"edits": []any{
			map[string]any{"version": 1, "body": "First", "edited_by": botID, "edited_at": "2026-12-20T11:00:00Z"},
			map[string]any{
				"version": 2, "body": "Second", "edited_by": botID, "edited_at": "2026-12-20T11:05:00Z",
				"payload": map[string]any{"dimmed": true},
			},
		},
	})
}

// dimLines are the lines of out with dim text.
func dimLines(out string) []string {
	var dim []string
	for line := range strings.Lines(out) {
		if text := strings.TrimSpace(ansi.Strip(line)); text != "" && strings.Contains(line, "\x1b[2;") {
			dim = append(dim, text)
		}
	}
	return dim
}

func TestDimmed(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"ls", "general"}, {"ls", "general", "--thread", id(1)}} {
		dim := dimLines(onColors(t, true, args...))
		require.Len(t, dim, 2, args)
		assert.True(t, strings.HasPrefix(dim[0], "Acme · "), dim[0])
		assert.Equal(t, "Asked by Ana", dim[1])
	}
	dim := dimLines(onColors(t, true, "history", "general", id(1)))
	require.Len(t, dim, 3)
	assert.Equal(t, []string{"Asked by Ana", "Second"}, dim[1:], "each version as it was")
}

// Without colors, a message shows as usual, and nothing says it is dimmed.
func TestDimmedNoColors(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"ls", "general"}, {"history", "general", id(1)}} {
		out := onColors(t, false, args...)
		assert.Empty(t, dimLines(out))
		assert.Contains(t, ansi.Strip(out), "by Ana")
		assert.NotContains(t, strings.ToLower(out), "dimmed")
	}
	f := testhelpers.SignIn(t, messages.Command)
	serveDimmed(f)
	code, stdout, stderr := f.Run(t, "msg", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "\tAcme\t**Asked** by Ana\n")
	assert.False(t, strings.ContainsAny(stdout, "\x1b\x1c\x1d"))
}

// The JSON modes give the payload as the server does.
func TestDimmedJSON(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, messages.Command)
	serveDimmed(f)
	for _, mode := range []string{"--json", "--jsonl"} {
		code, stdout, stderr := f.Run(t, mode, "msg", "ls", "general")
		require.Equal(t, exitcode.OK, code, stderr)
		var list []map[string]any
		if mode == "--json" {
			require.NoError(t, json.Unmarshal([]byte(stdout), &list))
		} else {
			for line := range strings.Lines(stdout) {
				var m map[string]any
				require.NoError(t, json.Unmarshal([]byte(line), &m))
				list = append(list, m)
			}
		}
		require.Len(t, list, 5)
		for i, want := range []any{true, nil, false, "true", true} {
			payload, _ := list[i]["payload"].(map[string]any)
			assert.Equal(t, want, payload["dimmed"], "%s, message %d", mode, i+1)
		}
	}
	code, stdout, stderr := f.Run(t, "--jq", ".edits[1].payload", "msg", "history", "general", id(1))
	require.Equal(t, exitcode.OK, code, stderr)
	assert.JSONEq(t, `{"dimmed": true}`, stdout)
}

// A message dimmed, then shown as usual again, while it is followed.
func TestFollowDimmed(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	f := testhelpers.SignIn(t, colored(&out, true))
	serveBot(f, false, nil)
	event := func(n int, payload any) map[string]any {
		return map[string]any{"seq": n, "type": "message.updated", "data": message(7, "Ready", map[string]any{
			"author": botID, "edited_at": "2026-12-20T11:00:00Z", "payload": payload,
		})}
	}
	f.Answer("POST /realtime/tickets", http.StatusNotImplemented, map[string]any{"type": "None", "message": "none"})
	f.Instance.Handle("GET /chats/"+generalID+"/events", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("after") != "7" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"type": "Forbidden", "message": "not a member"}`))
			return
		}
		answer(w, map[string]any{"more": true, "list": []any{event(8, map[string]any{"dimmed": true}), event(9, nil)}})
	})
	code, _, _ := f.Run(t, "msg", "ls", "general", "--follow")
	assert.Equal(t, exitcode.Forbidden, code)
	assert.Equal(t, 3, strings.Count(ansi.Strip(out.String()), "Ready"), "as it was, dimmed, as usual again")
	dim := dimLines(out.String())
	require.Len(t, dim, 2)
	assert.Equal(t, "Ready", dim[1])
}
