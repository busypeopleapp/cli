package refs

import (
	"context"
	"slices"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/paging"
)

// presenceBatch is the most members the server gives the presence of at
// once.
const presenceBatch = 100

// People are the members of the workspace, by name, its bots left out.
func (r *Resolver) People(ctx context.Context) ([]Member, error) {
	var members []Member
	err := paging.Fetch(ctx, paging.Options{All: true},
		func(ctx context.Context, rng string) (paging.Page[api.WorkspacesWorkspaceMemberOutput], error) {
			res, err := r.c.WorkspacesMembersGetWithResponse(ctx, &api.WorkspacesMembersGetParams{
				XBusypeopleWorkspace: r.id, Range: &rng, Kind: new(api.WorkspacesMembersGetParamsKind("person")),
			})
			if err != nil {
				return paging.Page[api.WorkspacesWorkspaceMemberOutput]{}, r.st.APIError(r.ws, err)
			}
			return paging.Page[api.WorkspacesWorkspaceMemberOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		}, func(m api.WorkspacesWorkspaceMemberOutput) error {
			if !m.Removed {
				members = append(members, Member{ID: m.UserId, Email: m.Email, Name: MemberName(m)})
			}
			return nil
		})
	return members, err //nolint:wrapcheck // The API's error, or none.
}

// Presence tells which of the members are there, by id. Those who are not
// members are left out.
func (r *Resolver) Presence(
	ctx context.Context,
	members ...uuid.UUID,
) (map[uuid.UUID]api.RealtimePresenceOutput, error) {
	list := make(map[uuid.UUID]api.RealtimePresenceOutput, len(members))
	for chunk := range slices.Chunk(members, presenceBatch) {
		res, err := r.c.RealtimePresenceGetWithResponse(ctx,
			&api.RealtimePresenceGetParams{XBusypeopleWorkspace: r.id, User: &chunk})
		if err != nil {
			return nil, r.st.APIError(r.ws, err)
		}
		for _, p := range res.JSON200.List {
			list[p.User] = p
		}
	}
	return list, nil
}
