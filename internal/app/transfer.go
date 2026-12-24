package app

import (
	"context"

	"busypeople.tech/server/pkg/api"

	"busypeople.tech/cli/internal/session"
)

// TransferSession is Session for a command that uploads or downloads
// files: --timeout ends a request where nothing moves for that long
// (session.ErrStalled), instead of bounding the whole of it.
func (st *State) TransferSession(
	ctx context.Context,
	ref string,
) (*session.Workspace, *api.ClientWithResponses, error) {
	client := *st.HTTP
	client.Timeout = 0
	client.Transport = &session.StallTransport{Next: st.HTTP.Transport, Timeout: st.Timeout}
	moving := *st
	moving.HTTP = &client
	return moving.Session(ctx, ref)
}
