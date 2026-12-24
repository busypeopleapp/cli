// Package live tells a command when something changed in the workspace, as
// it happens: through the server's realtime socket, or by asking regularly
// while there is none (Watcher). Stream gives the socket's frames.
package live

import (
	"context"
	"errors"
	"net/http"
	"time"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/realtime"
	"github.com/google/uuid"
)

// DefaultEvery is how often Watcher reads while the socket is not open.
const DefaultEvery = 5 * time.Second

// noRealtime is the type of the API's error on a server without realtime.
const noRealtime = "NoRealtime"

// Watcher reads again what a command shows each time it may have changed.
type Watcher struct {
	// APIURL is the API's address, Client a client of the session and HTTP
	// what sends its requests: the socket uses its TLS configuration.
	APIURL string
	Client *api.ClientWithResponses
	HTTP   *http.Client
	// Workspace and Chat are a chat the user reads without being a member
	// (a public channel): the server only sends its changes to those who
	// ask. Leave Chat empty otherwise.
	Workspace uuid.UUID
	Chat      uuid.UUID
	// Match tells the frames that announce a change.
	Match func(f realtime.Frame) bool
	// Read reads what changed since it last did. It runs at the start, on
	// each frame matched, each time the socket opens (what happened while
	// it was closed is never sent) and every Every while it is not open.
	// Its error ends Run, but for those that may pass, which Every retries:
	// the network's, and the server's own (5xx).
	Read func(ctx context.Context) error
	// Every is DefaultEvery when zero.
	Every time.Duration
}

// Run reads until ctx ends, which is no error, or Read fails for good. The
// session ending makes Read fail: the API refuses it too.
func (w *Watcher) Run(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	changed := make(chan struct{}, 1)
	open := make(chan bool, 1)
	ended, err := w.socket(ctx, changed, open)
	if err != nil {
		return err
	}
	defer func() {
		stop()
		<-ended
	}()
	every := w.Every
	if every <= 0 {
		every = DefaultEvery
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	connected, again := false, true
	for {
		if again {
			err = w.Read(ctx)
			if ctx.Err() != nil {
				return nil // Stopped by the user while it read.
			}
			if err != nil && !passing(err) {
				return err
			}
		}
		// A read that failed is tried again at the next tick.
		failed := again && err != nil
		select {
		case <-ctx.Done():
			return nil
		case connected = <-open:
			again = connected
		case <-changed:
			again = true
		case <-tick.C:
			again = !connected || failed
		}
	}
}

// socket opens the realtime socket and keeps it open until ctx ends:
// changed gets the frames matched, open whether it is open. What it returns
// is closed once the socket stopped.
func (w *Watcher) socket(ctx context.Context, changed chan struct{}, open chan bool) (<-chan struct{}, error) {
	s, err := socket(w.APIURL, w.Client, w.HTTP)
	if err != nil {
		return nil, err
	}
	// The latest state replaces the one nobody read yet.
	set := func(is bool) {
		select {
		case <-open:
		default:
		}
		select {
		case open <- is:
		case <-ctx.Done():
		}
	}
	s.OnConnect(func(context.Context, bool) { set(true) })
	s.OnDisconnect(func(error, time.Duration) { set(false) })
	s.OnFrame(func(_ context.Context, f realtime.Frame) {
		if !w.Match(f) {
			return
		}
		select {
		case changed <- struct{}{}:
		default: // One is waiting: it will read this change too.
		}
	})
	if w.Chat != uuid.Nil {
		if err = s.Watch(ctx, w.Workspace.String(), w.Chat.String()); err != nil {
			return nil, err //nolint:wrapcheck // Never before the first connection.
		}
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		// Without realtime, or once the session ended, Read goes on alone,
		// and says what is wrong.
		_ = s.Run(ctx)
		if ctx.Err() == nil {
			set(false)
		}
	}()
	return ended, nil
}

// socket is the realtime socket of the API at apiURL, for the session of c.
func socket(apiURL string, c *api.ClientWithResponses, sender *http.Client) (*realtime.Socket, error) {
	ticket := func(ctx context.Context) (string, error) {
		res, err := c.RealtimeTicketsPostWithResponse(ctx)
		if err != nil {
			apiErr, _ := errors.AsType[*api.APIError](err)
			switch {
			case errors.Is(err, api.ErrUnauthorized):
				return "", errors.Join(realtime.ErrSessionEnded, err)
			case apiErr != nil && apiErr.Type == noRealtime:
				return "", errors.Join(realtime.ErrNoRealtime, err)
			}
			return "", err //nolint:wrapcheck // The socket says what it is about.
		}
		return res.JSON201.Ticket, nil
	}
	return realtime.New( //nolint:wrapcheck // The address is the workspace's: its error says so.
		apiURL, ticket, realtime.WithHTTPClient(sender),
	)
}

// passing tells whether err may not last: the network's errors, and the
// server's own.
func passing(err error) bool {
	if e, ok := errors.AsType[*api.APIError](err); ok {
		return e.Status >= http.StatusInternalServerError || e.Status == http.StatusTooManyRequests
	}
	_, network := errors.AsType[interface {
		error
		Timeout() bool
	}](err)
	return network
}
