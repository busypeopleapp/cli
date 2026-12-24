package admin

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

const (
	// purgeDays is how many days a deleted workspace is kept by default.
	purgeDays = 30
)

// purgeSettings are the keys of the setting of how many days a deleted
// workspace is kept: the servers name its category twice, unlike their
// documentation.
var purgeSettings = []string{"workspaces.workspaces.purge_days", "workspaces.purge_days"}

type (
	workspace = api.WorkspacesWorkspaceOutput
	plan      = api.PlansPlanOutput
	storage   = api.StoragesStorageOutput
)

// person is a user of the instance a reference names.
type person struct {
	ID    uuid.UUID `json:"id"`
	Email string    `json:"email"`
}

// workspaces reads the workspaces query asks for.
func (o *opened) workspaces(
	ctx context.Context, query api.WorkspacesGetParams, opts paging.Options,
) ([]workspace, error) {
	return collect(ctx, opts, func(ctx context.Context, rng string) (paging.Page[workspace], error) {
		p := query
		p.Range = &rng
		res, err := o.c.WorkspacesGetWithResponse(ctx, &p)
		if err != nil {
			return paging.Page[workspace]{}, o.failed(err)
		}
		return paging.Page[workspace]{
			Items:        paging.Body(res.JSON200, res.JSON206).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	})
}

// workspace is the workspace ref names: its slug, its id, or a name only
// one has. deleted looks among the deleted ones only, or those in use
// only; nil among both.
func (o *opened) workspace(ctx context.Context, ref string, deleted *bool) (*workspace, error) {
	loc := o.st.Locale
	notFound := loc.Errorf("no workspace %s in %s: see bp adm ws ls", ref, o.ws.Host)
	if deref(deleted) {
		notFound = loc.Errorf("no deleted workspace %s in %s: see bp adm ws ls --deleted", ref, o.ws.Host)
	}
	if id, err := uuid.Parse(ref); err == nil {
		return o.workspaceByID(ctx, id, deleted, notFound)
	}
	keys := []struct {
		query api.WorkspacesGetParams
		name  func(w workspace) string
	}{
		{api.WorkspacesGetParams{Slug: &ref, Deleted: deleted}, func(w workspace) string { return w.Slug }},
		{api.WorkspacesGetParams{Name: &ref, Deleted: deleted}, func(w workspace) string { return w.Name }},
	}
	for _, k := range keys {
		list, err := o.workspaces(ctx, k.query, everything())
		if err != nil {
			return nil, err
		}
		w, err := refs.Pick(loc, ref, list,
			func(w workspace) (uuid.UUID, []string) { return w.Id, []string{k.name(w)} }, notFound)
		if err == nil || !errors.Is(err, notFound) {
			return w, err //nolint:wrapcheck // Several of them: a usage error, as is.
		}
	}
	return nil, exitcode.New(exitcode.NotFound, notFound)
}

// workspaceByID is the workspace of id. The server gives those in use
// alone; the deleted ones are only listed.
func (o *opened) workspaceByID(ctx context.Context, id uuid.UUID, deleted *bool, notFound error) (*workspace, error) {
	if !deref(deleted) {
		res, err := o.c.WorkspacesIdGetWithResponse(ctx, id)
		if err == nil {
			return res.JSON200, nil
		}
		if !errors.Is(err, api.ErrNotFound) {
			return nil, o.failed(err)
		}
		if deleted != nil {
			return nil, exitcode.New(exitcode.NotFound, notFound)
		}
	}
	list, err := o.workspaces(ctx, api.WorkspacesGetParams{Deleted: new(true)}, everything())
	if err != nil {
		return nil, err
	}
	return refs.Pick(o.st.Locale, id.String(), list, //nolint:wrapcheck // Not found, as is.
		func(w workspace) (uuid.UUID, []string) { return w.Id, nil }, notFound)
}

// withLocale is w with its language, which the server gives in its list
// alone, not with a workspace read by its id; w as is when it is deleted,
// or when the server gives none.
func (o *opened) withLocale(ctx context.Context, w workspace) (workspace, error) {
	if w.Locale != nil || w.DeletedAt != nil {
		return w, nil
	}
	list, err := o.workspaces(ctx, api.WorkspacesGetParams{Slug: &w.Slug, Deleted: new(false)}, everything())
	if err != nil {
		return w, err
	}
	for _, listed := range list {
		if listed.Id == w.Id {
			w.Locale = listed.Locale
		}
	}
	return w, nil
}

// users reads the users query asks for.
func (o *opened) users(
	ctx context.Context, query api.UsersGetParams, opts paging.Options,
) ([]user, error) {
	return collect(ctx, opts, func(ctx context.Context, rng string) (paging.Page[user], error) {
		p := query
		p.Range = &rng
		res, err := o.c.UsersGetWithResponse(ctx, &p)
		if err != nil {
			return paging.Page[user]{}, o.failed(err)
		}
		return paging.Page[user]{
			Items:        paging.Body(res.JSON200, res.JSON206).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	})
}

// user is the user ref names: their email, their id, or me.
func (o *opened) user(ctx context.Context, ref string) (*person, error) {
	notFound := o.st.Locale.Errorf("no user %s in %s: give their email or their id", ref, o.ws.Host)
	if ref == refs.Me {
		return o.me(ctx)
	}
	if id, err := uuid.Parse(ref); err == nil {
		res, errGet := o.c.UsersUserIdGetWithResponse(ctx, id, &api.UsersUserIdGetParams{})
		if errors.Is(errGet, api.ErrNotFound) {
			return nil, exitcode.New(exitcode.NotFound, notFound)
		}
		if errGet != nil {
			return nil, o.failed(errGet)
		}
		return &person{res.JSON200.Id, string(res.JSON200.Email)}, nil
	}
	if !strings.Contains(ref, "@") {
		return nil, exitcode.New(exitcode.NotFound, notFound)
	}
	list, err := o.users(ctx, api.UsersGetParams{Email: &ref}, everything())
	if err != nil {
		return nil, err
	}
	u, err := refs.Pick(o.st.Locale, ref, list,
		func(u user) (uuid.UUID, []string) { return u.Id, []string{string(u.Email)} }, notFound)
	if err != nil {
		return nil, err //nolint:wrapcheck // Not found, as is.
	}
	return &person{u.Id, string(u.Email)}, nil
}

// me is the user of the session. BP_TOKEN alone doesn't say whose it is:
// the server does.
func (o *opened) me(ctx context.Context) (*person, error) {
	if id, err := uuid.Parse(o.ws.UserID); err == nil {
		return &person{id, o.ws.Email}, nil
	}
	res, err := o.c.SessionsGetWithResponse(ctx)
	if err != nil {
		return nil, o.failed(err)
	}
	if res.JSON200 == nil || res.JSON200.User == nil {
		return nil, o.st.SignInAgain(o.ws)
	}
	return &person{res.JSON200.User.Id, string(res.JSON200.User.Email)}, nil
}

// plans are all the plans, by name.
func (o *opened) plans(ctx context.Context) ([]plan, error) {
	return o.findPlans(ctx, "", everything())
}

// findPlans reads the plans whose name has search in it, by name.
func (o *opened) findPlans(ctx context.Context, search string, opts paging.Options) ([]plan, error) {
	query := api.PlansGetParams{Order: new(api.PlansGetParamsOrderName)}
	if search != "" {
		query.Name = &search
	}
	return collect(ctx, opts, func(ctx context.Context, rng string) (paging.Page[plan], error) {
		p := query
		p.Range = &rng
		res, err := o.c.PlansGetWithResponse(ctx, &p)
		if err != nil {
			return paging.Page[plan]{}, o.failed(err)
		}
		return paging.Page[plan]{
			Items:        paging.Body(res.JSON200, res.JSON206).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	})
}

// plan is the plan ref names: its name or its id.
func (o *opened) plan(ctx context.Context, ref string) (*plan, error) {
	list, err := o.plans(ctx)
	if err != nil {
		return nil, err
	}
	return refs.Pick(o.st.Locale, ref, list, //nolint:wrapcheck // Not found, as is.
		func(p plan) (uuid.UUID, []string) { return p.Id, []string{p.Name} },
		o.st.Locale.Errorf("no plan %s in %s: see bp adm plans ls", ref, o.ws.Host))
}

// storage is the storage ref names: its name or its id.
func (o *opened) storage(ctx context.Context, ref string) (*storage, error) {
	list, err := o.storages(ctx)
	if err != nil {
		return nil, err
	}
	return refs.Pick(o.st.Locale, ref, list, //nolint:wrapcheck // Not found, as is.
		func(s storage) (uuid.UUID, []string) { return s.Id, []string{s.Name} },
		o.st.Locale.Errorf("no storage %s in %s: see bp adm storages ls", ref, o.ws.Host))
}

// purgeDays is how many days the instance keeps a deleted workspace: the
// server's default when the setting can't be read.
func (o *opened) purgeDays(ctx context.Context) int {
	for _, key := range purgeSettings {
		res, err := o.c.SettingsKeyGetWithResponse(ctx, key, &api.SettingsKeyGetParams{})
		if err != nil || res.JSON200 == nil {
			continue
		}
		if days, errDays := strconv.Atoi(res.JSON200.Value); errDays == nil && days > 0 {
			return days
		}
	}
	return purgeDays
}

// completeWorkspaces completes the slugs of the workspaces in use, or of
// the deleted ones.
func completeWorkspaces(st *app.State, deleted bool) complete.Func {
	return cached(st, func(*cli.Command) string { return "admin workspaces " + strconv.FormatBool(deleted) },
		func(ctx context.Context, o *opened, _ *cli.Command) ([]complete.Value, error) {
			list, err := o.workspaces(ctx, api.WorkspacesGetParams{Deleted: &deleted},
				paging.Options{Limit: refs.MaxValues})
			values := make([]complete.Value, len(list))
			for i, w := range list {
				values[i] = complete.Value{Value: w.Slug, Description: w.Name}
			}
			return values, err
		})
}

// completeUsers completes the emails of the users of the instance.
func completeUsers(st *app.State) complete.Func {
	return cached(st, func(*cli.Command) string { return "admin users" },
		func(ctx context.Context, o *opened, _ *cli.Command) ([]complete.Value, error) {
			return o.userValues(ctx, nil)
		})
}

// completeMembers completes the emails of the members of the workspace
// given first.
func completeMembers(st *app.State) complete.Func {
	return cached(st, func(cmd *cli.Command) string { return "admin members " + cmd.Args().First() },
		func(ctx context.Context, o *opened, cmd *cli.Command) ([]complete.Value, error) {
			w, err := o.workspace(ctx, cmd.Args().First(), new(false))
			if err != nil {
				return nil, err
			}
			return o.userValues(ctx, &w.Id)
		})
}

// completeWorkspacesOf completes the slugs of the workspaces of the user
// given first.
func completeWorkspacesOf(st *app.State) complete.Func {
	return cached(st, func(cmd *cli.Command) string { return "admin workspaces of " + cmd.Args().First() },
		func(ctx context.Context, o *opened, cmd *cli.Command) ([]complete.Value, error) {
			p, err := o.user(ctx, cmd.Args().First())
			if err != nil {
				return nil, err
			}
			list, err := o.workspacesOf(ctx, *p)
			values := make([]complete.Value, len(list))
			for i, m := range list {
				values[i] = complete.Value{Value: m.Slug, Description: m.Name}
			}
			return values, err
		})
}

func (o *opened) userValues(ctx context.Context, in *uuid.UUID) ([]complete.Value, error) {
	list, err := o.users(ctx, api.UsersGetParams{Workspace: in, Order: new(api.UsersGetParamsOrderEmail)},
		paging.Options{Limit: refs.MaxValues})
	values := make([]complete.Value, len(list))
	for i, u := range list {
		values[i] = complete.Value{Value: string(u.Email)}
	}
	return values, err
}

// named is f for a form, which would show the description of a value
// before its name: only what tells the name of an id stays.
func named(f complete.Func) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		values, err := f(ctx, cmd)
		list := make([]complete.Value, len(values))
		for i, v := range values {
			list[i] = v
			if _, errID := uuid.Parse(v.Value); errID != nil {
				list[i].Description = ""
			}
		}
		return list, err
	}
}

// completePlans completes the names of the plans.
func completePlans(st *app.State) complete.Func {
	return cached(st, func(*cli.Command) string { return "admin plans" },
		func(ctx context.Context, o *opened, _ *cli.Command) ([]complete.Value, error) {
			list, err := o.plans(ctx)
			values := make([]complete.Value, len(list))
			for i, p := range list {
				values[i] = refs.Named(p.Id, p.Name, deref(p.Description))
			}
			return values, err
		})
}
