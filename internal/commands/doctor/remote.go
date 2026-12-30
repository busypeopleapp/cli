package doctor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"

	"busypeople.tech/cli/internal/config"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/session"
)

// maxSkew is the clock difference with a server past which bp warns:
// sessions end and codes expire by the server's clock.
const maxSkew = time.Minute

// server is what bp found of an API.
type server struct {
	reached bool
	version string
	// incompatible is the server's version when it doesn't speak bp's API.
	incompatible *api.VersionError
	// skew is the server's clock minus this computer's.
	skew time.Duration
	// dated tells whether the server sent its time (Date).
	dated bool
	err   error
}

// remote checks the servers of the workspaces signed in to, then their
// sessions: two groups, servers first.
func (d *doctor) remote(ctx context.Context) []output.CheckGroup {
	loc := d.loc
	list, err := session.LoadWorkspaces(d.st.ConfigDir)
	if err != nil {
		return []output.CheckGroup{{Title: loc.Get("Sessions"), Checks: []output.Check{{
			ID: "sessions", Status: output.CheckError, Label: config.WorkspacesFileName, Detail: err.Error(),
		}}}}
	}
	if len(list.List) == 0 {
		c := output.Check{
			ID: "sessions", Status: output.CheckSkipped, Label: loc.Get("Sessions"), Detail: loc.Get("not signed in"),
			Hint: loc.Get("run: bp auth workspace <address>, such as bp auth workspace team.example.com"),
		}
		if d.st.Getenv("BP_TOKEN") != "" {
			c.Detail = loc.Get("none stored: commands use BP_TOKEN")
			c.Hint = ""
		}
		return []output.CheckGroup{{Title: loc.Get("Sessions"), Checks: []output.Check{c}}}
	}
	servers := map[string]*server{}
	var serverChecks []output.Check
	for _, ws := range list.List {
		if servers[ws.APIURL] != nil {
			continue
		}
		s := d.probe(ctx, ws.APIURL)
		servers[ws.APIURL] = s
		serverChecks = append(serverChecks, d.serverCheck(ws.APIURL, s), d.clockCheck(ws.APIURL, s))
	}
	sessionChecks := make([]output.Check, 0, len(list.List))
	for i := range list.List {
		ws := &list.List[i]
		sessionChecks = append(sessionChecks, d.sessionCheck(ctx, ws, servers[ws.APIURL]))
	}
	return []output.CheckGroup{
		{Title: loc.Get("Servers"), Checks: serverChecks},
		{Title: loc.Get("Sessions"), Checks: sessionChecks},
	}
}

// probe asks apiURL its version, and reads its clock, without a session.
func (d *doctor) probe(ctx context.Context, apiURL string) *server {
	s := &server{}
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		strings.TrimSuffix(apiURL, "/")+"/monitoring/version",
		http.NoBody,
	)
	if err != nil {
		s.err = err
		return s
	}
	req.Header.Set(api.HeaderClient, session.ClientName())
	sent := time.Now()
	res, err := d.st.HTTP.Do(req)
	if err != nil {
		s.err = err
		return s
	}
	defer func() { _ = res.Body.Close() }()
	// The server dates its answer between the request and the answer.
	middle := sent.Add(time.Since(sent) / 2)
	if date, dateErr := http.ParseTime(res.Header.Get("Date")); dateErr == nil {
		s.dated, s.skew = true, date.Sub(middle).Round(time.Second)
	}
	var out struct {
		Version string `json:"version"`
	}
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if res.StatusCode != http.StatusOK || json.Unmarshal(data, &out) != nil || out.Version == "" {
		s.err = fmt.Errorf("%s: %s", req.URL, res.Status)
		return s
	}
	s.reached, s.version = true, out.Version
	// pkg/api's own check, as every command makes it.
	if _, err = session.NewClient(ctx, d.st.HTTP, apiURL, "", d.st.DeviceName, nil); err != nil {
		errors.As(err, &s.incompatible)
	}
	return s
}

// serverCheck tells whether apiURL answered, and speaks bp's API.
func (d *doctor) serverCheck(apiURL string, s *server) output.Check {
	loc := d.loc
	c := output.Check{ID: "server." + host(apiURL), Label: host(apiURL), Status: output.CheckOK}
	switch {
	case !s.reached:
		c.Status, c.Detail = output.CheckError, loc.Get("not reached: %s", s.err)
		c.Hint = loc.Get("check the network, a proxy (HTTPS_PROXY) or a VPN; --timeout gives it longer")
	case s.incompatible != nil:
		c.Status = output.CheckError
		c.Detail = loc.Get("BusyPeople %s, which doesn't match this bp (made for %s)", s.version, s.incompatible.Client)
		c.Hint = loc.Get("update the older one")
	default:
		c.Detail = loc.Get("BusyPeople %s", s.version)
	}
	return c
}

// clockCheck compares this computer's clock with the server's.
func (d *doctor) clockCheck(apiURL string, s *server) output.Check {
	loc := d.loc
	c := output.Check{ID: "clock." + host(apiURL), Label: loc.Get("Clock"), Status: output.CheckOK}
	// Date has seconds only: the skew is known to a second, shown to the
	// minute.
	off := s.skew.Abs()
	switch {
	case !s.reached || !s.dated:
		c.Status, c.Detail = output.CheckSkipped, loc.Get("the server didn't tell its time")
	case off > maxSkew && s.skew > 0:
		c.Status = output.CheckWarning
		c.Detail = loc.Get("this computer is %s behind %s", off.Round(time.Minute), host(apiURL))
		c.Hint = loc.Get("set the clock to update itself (NTP)")
	case off > maxSkew:
		c.Status = output.CheckWarning
		c.Detail = loc.Get("this computer is %s ahead of %s", off.Round(time.Minute), host(apiURL))
		c.Hint = loc.Get("set the clock to update itself (NTP)")
	default:
		c.Detail = loc.Get("in time with %s", host(apiURL))
	}
	return c
}

// sessionCheck asks the server of ws about its session, as it is: bp
// doctor refreshes none.
func (d *doctor) sessionCheck(ctx context.Context, ws *session.Workspace, s *server) output.Check {
	loc := d.loc
	c := output.Check{ID: "session." + ws.Host, Label: ws.Host, Status: output.CheckOK}
	signIn := loc.Get("run: bp auth workspace %s", ws.Host)
	if ws.Admin {
		signIn = loc.Get("run: bp auth instance %s", ws.Host)
	}
	token, err := d.st.Tokens().Get(ws.Host)
	switch {
	case errors.Is(err, session.ErrNoToken):
		c.Status, c.Detail, c.Hint = output.CheckError, loc.Get("its token is lost"), signIn
		return c
	case err != nil:
		c.Status, c.Detail = output.CheckError, err.Error()
		return c
	case !ws.Expires.IsZero() && time.Now().After(ws.Expires):
		c.Status, c.Detail, c.Hint = output.CheckError, loc.Get(
			"ended on %s",
			i18n.Day(loc, ws.Expires.Local()),
		), signIn
		return c
	case !s.reached || s.incompatible != nil:
		c.Status, c.Detail = output.CheckSkipped, loc.Get("its server is not usable, see above")
		return c
	}
	client, err := session.NewClient(
		ctx,
		d.st.HTTP,
		ws.APIURL,
		ws.ID,
		d.st.DeviceName,
		func(context.Context) (string, error) {
			return token, nil
		},
	)
	var res *api.SessionsGetResponse
	if err == nil {
		res, err = client.SessionsGetWithResponse(ctx)
	}
	switch {
	case errors.Is(err, api.ErrUnauthorized):
		c.Status, c.Detail, c.Hint = output.CheckError, loc.Get("the session ended"), signIn
	case err != nil:
		c.Status, c.Detail = output.CheckError, err.Error()
	default:
		email := ws.Email
		if res.JSON200 != nil && res.JSON200.User != nil {
			email = string(res.JSON200.User.Email)
		}
		c.Detail = loc.Get("%s, until %s at least", email, i18n.Day(loc, ws.Expires.Local()))
		if ws.Expires.IsZero() {
			c.Detail = email
		}
	}
	return c
}

// host returns the host of an API's URL.
func host(apiURL string) string {
	u, err := url.Parse(apiURL)
	if err != nil || u.Host == "" {
		return apiURL
	}
	return u.Host
}
