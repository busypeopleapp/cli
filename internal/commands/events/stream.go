package events

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"busypeople.tech/server/pkg/realtime"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/live"
	"busypeople.tech/cli/internal/output"
)

const flagKind = "kind"

// notificationsRead is a kind pkg/realtime has no constant for yet.
const notificationsRead = "notifications.read"

// streamKinds are the kinds of realtime events a member gets.
var streamKinds = []string{
	realtime.FrameCalendarEvent,
	realtime.FrameChatEvent,
	realtime.FrameDocumentAwareness,
	realtime.FrameDocumentEditors,
	realtime.FrameDocumentEvent,
	realtime.FrameDocumentSteps,
	realtime.FrameE2EEUpdated,
	realtime.FrameNotification,
	notificationsRead,
	realtime.FramePresence,
	realtime.FrameProjectEvent,
	realtime.FrameProjectGroupEvent,
	realtime.FrameProjectsAccessChanged,
	realtime.FrameProjectsFavoritesChanged,
	realtime.FrameSessionsChanged,
	realtime.FrameTyping,
	realtime.FrameUserUpdated,
	realtime.FrameWorkspaceEmoji,
	realtime.FrameIntegrationDeleted,
	realtime.FrameIntegrationUpdated,
	realtime.FrameMemberUpdated,
	realtime.FrameMemberErased,
	realtime.FrameWorkspaceState,
}

func streamCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    "stream",
		Aliases: []string{"watch"},
		Usage:   loc.Get("Print the realtime events of the workspace as they come"),
		Description: loc.Get(
			"For scripts and debugging, until Ctrl+C: what the apps receive when something changes, not only in calendars. Events mostly carry ids, to read through the API (bp api). With --jsonl, one JSON object a line. The server sends an event once: those of a lost connection are missing, which is told on stderr. --kind takes a kind (project.event) or the start of several (document), and can be repeated.",
		),
		Flags: []cli.Flag{
			&cli.StringSliceFlag{Name: flagKind, Usage: loc.Get("only the events of this `kind`")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return runStream(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{flagKind: complete.Words(streamKinds...)}})
}

func runStream(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() != 0 {
		return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
	}
	if err := st.Endless(cmd.FullName()); err != nil {
		return err
	}
	kinds := cmd.StringSlice(flagKind)
	for _, k := range kinds {
		if !slices.ContainsFunc(streamKinds, func(known string) bool { return isKind(known, k) }) {
			return app.UsageError{Err: loc.Errorf("no realtime event is of kind %s: give one of %s",
				k, strings.Join(streamKinds, ", "))}
		}
	}
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return err
	}
	p := &streamed{
		st: st, kinds: kinds, workspace: ws.ID,
		rows: st.Printer.List(loc.Get("KIND"), loc.Get("TIME"), loc.Get("CONTENT")).Live(),
	}
	s := live.Stream{
		APIURL: ws.APIURL, Client: c, HTTP: st.HTTP,
		Frame: p.frame, Opened: p.opened, Closed: p.closed,
	}
	err = s.Run(ctx)
	switch {
	case errors.Is(err, realtime.ErrNoRealtime):
		return exitcode.New(exitcode.Failure, loc.Errorf("%s runs without realtime: it sends no events", ws.APIURL))
	case errors.Is(err, realtime.ErrSessionEnded):
		return st.SignInAgain(ws)
	default:
		return err
	}
}

// content is a realtime event in a row, whose other cells tell the rest.
type content struct {
	Chat string          `json:"chat,omitempty"`
	Seq  int64           `json:"seq,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

// streamed prints the realtime events of a workspace.
type streamed struct {
	st        *app.State
	kinds     []string
	workspace string
	rows      *output.ListWriter
}

// frame prints f, unless it is of another workspace of the user (a session
// gets those of them all) or of a kind not asked for.
func (p *streamed) frame(f realtime.Frame) error {
	if f.Workspace != "" && f.Workspace != p.workspace {
		return nil
	}
	if len(p.kinds) > 0 && !slices.ContainsFunc(p.kinds, func(k string) bool { return isKind(f.Type, k) }) {
		return nil
	}
	text, err := json.Marshal(content{Chat: f.Chat, Seq: f.Seq, Data: f.Data})
	if err != nil {
		return err //nolint:wrapcheck // Never: the frame was read from JSON.
	}
	return p.rows.Add(f, f.Type, i18n.ExactClock(p.st.Locale, time.Now()), string(text))
}

func (p *streamed) opened(again bool) {
	loc := p.st.Locale
	if again {
		_ = p.st.Printer.Notice(loc.Get("Connected again: the events sent meanwhile are missing."))
		return
	}
	_ = p.st.Waiting(loc.Get("Connected: waiting for events, until Ctrl+C."))
}

func (p *streamed) closed(err error, retryIn time.Duration) {
	_ = p.st.Printer.Notice(p.st.Locale.Get("Not connected (%s): trying again in %s.",
		err, retryIn.Round(time.Second/10)))
}

// isKind tells whether kind is asked, or starts with it: document.steps is
// of the kind document.
func isKind(kind, asked string) bool {
	return kind == asked || strings.HasPrefix(kind, strings.TrimSuffix(asked, ".")+".")
}
