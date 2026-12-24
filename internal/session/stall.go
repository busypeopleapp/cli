package session

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

// ErrStalled is a request ended because nothing moved for too long.
var ErrStalled = errors.New("nothing moved for too long")

// StallTransport ends a request once no byte of its body or of its
// answer moved for Timeout, with ErrStalled: for transfers, which may
// take any time as long as they go on, where [http.Client]'s Timeout
// bounds the whole of them.
type StallTransport struct {
	// Next sends the requests; http.DefaultTransport when nil.
	Next http.RoundTripper
	// Timeout is how long a request may stay still; 0 is forever.
	Timeout time.Duration
}

// RoundTrip sends req, watching what moves.
func (t *StallTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	next := t.Next
	if next == nil {
		next = http.DefaultTransport
	}
	if t.Timeout <= 0 {
		return next.RoundTrip(req) //nolint:wrapcheck // A transport hands on the errors as they are.
	}
	ctx, cancel := context.WithCancelCause(req.Context())
	timer := time.AfterFunc(t.Timeout, func() { cancel(ErrStalled) })
	stop := func() {
		timer.Stop()
		cancel(nil)
	}
	moved := func() { timer.Reset(t.Timeout) }
	watched := req.Clone(ctx)
	if req.Body != nil && req.Body != http.NoBody {
		watched.Body = &watchedBody{ReadCloser: req.Body, ctx: ctx, moved: moved}
	}
	res, err := next.RoundTrip(watched)
	if err != nil {
		err = stalled(ctx, err)
		stop()
		return nil, err
	}
	moved()
	res.Body = &watchedBody{ReadCloser: res.Body, ctx: ctx, moved: moved, stop: stop}
	return res, nil
}

// watchedBody tells when its bytes move, and when it is closed.
type watchedBody struct {
	io.ReadCloser

	ctx   context.Context //nolint:containedctx // It tells why a read failed.
	moved func()
	stop  func()
}

// Read reads the body.
func (b *watchedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.moved()
	}
	if err != nil && !errors.Is(err, io.EOF) {
		err = stalled(b.ctx, err)
	}
	return n, err
}

// Close closes the body and stops watching.
func (b *watchedBody) Close() error {
	if b.stop != nil {
		defer b.stop()
	}
	return b.ReadCloser.Close() //nolint:wrapcheck // As the body gives it.
}

// stalled is ErrStalled when it is why ctx ended, err otherwise.
func stalled(ctx context.Context, err error) error {
	if errors.Is(context.Cause(ctx), ErrStalled) {
		return ErrStalled
	}
	return err
}
