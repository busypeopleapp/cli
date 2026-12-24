// Package httplog prints the requests bp sends and the answers it gets,
// with their headers, for --verbose.
package httplog

import (
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"busypeople.tech/server/pkg/api"
)

// Masked is what a secret header shows instead of its value.
const Masked = "***"

// Transport prints each request and its answer to Out, then hands them
// on: > lines for the request, < lines for the answer. The token and
// cookies are masked.
type Transport struct {
	// Next sends the requests; http.DefaultTransport when nil.
	Next http.RoundTripper
	// Out gets the lines, stderr in bp.
	Out io.Writer

	mu sync.Mutex
}

// RoundTrip prints req, sends it, and prints its answer.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	next := t.Next
	if next == nil {
		next = http.DefaultTransport
	}
	start := time.Now()
	res, err := next.RoundTrip(req)
	took := time.Since(start).Round(time.Millisecond)

	var b strings.Builder
	_, _ = fmt.Fprintf(&b, "> %s %s\n", req.Method, req.URL.Redacted())
	writeHeaders(&b, ">", req.Header)
	switch {
	case err != nil:
		_, _ = fmt.Fprintf(&b, "< %v (%s)\n", err, took)
	default:
		_, _ = fmt.Fprintf(&b, "< %s %s (%s)\n", res.Proto, res.Status, took)
		writeHeaders(&b, "<", res.Header)
	}
	b.WriteString("\n")
	// Requests may run in parallel: each one's lines stay together.
	t.mu.Lock()
	defer t.mu.Unlock()
	_, _ = io.WriteString(t.Out, b.String())
	return res, err //nolint:wrapcheck // A transport hands on the errors as they are.
}

// writeHeaders writes headers sorted by name, one per line.
func writeHeaders(b *strings.Builder, prefix string, headers http.Header) {
	for _, name := range slices.Sorted(maps.Keys(headers)) {
		for _, value := range headers[name] {
			_, _ = fmt.Fprintf(b, "%s %s: %s\n", prefix, name, mask(name, value))
		}
	}
}

// mask hides the value of a secret header, keeping its scheme
// (Bearer ***).
func mask(name, value string) string {
	switch http.CanonicalHeaderKey(name) {
	case "Authorization", "Proxy-Authorization":
		if scheme, _, ok := strings.Cut(value, " "); ok {
			return scheme + " " + Masked
		}
		return Masked
	case "Cookie", "Set-Cookie", http.CanonicalHeaderKey(api.HeaderDevice):
		return Masked
	default:
		return value
	}
}
