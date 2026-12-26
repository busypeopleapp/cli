package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/session"
)

// RefreshAfter is the age of a session's last refresh past which a
// command refreshes it first: a session used once a month stays open.
const RefreshAfter = 24 * time.Hour

// Tokens returns the store of the session tokens.
func (st *State) Tokens() session.Tokens {
	return session.Tokens{Dir: st.ConfigDir, Keyring: st.Keyring}
}

// FindWorkspace returns the workspaces signed in to, and the one ref
// names (its address, alias, host, id or slug): ref, else --workspace
// (BP_WORKSPACE), else the current workspace.
func (st *State) FindWorkspace(ref string) (*session.Workspaces, *session.Workspace, error) {
	loc := st.Locale
	list, err := session.LoadWorkspaces(st.ConfigDir)
	if err != nil {
		return nil, nil, err
	}
	if ref == "" {
		ref = st.Workspace
	}
	ws, err := list.Find(ref)
	switch {
	case err == nil:
		return list, ws, nil
	case errors.Is(err, session.ErrAmbiguousWorkspace):
		return nil, nil, UsageError{Err: loc.Errorf("%s is signed in to on several instances: give its address", ref)}
	case ref == "":
		return nil, nil, exitcode.New(
			exitcode.Unauthenticated,
			loc.Errorf("not signed in: run bp auth workspace <address>, such as bp auth workspace team.example.com"),
		)
	default:
		return nil, nil, exitcode.New(exitcode.NotFound, loc.Errorf("no workspace %s: see bp auth list", ref))
	}
}

// Session returns the workspace ref names (see FindWorkspace) and a
// client of its API with the session's token. BP_TOKEN, when set, is the
// token, and the workspace needs not be signed in to: ref (or
// BP_WORKSPACE) is then its address. Otherwise the stored token is used,
// refreshed first when its last refresh is older than RefreshAfter.
func (st *State) Session(ctx context.Context, ref string) (*session.Workspace, *api.ClientWithResponses, error) {
	if token := st.Getenv("BP_TOKEN"); token != "" {
		return st.tokenSession(ctx, ref, token)
	}
	list, ws, err := st.FindWorkspace(ref)
	if err != nil {
		return nil, nil, err
	}
	return st.open(ctx, list, ws)
}

// Anonymous returns the workspace of --workspace (BP_WORKSPACE), else the
// current one, else the admin host signed in to, and a client of its API that
// sends no token: for the public routes, which an expired or lost session must
// not close. Without any sign-in, it fails as FindWorkspace does, and nothing
// is asked of any server; with BP_TOKEN, the workspace needs not be signed in
// to, as for Session.
func (st *State) Anonymous(ctx context.Context) (*session.Workspace, *api.ClientWithResponses, error) {
	_, ws, err := st.FindWorkspace("")
	switch {
	case err == nil:
	case st.Workspace == "":
		var errAdmin error
		if _, ws, errAdmin = st.FindAdmin(); errAdmin != nil {
			return nil, nil, err
		}
	case ExitCode(err) == exitcode.NotFound && st.Getenv("BP_TOKEN") != "":
		addr, d, errDiscover := st.Discover(ctx, st.Workspace)
		if errDiscover != nil {
			return nil, nil, errDiscover
		}
		ws = &session.Workspace{Host: addr.Host, URL: addr.Origin, APIURL: d.APIURL, AppDomain: d.AppDomain}
	default:
		return nil, nil, err
	}
	c, err := session.NewClient(ctx, st.HTTP, ws.APIURL, "", st.DeviceName, nil)
	if err != nil {
		return nil, nil, st.APIError(ws, err)
	}
	return ws, c, nil
}

// AdminSession is Session on the admin host of an instance: the one
// --workspace (BP_WORKSPACE) names, else the admin session of the current
// workspace's instance, else the only admin session signed in to.
func (st *State) AdminSession(ctx context.Context) (*session.Workspace, *api.ClientWithResponses, error) {
	loc := st.Locale
	notAdmin := func(ws *session.Workspace) error {
		return UsageError{Err: loc.Errorf(
			"%s is a workspace, not an instance's administration: sign in to it with bp auth instance %s",
			ws.Host, ws.Host,
		)}
	}
	if st.Getenv("BP_TOKEN") != "" || st.Workspace != "" {
		ws, c, err := st.Session(ctx, "")
		if err == nil && !ws.Admin {
			return nil, nil, notAdmin(ws)
		}
		return ws, c, err
	}
	list, ws, err := st.FindAdmin()
	if err != nil {
		return nil, nil, err
	}
	return st.open(ctx, list, ws)
}

// FindAdmin returns the admin host AdminSession uses without --workspace
// and BP_TOKEN, reading workspaces.toml only: the admin session of the
// current workspace's instance, else the only admin session.
func (st *State) FindAdmin() (*session.Workspaces, *session.Workspace, error) {
	loc := st.Locale
	list, err := session.LoadWorkspaces(st.ConfigDir)
	if err != nil {
		return nil, nil, err
	}
	var admins []*session.Workspace
	for i := range list.List {
		if list.List[i].Admin {
			admins = append(admins, &list.List[i])
		}
	}
	if current, errFind := list.Find(""); errFind == nil {
		if current.Admin {
			return list, current, nil
		}
		for _, ws := range admins {
			if ws.APIURL == current.APIURL {
				return list, ws, nil
			}
		}
	}
	switch len(admins) {
	case 1:
		return list, admins[0], nil
	case 0:
		return nil, nil, exitcode.New(exitcode.Unauthenticated, loc.Errorf(
			"not signed in to an instance's administration: run bp auth instance <address>, such as bp auth instance example.com",
		))
	default:
		return nil, nil, UsageError{Err: loc.Errorf(
			"signed in to the administration of several instances: give the admin host with --workspace",
		)}
	}
}

// Refresh extends the session of ws, whose client is c, and keeps its new
// token and end: c sends the new token from now on. list is saved.
func (st *State) Refresh(
	ctx context.Context,
	list *session.Workspaces,
	ws *session.Workspace,
	c *api.ClientWithResponses,
) (string, error) {
	token, expires, err := session.Refresh(ctx, c)
	if err != nil {
		return "", err
	}
	if _, err = st.Tokens().Set(ws.Host, token); err != nil {
		return "", err
	}
	ws.Expires, ws.Refreshed = expires, time.Now().UTC().Truncate(time.Second)
	if err = list.Save(st.ConfigDir); err != nil {
		return "", err
	}
	return token, nil
}

// Discover reads an address the user gave, and what its host says of its
// instance.
func (st *State) Discover(ctx context.Context, raw string) (session.Address, session.Discovery, error) {
	loc := st.Locale
	addr, err := session.ParseAddress(raw)
	if err != nil {
		return session.Address{}, session.Discovery{}, UsageError{
			Err: loc.Errorf("%q is not an address, such as team.example.com", raw),
		}
	}
	d, err := session.Discover(ctx, st.HTTP, addr)
	if errors.Is(err, session.ErrNotBusyPeople) {
		return session.Address{}, session.Discovery{}, loc.Errorf("%s is not a BusyPeople address", addr.Host)
	}
	if err != nil {
		return session.Address{}, session.Discovery{}, err
	}
	return addr, d, nil
}

// Locate returns what addr is on its instance: a workspace (its id, slug
// and name filled), or the admin host (Admin). Nothing is signed in.
func (st *State) Locate(ctx context.Context, addr session.Address, d session.Discovery) (*session.Workspace, error) {
	loc := st.Locale
	ws := &session.Workspace{Host: addr.Host, URL: addr.Origin, APIURL: d.APIURL, AppDomain: d.AppDomain}
	if addr.Hostname == d.AdminHostname() {
		ws.Admin = true
		return ws, nil
	}
	slug, ok := d.Slug(addr.Hostname)
	if !ok {
		return nil, UsageError{
			Err: loc.Errorf("%s is not a workspace's address: give one such as team.%s", addr.Host, d.AppDomain),
		}
	}
	ws.Slug = slug
	c, err := session.NewClient(ctx, st.HTTP, d.APIURL, "", st.DeviceName, nil)
	if err != nil {
		return nil, st.APIError(ws, err)
	}
	res, err := c.WorkspacesBySlugSlugGetWithResponse(ctx, slug)
	if err == nil && res.JSON200 != nil {
		ws.ID, ws.Name = res.JSON200.Id.String(), res.JSON200.Name
		return ws, nil
	}
	if err == nil || errors.Is(err, api.ErrNotFound) {
		return nil, exitcode.New(exitcode.NotFound, loc.Errorf("there is no workspace at %s", addr.Host))
	}
	return nil, st.APIError(ws, err)
}

// APIError gives err, from the API of ws, its exit code and a message
// that says what to do.
func (st *State) APIError(ws *session.Workspace, err error) error {
	loc := st.Locale
	var versionErr *api.VersionError
	var apiErr *api.APIError
	switch {
	case errors.As(err, &versionErr):
		return exitcode.New(exitcode.ServerTooOld, loc.Errorf(
			"%s runs BusyPeople %s, which doesn't match this bp (made for %s): update the older one",
			ws.APIURL, versionErr.Server, versionErr.Client,
		))
	case errors.Is(err, api.ErrUnauthorized):
		return st.SignInAgain(ws)
	case errors.As(err, &apiErr):
		// The client's own message leaves the details out, and they often say
		// what is wrong.
		if len(apiErr.Details) > 0 {
			err = fmt.Errorf("%w: %s", err, strings.Join(apiErr.Details, "; "))
		}
		return exitcode.New(exitcode.ForStatus(apiErr.Status), err)
	default:
		return err
	}
}

// SignInAgain is the error of a session that ended or was lost. With
// BP_TOKEN, it is that token that was refused.
func (st *State) SignInAgain(ws *session.Workspace) error {
	if st.Getenv("BP_TOKEN") != "" {
		return exitcode.New(exitcode.Unauthenticated, st.Locale.Errorf(
			"the session of BP_TOKEN ended or isn't one of %s", ws.Host,
		))
	}
	command := "workspace"
	if ws.Admin {
		command = "instance"
	}
	return exitcode.New(exitcode.Unauthenticated, st.Locale.Errorf(
		"the session of %[1]s ended: sign in again with bp auth %[2]s %[1]s", ws.Host, command,
	))
}

// tokenSession is the session of BP_TOKEN: on a workspace signed in to,
// or found from its address.
func (st *State) tokenSession(
	ctx context.Context,
	ref, token string,
) (*session.Workspace, *api.ClientWithResponses, error) {
	if ref == "" {
		ref = st.Workspace
	}
	list, err := session.LoadWorkspaces(st.ConfigDir)
	if err != nil {
		return nil, nil, err
	}
	ws, err := list.Find(ref)
	if err != nil {
		if ref == "" {
			return nil, nil, UsageError{Err: st.Locale.Errorf(
				"BP_TOKEN needs the workspace's address too: set BP_WORKSPACE, or give --workspace",
			)}
		}
		addr, d, discoverErr := st.Discover(ctx, ref)
		if discoverErr != nil {
			return nil, nil, discoverErr
		}
		if ws, err = st.Locate(ctx, addr, d); err != nil {
			return nil, nil, err
		}
	}
	c, err := session.NewClient(
		ctx,
		st.HTTP,
		ws.APIURL,
		ws.ID,
		st.DeviceName,
		func(context.Context) (string, error) { return token, nil },
	)
	if err != nil {
		return nil, nil, st.APIError(ws, err)
	}
	return ws, c, nil
}

// open returns a client of the stored session of ws, one of list,
// refreshed first when its last refresh is older than RefreshAfter.
func (st *State) open(
	ctx context.Context,
	list *session.Workspaces,
	ws *session.Workspace,
) (*session.Workspace, *api.ClientWithResponses, error) {
	token, err := st.Tokens().Get(ws.Host)
	if errors.Is(err, session.ErrNoToken) {
		return nil, nil, st.SignInAgain(ws)
	}
	if err != nil {
		return nil, nil, err
	}
	now := time.Now()
	if !ws.Expires.IsZero() && now.After(ws.Expires) {
		return nil, nil, st.SignInAgain(ws)
	}
	c, err := session.NewClient(
		ctx,
		st.HTTP,
		ws.APIURL,
		ws.ID,
		st.DeviceName,
		func(context.Context) (string, error) { return token, nil },
	)
	if err != nil {
		return nil, nil, st.APIError(ws, err)
	}
	if now.Sub(ws.Refreshed) < RefreshAfter {
		return ws, c, nil
	}
	// c reads token at each request: it sends the refreshed one. A refresh
	// that fails otherwise than on the session leaves it for the next
	// command, since the session is still open.
	refreshed, err := st.Refresh(ctx, list, ws, c)
	switch {
	case err == nil:
		token = refreshed
	case errors.Is(err, api.ErrUnauthorized):
		return nil, nil, st.SignInAgain(ws)
	}
	return ws, c, nil
}
