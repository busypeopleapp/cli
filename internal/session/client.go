package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"

	"busypeople.tech/cli/internal/version"
)

// ClientName is what bp tells the server it is (X-BusyPeople-Client):
// cli/<version>, which names its sessions in the user's sessions list.
func ClientName() string {
	return "cli/" + strings.TrimPrefix(version.Semver(), "v")
}

// NewClient returns a client of the API at apiURL, after checking that
// the server speaks bp's API (api.ErrIncompatibleVersion otherwise).
// workspaceID and device, the name of this machine (State.DeviceName), are
// sent with every request when not empty; token, when not nil, gives the
// session's token.
func NewClient(
	ctx context.Context,
	httpClient *http.Client,
	apiURL, workspaceID, device string,
	token func(ctx context.Context) (string, error),
) (*api.ClientWithResponses, error) {
	opts := []api.Option{
		api.WithURL(apiURL),
		api.WithHTTPClient(httpClient),
		api.WithClientName(ClientName()),
		api.WithDeviceName(device),
	}
	if workspaceID != "" {
		opts = append(opts, api.WithWorkspace(workspaceID))
	}
	if token != nil {
		opts = append(opts, api.WithTokenFunc(token))
	}
	c, err := api.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %s: %w", apiURL, err)
	}
	return c, nil
}

// Request returns a request of the API of c, for routes the generated
// client doesn't call (bp api): method and path (its query included)
// relative to the API's URL, with the headers c sets: the client's name,
// the workspace and the session's token. Send it with an [http.Client]: it
// gets every answer as the server sent it, errors included.
func Request(
	ctx context.Context,
	c *api.ClientWithResponses,
	method, path string,
	body io.Reader,
) (*http.Request, error) {
	raw, ok := c.ClientInterface.(*api.Client)
	if !ok {
		return nil, errors.New("not a client of busypeople.tech/server/pkg/api")
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(raw.Server, "/")+path, body)
	if err != nil {
		return nil, fmt.Errorf("failed to build the request: %w", err)
	}
	for _, edit := range raw.RequestEditors {
		if err = edit(ctx, req); err != nil {
			return nil, err
		}
	}
	return req, nil
}

// Refresh extends the session of c, and returns its new token and end.
func Refresh(ctx context.Context, c *api.ClientWithResponses) (string, time.Time, error) {
	res, err := c.SessionsRefreshGetWithResponse(ctx, nil)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to refresh the session: %w", err)
	}
	out := res.JSON200
	if out == nil || out.Session == nil {
		return "", time.Time{}, ErrNoSession
	}
	return out.Session.Token, out.Session.Expire, nil
}
