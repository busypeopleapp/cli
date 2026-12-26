package testhelpers

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/gorilla/websocket"

	"busypeople.tech/cli/internal/session"
)

// Instance is a fake BusyPeople instance whose app domain is example.com
// and API api.example.com: its web hosts answer the discovery document and
// /app/authorized, its API the version, the workspaces by slug and the
// session routes. Every host reaches it through Transport.
type Instance struct {
	// Version is the server's version, that of the pkg/api bp is built
	// with (api.Version) by default.
	Version string
	// Workspaces are the workspaces by slug: their id and name.
	Workspaces map[string]Workspace
	// Email is the user who signs in.
	Email string
	// InstanceAdmin tells whether the user administers the instance.
	InstanceAdmin bool
	// NoPassword is an account without a password: it signs in with a
	// provider.
	NoPassword bool
	srv        *httptest.Server
	routes     *http.ServeMux
	public     *http.ServeMux
	mu         sync.Mutex
	skew       time.Duration
	codes      map[string]grant
	sessions   map[string]*fakeSession
	next       int
	// Authorized counts the browsers sent to /app/authorized.
	authorized int
	// realtime serves the realtime sockets; none when nil.
	realtime func(c *websocket.Conn)
}

// Workspace is a workspace of an Instance.
type Workspace struct {
	ID   string
	Name string
}

// NewInstance starts an Instance with the workspace team (Team), stopped
// at the end of the test.
func NewInstance(t *testing.T) *Instance {
	t.Helper()
	in := &Instance{
		Version:    api.Version,
		Workspaces: map[string]Workspace{"team": {ID: TeamID, Name: "Team"}},
		Email:      "ada@example.com",
		codes:      map[string]grant{},
		sessions:   map[string]*fakeSession{},
		routes:     http.NewServeMux(),
		public:     http.NewServeMux(),
	}
	in.srv = httptest.NewServer(http.HandlerFunc(in.serve))
	t.Cleanup(in.srv.Close)
	return in
}

// ticket opens the realtime sockets.
const ticket = "T1"

// password is the sign-in method of the fake sessions, and a field of the
// fake answers.
const password = "password"

// UserID is the id of the user of the fake sessions (Email).
const UserID = "0199a000-0000-7000-8000-0000000000aa"

// TeamID is the id of the workspace team of NewInstance.
const TeamID = "0199a000-0000-7000-8000-000000000001"

// Transport reaches the Instance whatever the host, except the loopback
// addresses (127.0.0.1), reached as they are: bp's sign-in server.
func (in *Instance) Transport() http.RoundTripper {
	direct := in.srv.Client().Transport
	return roundTripper(func(req *http.Request) (*http.Response, error) {
		if host, _, _ := net.SplitHostPort(req.URL.Host); host == "127.0.0.1" {
			return direct.RoundTrip(req)
		}
		req = req.Clone(req.Context())
		req.Host = req.URL.Host
		req.URL.Scheme = "http"
		req.URL.Host = in.srv.Listener.Addr().String()
		return direct.RoundTrip(req)
	})
}

// SetClockSkew sets how far the instance's clock (its Date headers) is
// ahead of the test's, safely while it serves.
func (in *Instance) SetClockSkew(skew time.Duration) {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.skew = skew
}

// Handle adds a route to the API, such as "GET /projects", answered by h
// for the requests of an open session (401 otherwise). h runs while the
// Instance is locked: it must not call the Instance's methods.
func (in *Instance) Handle(pattern string, h http.HandlerFunc) {
	in.routes.HandleFunc(pattern, h)
}

// HandlePublic is Handle for a public route, answered without a session too.
func (in *Instance) HandlePublic(pattern string, h http.HandlerFunc) {
	in.public.HandleFunc(pattern, h)
}

// Browser is a browser where the user signs in to the Instance: it opens
// /app/authorize as the web app would, then follows the redirect to bp's
// loopback server.
func (in *Instance) Browser() func(link string) error {
	client := &http.Client{Transport: in.Transport()}
	return func(link string) error {
		u, err := url.Parse(link)
		if err != nil {
			return fmt.Errorf("testhelpers: %w", err)
		}
		q := u.Query()
		if u.Path != "/app/authorize" || q.Get("code_challenge_method") != "S256" {
			return fmt.Errorf("testhelpers: not a sign-in link: %s", link)
		}
		code := in.Grant(u.Host, q.Get("code_challenge"))
		// The browser goes on while bp waits.
		go func() {
			callback := q.Get("redirect_uri") + "?" + url.Values{"code": {code}, keyState: {q.Get("state")}}.Encode()
			req, reqErr := http.NewRequestWithContext(context.Background(), http.MethodGet, callback, http.NoBody)
			if reqErr != nil {
				return
			}
			if res, getErr := client.Do(req); getErr == nil {
				_ = res.Body.Close()
			}
		}()
		return nil
	}
}

// Grant returns a one-time code for a sign-in on host with challenge, as
// POST /sessions/app does; an empty challenge takes any verifier (out of
// band, where the test types the code before bp makes its challenge).
func (in *Instance) Grant(host, challenge string) string {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.next++
	code := fmt.Sprintf("CODE%d", in.next)
	in.codes[code] = grant{host: host, challenge: challenge}
	return code
}

// Authorized returns how many browsers reached /app/authorized.
func (in *Instance) Authorized() int {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.authorized
}

// EndSessions ends every session, as when they expire or the user signs
// out elsewhere.
func (in *Instance) EndSessions() {
	in.mu.Lock()
	defer in.mu.Unlock()
	clear(in.sessions)
}

// Sessions returns the tokens of the sessions still open.
func (in *Instance) Sessions() []string {
	in.mu.Lock()
	defer in.mu.Unlock()
	tokens := make([]string, 0, len(in.sessions))
	for token := range in.sessions {
		tokens = append(tokens, token)
	}
	return tokens
}

type grant struct {
	host      string
	challenge string
}

type fakeSession struct {
	id        string
	workspace string
	expires   time.Time
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func (in *Instance) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/realtime" {
		in.serveRealtime(w, r) // Not locked: it lasts as long as the socket.
		return
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.skew != 0 {
		w.Header().Set("Date", time.Now().Add(in.skew).UTC().Format(http.TimeFormat))
	}
	host, _, _ := strings.Cut(r.Host, ":")
	apiURL := "http://api.example.com"
	if in.realtime != nil {
		apiURL = in.srv.URL // The socket doesn't go through Transport.
	}
	api := host == "api.example.com" || in.realtime != nil && host == "127.0.0.1"
	switch {
	case !api && r.URL.Path == "/.well-known/busypeople.json":
		writeJSON(w, http.StatusOK, map[string]string{
			"api_url": apiURL, "app_domain": "example.com", keyVersion: in.Version,
		})
	case !api && r.URL.Path == "/app/authorized":
		in.authorized++
		w.WriteHeader(http.StatusOK)
	case api && r.Method == http.MethodGet && r.URL.Path == "/monitoring/version":
		writeJSON(w, http.StatusOK, map[string]string{keyVersion: in.Version})
	case api && r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/workspaces/by_slug/"):
		in.workspaceBySlug(w, strings.TrimPrefix(r.URL.Path, "/workspaces/by_slug/"))
	case api && r.URL.Path == "/sessions":
		in.sessionsRoute(w, r)
	case api && r.Method == http.MethodGet && r.URL.Path == "/sessions/refresh":
		in.refresh(w, r)
	case api && handled(in.public, r):
		in.public.ServeHTTP(w, r)
	case api && handled(in.routes, r):
		if _, _, ok := in.session(r); !ok {
			writeError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		in.routes.ServeHTTP(w, r)
	default:
		writeError(w, http.StatusNotFound, "NotFound")
	}
}

func (in *Instance) serveRealtime(w http.ResponseWriter, r *http.Request) {
	in.mu.Lock()
	serve := in.realtime
	in.mu.Unlock()
	if serve == nil || r.URL.Query().Get("ticket") != ticket {
		writeError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = c.Close() }()
	serve(c)
}

// handled tells whether a route of routes answers r.
func handled(routes *http.ServeMux, r *http.Request) bool {
	_, pattern := routes.Handler(r)
	return pattern != ""
}

func (in *Instance) workspaceBySlug(w http.ResponseWriter, slug string) {
	ws, ok := in.Workspaces[slug]
	if !ok {
		writeError(w, http.StatusNotFound, "NotFound")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": ws.ID, keyName: ws.Name, "slug": slug, "url": "https://" + slug + ".example.com",
		"description": "", keyState: "active", "managed": false,
		"sign_in": map[string]any{password: true, "providers": []any{}, "connections": []any{}},
	})
}

func (in *Instance) sessionsRoute(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		in.signIn(w, r)
	case http.MethodGet:
		token, s, ok := in.session(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		writeJSON(w, http.StatusOK, in.sessionOutput(token, s))
	case http.MethodDelete:
		if token, _, ok := in.session(r); ok {
			delete(in.sessions, token)
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed")
	}
}

func (in *Instance) signIn(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code         string `json:"code"`
		CodeVerifier string `json:"code_verifier"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "BadRequest")
		return
	}
	g, ok := in.codes[body.Code]
	delete(in.codes, body.Code)
	sum := sha256.Sum256([]byte(body.CodeVerifier))
	if !ok || (g.challenge != "" && base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge) {
		writeError(w, http.StatusUnauthorized, "BadAuthentication")
		return
	}
	workspace := r.Header.Get("X-Busypeople-Workspace")
	slug, _, _ := strings.Cut(g.host, ".")
	if ws, isWorkspace := in.Workspaces[slug]; isWorkspace != (workspace != "") || (isWorkspace && ws.ID != workspace) {
		writeError(w, http.StatusUnauthorized, "BadAuthentication")
		return
	}
	if r.Header.Get("X-Busypeople-Client") == "" {
		writeError(w, http.StatusBadRequest, "BadRequest")
		return
	}
	in.next++
	token := fmt.Sprintf("token-%d", in.next)
	s := &fakeSession{
		id:        fmt.Sprintf("0199a000-0000-7000-8000-%012d", in.next),
		workspace: workspace,
		expires:   time.Now().Add(31 * 24 * time.Hour).UTC().Truncate(time.Second),
	}
	in.sessions[token] = s
	writeJSON(w, http.StatusCreated, in.sessionOutput(token, s))
}

func (in *Instance) refresh(w http.ResponseWriter, r *http.Request) {
	token, s, ok := in.session(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	delete(in.sessions, token)
	in.next++
	token = fmt.Sprintf("token-%d", in.next)
	s.expires = s.expires.Add(time.Hour)
	in.sessions[token] = s
	writeJSON(w, http.StatusOK, in.sessionOutput(token, s))
}

func (in *Instance) session(r *http.Request) (string, *fakeSession, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return "", nil, false
	}
	s, ok := in.sessions[token]
	if !ok || s.workspace != r.Header.Get("X-Busypeople-Workspace") {
		return "", nil, false
	}
	return token, s, true
}

func (in *Instance) sessionOutput(token string, s *fakeSession) map[string]any {
	var workspace any
	if s.workspace != "" {
		workspace = s.workspace
	}
	return map[string]any{
		"session": map[string]any{
			"id": s.id, "token": token, "expire": s.expires, "workspace": workspace,
			"method": password, "method_name": nil, keyName: nil,
			"authenticated_at": s.expires.Add(-31 * 24 * time.Hour), "mfa": false, "restricted": nil,
		},
		"user": map[string]any{
			"id": UserID, keyEmail: in.Email, "instance_admin": in.InstanceAdmin,
			"active": true, password: !in.NoPassword, "time_zone": nil, "locale": "en",
		},
		"mfa":    nil,
		"device": nil,
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, kind string) {
	writeJSON(w, status, map[string]string{"type": kind, keyMessage: kind})
}

// Keyring is an in-memory keychain; Broken makes it refuse every write,
// as a system without a working keychain does.
type Keyring struct {
	Broken  bool
	mu      sync.Mutex
	secrets map[string]string
}

// ErrBrokenKeyring is what a Broken Keyring answers.
var ErrBrokenKeyring = errors.New("testhelpers: no keychain")

// Get returns a secret; without it, session.ErrNoToken, as the OS keychain,
// or ErrBrokenKeyring when Broken.
func (k *Keyring) Get(service, account string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	secret, ok := k.secrets[service+"/"+account]
	switch {
	case ok:
		return secret, nil
	case k.Broken:
		return "", ErrBrokenKeyring
	default:
		return "", session.ErrNoToken
	}
}

// Set keeps a secret.
func (k *Keyring) Set(service, account, secret string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.Broken {
		return ErrBrokenKeyring
	}
	if k.secrets == nil {
		k.secrets = map[string]string{}
	}
	k.secrets[service+"/"+account] = secret
	return nil
}

// Delete forgets a secret.
func (k *Keyring) Delete(service, account string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.secrets, service+"/"+account)
	return nil
}

// Secret returns the secret of account in service, and whether there is
// one.
func (k *Keyring) Secret(service, account string) (string, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	secret, ok := k.secrets[service+"/"+account]
	return secret, ok
}
