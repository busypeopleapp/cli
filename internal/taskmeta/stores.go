package taskmeta

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
)

// groupStore is the statuses and labels of a project group.
type groupStore struct {
	c  *api.ClientWithResponses
	ws uuid.UUID
	id uuid.UUID
}

func (g *groupStore) Statuses(ctx context.Context) ([]api.StatusesrestTaskStatusOutput, error) {
	res, err := g.c.ProjectGroupsIdTaskStatusesGetWithResponse(
		ctx, g.id, &api.ProjectGroupsIdTaskStatusesGetParams{XBusypeopleWorkspace: g.ws},
	)
	if err != nil {
		return nil, err
	}
	return res.JSON200.List, nil
}

func (g *groupStore) CreateStatus(
	ctx context.Context, body api.StatusesrestStatusBody,
) (*api.StatusesrestTaskStatusOutput, error) {
	res, err := g.c.ProjectGroupsIdTaskStatusesPostWithResponse(
		ctx, g.id, &api.ProjectGroupsIdTaskStatusesPostParams{XBusypeopleWorkspace: g.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON201, nil
}

func (g *groupStore) UpdateStatus(
	ctx context.Context, id uuid.UUID, body api.StatusesrestStatusPatchBody,
) (*api.StatusesrestTaskStatusOutput, error) {
	res, err := g.c.ProjectGroupsIdTaskStatusesStatusIdPatchWithResponse(
		ctx, g.id, id, &api.ProjectGroupsIdTaskStatusesStatusIdPatchParams{XBusypeopleWorkspace: g.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON200, nil
}

func (g *groupStore) DeleteStatus(ctx context.Context, id uuid.UUID) error {
	return noContent(g.c.ProjectGroupsIdTaskStatusesStatusIdDeleteWithResponse(
		ctx, g.id, id, &api.ProjectGroupsIdTaskStatusesStatusIdDeleteParams{XBusypeopleWorkspace: g.ws},
	))
}

func (g *groupStore) Labels(ctx context.Context) ([]api.LabelsrestLabelCategoryOutput, error) {
	res, err := g.c.ProjectGroupsIdLabelsGetWithResponse(
		ctx, g.id, &api.ProjectGroupsIdLabelsGetParams{XBusypeopleWorkspace: g.ws},
	)
	if err != nil {
		return nil, err
	}
	return res.JSON200.List, nil
}

func (g *groupStore) CreateLabel(
	ctx context.Context, body api.LabelsrestCategoryBody,
) (*api.LabelsrestLabelCategoryOutput, error) {
	res, err := g.c.ProjectGroupsIdLabelsPostWithResponse(
		ctx, g.id, &api.ProjectGroupsIdLabelsPostParams{XBusypeopleWorkspace: g.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON201, nil
}

func (g *groupStore) UpdateLabel(
	ctx context.Context, id uuid.UUID, body api.LabelsrestCategoryPatchBody,
) (*api.LabelsrestLabelCategoryOutput, error) {
	res, err := g.c.ProjectGroupsIdLabelsCategoryIdPatchWithResponse(
		ctx, g.id, id, &api.ProjectGroupsIdLabelsCategoryIdPatchParams{XBusypeopleWorkspace: g.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON200, nil
}

func (g *groupStore) DeleteLabel(ctx context.Context, id uuid.UUID) error {
	return noContent(g.c.ProjectGroupsIdLabelsCategoryIdDeleteWithResponse(
		ctx, g.id, id, &api.ProjectGroupsIdLabelsCategoryIdDeleteParams{XBusypeopleWorkspace: g.ws},
	))
}

func (g *groupStore) CreateValue(
	ctx context.Context, category uuid.UUID, body api.LabelsrestValueBody,
) (*api.LabelsrestLabelValueOutput, error) {
	res, err := g.c.ProjectGroupsIdLabelsCategoryIdValuesPostWithResponse(
		ctx, g.id, category, &api.ProjectGroupsIdLabelsCategoryIdValuesPostParams{XBusypeopleWorkspace: g.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON201, nil
}

func (g *groupStore) UpdateValue(
	ctx context.Context, category, id uuid.UUID, body api.LabelsrestValuePatchBody,
) (*api.LabelsrestLabelValueOutput, error) {
	res, err := g.c.ProjectGroupsIdLabelsCategoryIdValuesValueIdPatchWithResponse(
		ctx, g.id, category, id,
		&api.ProjectGroupsIdLabelsCategoryIdValuesValueIdPatchParams{XBusypeopleWorkspace: g.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON200, nil
}

func (g *groupStore) DeleteValue(ctx context.Context, category, id uuid.UUID) error {
	return noContent(g.c.ProjectGroupsIdLabelsCategoryIdValuesValueIdDeleteWithResponse(
		ctx, g.id, category, id,
		&api.ProjectGroupsIdLabelsCategoryIdValuesValueIdDeleteParams{XBusypeopleWorkspace: g.ws},
	))
}

// projectStore is the statuses and labels of a project.
type projectStore struct {
	c  *api.ClientWithResponses
	ws uuid.UUID
	id uuid.UUID
}

func (p *projectStore) Statuses(ctx context.Context) ([]api.StatusesrestTaskStatusOutput, error) {
	res, err := p.c.ProjectsIdTaskStatusesGetWithResponse(
		ctx, p.id, &api.ProjectsIdTaskStatusesGetParams{XBusypeopleWorkspace: p.ws},
	)
	if err != nil {
		return nil, err
	}
	return res.JSON200.List, nil
}

func (p *projectStore) CreateStatus(
	ctx context.Context, body api.StatusesrestStatusBody,
) (*api.StatusesrestTaskStatusOutput, error) {
	res, err := p.c.ProjectsIdTaskStatusesPostWithResponse(
		ctx, p.id, &api.ProjectsIdTaskStatusesPostParams{XBusypeopleWorkspace: p.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON201, nil
}

func (p *projectStore) UpdateStatus(
	ctx context.Context, id uuid.UUID, body api.StatusesrestStatusPatchBody,
) (*api.StatusesrestTaskStatusOutput, error) {
	res, err := p.c.ProjectsIdTaskStatusesStatusIdPatchWithResponse(
		ctx, p.id, id, &api.ProjectsIdTaskStatusesStatusIdPatchParams{XBusypeopleWorkspace: p.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON200, nil
}

func (p *projectStore) DeleteStatus(ctx context.Context, id uuid.UUID) error {
	return noContent(p.c.ProjectsIdTaskStatusesStatusIdDeleteWithResponse(
		ctx, p.id, id, &api.ProjectsIdTaskStatusesStatusIdDeleteParams{XBusypeopleWorkspace: p.ws},
	))
}

func (p *projectStore) Labels(ctx context.Context) ([]api.LabelsrestLabelCategoryOutput, error) {
	res, err := p.c.ProjectsIdLabelsGetWithResponse(
		ctx,
		p.id,
		&api.ProjectsIdLabelsGetParams{XBusypeopleWorkspace: p.ws},
	)
	if err != nil {
		return nil, err
	}
	return res.JSON200.List, nil
}

func (p *projectStore) CreateLabel(
	ctx context.Context, body api.LabelsrestCategoryBody,
) (*api.LabelsrestLabelCategoryOutput, error) {
	res, err := p.c.ProjectsIdLabelsPostWithResponse(
		ctx, p.id, &api.ProjectsIdLabelsPostParams{XBusypeopleWorkspace: p.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON201, nil
}

func (p *projectStore) UpdateLabel(
	ctx context.Context, id uuid.UUID, body api.LabelsrestCategoryPatchBody,
) (*api.LabelsrestLabelCategoryOutput, error) {
	res, err := p.c.ProjectsIdLabelsCategoryIdPatchWithResponse(
		ctx, p.id, id, &api.ProjectsIdLabelsCategoryIdPatchParams{XBusypeopleWorkspace: p.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON200, nil
}

func (p *projectStore) DeleteLabel(ctx context.Context, id uuid.UUID) error {
	return noContent(p.c.ProjectsIdLabelsCategoryIdDeleteWithResponse(
		ctx, p.id, id, &api.ProjectsIdLabelsCategoryIdDeleteParams{XBusypeopleWorkspace: p.ws},
	))
}

func (p *projectStore) CreateValue(
	ctx context.Context, category uuid.UUID, body api.LabelsrestValueBody,
) (*api.LabelsrestLabelValueOutput, error) {
	res, err := p.c.ProjectsIdLabelsCategoryIdValuesPostWithResponse(
		ctx, p.id, category, &api.ProjectsIdLabelsCategoryIdValuesPostParams{XBusypeopleWorkspace: p.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON201, nil
}

func (p *projectStore) UpdateValue(
	ctx context.Context, category, id uuid.UUID, body api.LabelsrestValuePatchBody,
) (*api.LabelsrestLabelValueOutput, error) {
	res, err := p.c.ProjectsIdLabelsCategoryIdValuesValueIdPatchWithResponse(
		ctx,
		p.id,
		category,
		id,
		&api.ProjectsIdLabelsCategoryIdValuesValueIdPatchParams{XBusypeopleWorkspace: p.ws},
		body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON200, nil
}

func (p *projectStore) DeleteValue(ctx context.Context, category, id uuid.UUID) error {
	return noContent(p.c.ProjectsIdLabelsCategoryIdValuesValueIdDeleteWithResponse(
		ctx, p.id, category, id, &api.ProjectsIdLabelsCategoryIdValuesValueIdDeleteParams{XBusypeopleWorkspace: p.ws},
	))
}

// pageStore is the page label categories of the workspace.
type pageStore struct {
	c  *api.ClientWithResponses
	ws uuid.UUID
}

func (p *pageStore) Labels(ctx context.Context) ([]api.LabelsrestLabelCategoryOutput, error) {
	res, err := p.c.DocumentsLabelsGetWithResponse(ctx, &api.DocumentsLabelsGetParams{XBusypeopleWorkspace: p.ws})
	if err != nil {
		return nil, err
	}
	return res.JSON200.List, nil
}

func (p *pageStore) CreateLabel(
	ctx context.Context, body api.LabelsrestCategoryBody,
) (*api.LabelsrestLabelCategoryOutput, error) {
	res, err := p.c.DocumentsLabelsPostWithResponse(
		ctx,
		&api.DocumentsLabelsPostParams{XBusypeopleWorkspace: p.ws},
		body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON201, nil
}

func (p *pageStore) UpdateLabel(
	ctx context.Context, id uuid.UUID, body api.LabelsrestCategoryPatchBody,
) (*api.LabelsrestLabelCategoryOutput, error) {
	res, err := p.c.DocumentsLabelsCategoryIdPatchWithResponse(
		ctx, id, &api.DocumentsLabelsCategoryIdPatchParams{XBusypeopleWorkspace: p.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON200, nil
}

func (p *pageStore) DeleteLabel(ctx context.Context, id uuid.UUID) error {
	return noContent(p.c.DocumentsLabelsCategoryIdDeleteWithResponse(
		ctx, id, &api.DocumentsLabelsCategoryIdDeleteParams{XBusypeopleWorkspace: p.ws},
	))
}

func (p *pageStore) CreateValue(
	ctx context.Context, category uuid.UUID, body api.LabelsrestValueBody,
) (*api.LabelsrestLabelValueOutput, error) {
	res, err := p.c.DocumentsLabelsCategoryIdValuesPostWithResponse(
		ctx, category, &api.DocumentsLabelsCategoryIdValuesPostParams{XBusypeopleWorkspace: p.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON201, nil
}

func (p *pageStore) UpdateValue(
	ctx context.Context, category, id uuid.UUID, body api.LabelsrestValuePatchBody,
) (*api.LabelsrestLabelValueOutput, error) {
	res, err := p.c.DocumentsLabelsCategoryIdValuesValueIdPatchWithResponse(
		ctx, category, id, &api.DocumentsLabelsCategoryIdValuesValueIdPatchParams{XBusypeopleWorkspace: p.ws}, body,
	)
	if err != nil {
		return nil, err
	}
	return res.JSON200, nil
}

func (p *pageStore) DeleteValue(ctx context.Context, category, id uuid.UUID) error {
	return noContent(p.c.DocumentsLabelsCategoryIdValuesValueIdDeleteWithResponse(
		ctx, category, id, &api.DocumentsLabelsCategoryIdValuesValueIdDeleteParams{XBusypeopleWorkspace: p.ws},
	))
}
