// Package botforms opens, reads, submits and cancels the forms of bots'
// messages (Client), and holds what a person fills in, one step at a time
// (Step): what to ask next, how an answer typed is read, and what is wrong
// with it. It asks nothing itself: package formview does. The rules of the
// forms are the server's own code, pkg/integration/forms.
package botforms

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/integration/forms"
	"busypeople.tech/server/pkg/realtime"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/live"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// State is a form as its person gets it.
type State = api.ChatsFormOutput

// The states of a form.
const (
	// StateWaiting is a form its integration must answer.
	StateWaiting = "waiting"
	// StateOpen is a form to fill in.
	StateOpen = "open"
	// StateDone is a form completed.
	StateDone = "done"
	// StateCanceled is a form ended without being completed.
	StateCanceled = "canceled"
	// StateFailed is a form its integration never gave.
	StateFailed = "failed"
)

// DefaultWait is how long to wait for an integration: the server gives up
// after 60 seconds, which it checks every 5.
const DefaultWait = 70 * time.Second

// readEvery is how often a form is read without a realtime socket.
const readEvery = time.Second

// Client is the routes of the forms.
type Client struct {
	St *app.State
	WS *session.Workspace
	R  *refs.Resolver
}

// BrokenError is values that break the rules of a form: nothing was sent to
// its integration. It never holds the values.
type BrokenError struct {
	// Fields are the rules broken, by input.
	Fields map[string][]forms.Rule
}

// Error implements error.
func (e *BrokenError) Error() string {
	return "the values break the rules of the form: " + strings.Join(slices.Sorted(maps.Keys(e.Fields)), ", ")
}

// Open opens the form of the button key of a message, or gives back the one
// already open.
func (c Client) Open(ctx context.Context, chat, message uuid.UUID, key string) (*State, error) {
	res, err := c.R.Client().ChatsIdMessagesMessageIdFormsPostWithResponse(ctx, chat, message,
		&api.ChatsIdMessagesMessageIdFormsPostParams{XBusypeopleWorkspace: c.R.Workspace()},
		api.ChatsPostFormInput{Key: key})
	if err != nil {
		return nil, c.refused(err)
	}
	if res.JSON201 != nil {
		return res.JSON201, nil
	}
	return res.JSON200, nil
}

// Read reads a form.
func (c Client) Read(ctx context.Context, id uuid.UUID) (*State, error) {
	s, err := c.read(ctx, id)
	return s, c.explain(id, err)
}

// Submit presses a button of the form s with values, as its next submission.
// Values the server finds wrong are a *BrokenError, a form that can't be sent
// now, or any more, a *conversation.RefusedError. It never sends twice: without an answer, the error says that the form may have been sent.
func (c Client) Submit(ctx context.Context, s *State, button string, values map[string]any) (*State, error) {
	res, err := c.R.Client().FormsIdSubmissionsPostWithResponse(ctx, s.Id,
		&api.FormsIdSubmissionsPostParams{XBusypeopleWorkspace: c.R.Workspace()},
		api.ChatsPostSubmissionInput{Submission: s.Submission + 1, Button: button, Values: &values})
	if err == nil {
		return res.JSON202, nil
	}
	refused, isRefused := errors.AsType[*api.APIError](err)
	_, isVersion := errors.AsType[*api.VersionError](err)
	switch {
	case isRefused && len(refused.Fields) > 0:
		broken := &BrokenError{Fields: make(map[string][]forms.Rule, len(refused.Fields))}
		for id, rules := range refused.Fields {
			for _, rule := range rules {
				broken.Fields[id] = append(broken.Fields[id], forms.Rule(rule))
			}
		}
		return nil, broken
	case isRefused && !errors.Is(err, api.ErrNotFound):
		err = c.refused(err)
		if why, ok := errors.AsType[*conversation.RefusedError](err); ok && why.Over {
			return nil, Over(c.St.Locale, why)
		}
		return nil, err
	case isRefused, isVersion, errors.Is(err, api.ErrUnauthorized):
		return nil, c.explain(s.Id, err)
	}
	return nil, c.St.Locale.Errorf(
		"the server didn't answer, and the form may have been sent: see bp forms show %s before sending it again (%s)",
		s.Id, err,
	)
}

// Over is the error of a form that can no longer be sent, and why.
func Over(loc i18n.Locale, why error) error {
	return exitcode.New(exitcode.Conflict, &conversation.RefusedError{
		Over: true, Text: loc.Get("the form can no longer be sent: %s", why),
	})
}

// Moved tells whether the form now isn't where before was: sent, answered or
// ended meanwhile.
func Moved(before, now *State) bool {
	return now.Submission != before.Submission || now.State != before.State
}

// Cancel ends a form without sending it. Nothing changes for one that is
// over.
func (c Client) Cancel(ctx context.Context, id uuid.UUID) error {
	_, err := c.R.Client().FormsIdDeleteWithResponse(ctx, id,
		&api.FormsIdDeleteParams{XBusypeopleWorkspace: c.R.Workspace()})
	return c.explain(id, err)
}

// Wait waits for the integration to answer the form s, for as long as limit,
// and returns the form as it is then: still waiting without an answer.
func (c Client) Wait(ctx context.Context, s *State, limit time.Duration) (*State, error) {
	if s.State != StateWaiting || limit <= 0 {
		return s, nil
	}
	latest := s
	waiting, stop := context.WithTimeout(ctx, limit)
	defer stop()
	w := live.Watcher{
		APIURL: c.WS.APIURL, Client: c.R.Client(), HTTP: c.St.HTTP, Every: readEvery,
		Match: func(f realtime.Frame) bool {
			var changed struct {
				ID uuid.UUID `json:"id"`
			}
			return f.Type == realtime.FrameFormUpdated && json.Unmarshal(f.Data, &changed) == nil && changed.ID == s.Id
		},
		Read: func(ctx context.Context) error {
			read, err := c.read(ctx, s.Id)
			if err != nil {
				return err
			}
			if latest = read; read.State != StateWaiting {
				stop()
			}
			return nil
		},
	}
	if err := w.Run(waiting); err != nil {
		return nil, c.explain(s.Id, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err //nolint:wrapcheck // The user left.
	}
	if latest.State == StateWaiting {
		// A frame may have been lost.
		return c.Read(ctx, s.Id)
	}
	return latest, nil
}

func (c Client) read(ctx context.Context, id uuid.UUID) (*State, error) {
	res, err := c.R.Client().FormsIdGetWithResponse(ctx, id,
		&api.FormsIdGetParams{XBusypeopleWorkspace: c.R.Workspace()})
	if err != nil {
		return nil, err //nolint:wrapcheck // Told by the callers.
	}
	return res.JSON200, nil
}

func (c Client) refused(err error) error {
	return conversation.Client{St: c.St, WS: c.WS, R: c.R}.Refused(err) //nolint:wrapcheck // Says what it is about.
}

// explain is an error of the API about the form id, as the user reads it.
func (c Client) explain(id uuid.UUID, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, api.ErrNotFound) {
		return exitcode.New(exitcode.NotFound, c.St.Locale.Errorf(
			"no form %s: it is deleted an hour after its last change, and only the person who opened it reads it", id))
	}
	return c.St.APIError(c.WS, err)
}
