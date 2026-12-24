package refs

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/paging"
)

// Group returns the workspace group (of members, not of projects) ref
// names: its name, case ignored, or its id.
func (r *Resolver) Group(ctx context.Context, ref string) (*api.WorkspacesGroupOutput, error) {
	groups, err := r.groups(ctx)
	if err != nil {
		return nil, err
	}
	return Pick(r.st.Locale, ref, groups,
		func(g api.WorkspacesGroupOutput) (uuid.UUID, []string) { return g.Id, []string{g.Name} },
		r.st.Locale.Errorf("no group %s in %s", ref, r.ws.Host))
}

// GroupNames returns the names of the workspace groups, by id.
func (r *Resolver) GroupNames(ctx context.Context) (map[uuid.UUID]string, error) {
	groups, err := r.groups(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[uuid.UUID]string, len(groups))
	for _, g := range groups {
		names[g.Id] = g.Name
	}
	return names, nil
}

// CompleteGroups completes the workspace groups: their names, and their
// ids for names with spaces.
func CompleteGroups(st *app.State) complete.Func {
	return Cached(st, func(*cli.Command) string { return "groups" },
		func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
			groups, err := r.groups(ctx)
			if err != nil {
				return nil, err
			}
			values := make([]complete.Value, 0, len(groups))
			for _, g := range groups {
				description := ""
				if g.Description != nil {
					description = *g.Description
				}
				values = append(values, Named(g.Id, g.Name, description))
			}
			return values, nil
		})
}

// groups lists the workspace groups.
func (r *Resolver) groups(ctx context.Context) ([]api.WorkspacesGroupOutput, error) {
	groups, err := all(ctx, func(ctx context.Context, rng string) (paging.Page[api.WorkspacesGroupOutput], error) {
		res, err := r.c.WorkspacesGroupsGetWithResponse(ctx,
			&api.WorkspacesGroupsGetParams{XBusypeopleWorkspace: r.id, Range: &rng})
		if err != nil {
			return paging.Page[api.WorkspacesGroupOutput]{}, err
		}
		return paging.Page[api.WorkspacesGroupOutput]{
			Items:        paging.Body(res.JSON200, res.JSON206).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	return groups, nil
}
