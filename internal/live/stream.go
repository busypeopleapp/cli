package live

import (
	"context"
	"net/http"
	"time"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/realtime"
)

// Stream hands over the realtime frames themselves, as they come. What is
// sent while the socket is closed never comes: to show something up to
// date, use Watcher.
type Stream struct {
	// APIURL, Client and HTTP are those of Watcher.
	APIURL string
	Client *api.ClientWithResponses
	HTTP   *http.Client
	// Frame gets each frame, one at a time, in order. Its error ends Run.
	Frame func(f realtime.Frame) error
	// Opened, if set, runs each time the socket opens: again is true when
	// it was open before, so that frames may be missing.
	Opened func(again bool)
	// Closed, if set, runs each time the socket closes or can't open, with
	// why and when it is tried again.
	Closed func(err error, retryIn time.Duration)
}

// Run streams until ctx ends, which is no error, or Frame fails. It also
// ends with an error wrapping realtime.ErrSessionEnded or
// realtime.ErrNoRealtime; it tries again after any other.
func (s *Stream) Run(ctx context.Context) error {
	sock, err := socket(s.APIURL, s.Client, s.HTTP)
	if err != nil {
		return err
	}
	running, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	if s.Opened != nil {
		sock.OnConnect(func(_ context.Context, again bool) { s.Opened(again) })
	}
	if s.Closed != nil {
		sock.OnDisconnect(s.Closed)
	}
	sock.OnFrame(func(_ context.Context, f realtime.Frame) {
		if running.Err() != nil {
			return // The frames left once it stopped.
		}
		if failed := s.Frame(f); failed != nil {
			stop(failed)
		}
	})
	err = sock.Run(running)
	switch {
	case ctx.Err() != nil:
		return nil
	case running.Err() != nil:
		return context.Cause(running) //nolint:wrapcheck // Frame's error, as it is.
	default:
		return err //nolint:wrapcheck // The package's own errors, told apart by the caller.
	}
}
