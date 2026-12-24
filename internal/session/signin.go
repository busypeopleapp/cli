package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"busypeople.tech/server/pkg/api"
)

// OutOfBand is the redirect_uri of a sign-in whose user types the code
// the web page shows, instead of the page handing it to bp.
const OutOfBand = "urn:ietf:wg:oauth:2.0:oob"

// ErrNoSession is a sign-in the server answered without a session.
var ErrNoSession = errors.New("the server opened no session")

// SignIn signs in through the browser, as the desktop and mobile apps do:
// the web app's /app/authorize page, where the user signs in by any
// method, hands a one-time code to bp, which trades it with its PKCE
// verifier for a long session (POST /sessions with code and
// code_verifier).
type SignIn struct {
	// Origin is the web app's host where the user signs in: the
	// workspace's, or the admin host.
	Origin string
	// API is a client of the instance, without token, with the workspace
	// when there is one.
	API *api.ClientWithResponses
	// NoBrowser signs in out of band: the user opens the link on any
	// device and types the code the page shows.
	NoBrowser bool
	// OpenURL opens a link in the browser; nil opens none.
	OpenURL func(link string) error
	// Show tells the user the link to open, and whether the browser
	// opened it.
	Show func(link string, opened bool) error
	// ReadCode asks the user for the code the page shows (NoBrowser).
	ReadCode func(ctx context.Context) (string, error)
	// WrongCode is told that the server refused the code typed, in Run: it
	// is then asked for again, unless WrongCode returns an error. The link
	// still works. nil gives up.
	WrongCode func() error

	// intent is what the code is for; empty for a sign-in.
	intent string
}

// Result is the session a sign-in opened.
type Result struct {
	Token         string
	Expires       time.Time
	UserID        string
	Email         string
	InstanceAdmin bool
}

// Run signs in. Without NoBrowser, it waits for the browser on a loopback
// server (http://127.0.0.1:<port>/callback) until ctx ends.
func (s SignIn) Run(ctx context.Context) (Result, error) {
	code, verifier, err := s.authorize(ctx)
	if err != nil {
		return Result{}, err
	}
	trade := func() (*api.SessionsPostResponse, error) {
		return s.API.SessionsPostWithResponse(ctx, nil, api.SessionsPostJSONRequestBody{
			Code:         &code,
			CodeVerifier: &verifier,
		})
	}
	res, err := trade()
	for s.NoBrowser && s.WrongCode != nil && errors.Is(err, api.ErrUnauthorized) {
		if err = s.WrongCode(); err != nil {
			return Result{}, err
		}
		if code, err = s.ReadCode(ctx); err != nil {
			return Result{}, err
		}
		res, err = trade()
	}
	if err != nil {
		return Result{}, fmt.Errorf("failed to open the session: %w", err)
	}
	out := res.JSON201
	if out == nil {
		out = res.JSON200
	}
	if out == nil || out.Session == nil || out.User == nil {
		return Result{}, ErrNoSession
	}
	return Result{
		Token:         out.Session.Token,
		Expires:       out.Session.Expire,
		UserID:        out.User.Id.String(),
		Email:         string(out.User.Email),
		InstanceAdmin: out.User.InstanceAdmin,
	}, nil
}

// Confirm confirms in the browser that it is the user, by any method they
// have there: the session of API, which has a token, then counts as a
// recent sign-in for the rest of the five minutes since (POST
// /sessions/reauth).
func (s SignIn) Confirm(ctx context.Context) error {
	s.intent = string(api.SessionsPostAppInputIntentReauth)
	code, verifier, err := s.authorize(ctx)
	if err != nil {
		return err
	}
	if _, err = s.API.SessionsReauthPostWithResponse(ctx, api.SessionsReauthPostJSONRequestBody{
		Code:         &code,
		CodeVerifier: &verifier,
	}); err != nil {
		return fmt.Errorf("failed to confirm it is the user: %w", err)
	}
	return nil
}

// authorize gets a one-time code from the web app's page, and returns it
// with the verifier it is traded with.
func (s SignIn) authorize(ctx context.Context) (string, string, error) {
	verifier, err := randomString(verifierBytes)
	if err != nil {
		return "", "", err
	}
	state, err := randomString(stateBytes)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	var code string
	if s.NoBrowser {
		if err = s.Show(s.authorizeURL(challenge, OutOfBand, state), false); err != nil {
			return "", "", err
		}
		code, err = s.ReadCode(ctx)
	} else {
		code, err = s.loopback(ctx, challenge, state)
	}
	return code, verifier, err
}

// loopback opens the sign-in page with a loopback server as redirect_uri,
// and returns the code the browser brings back to it. The browser then
// goes to the web app's /app/authorized page, which tells the user to go
// back to the terminal.
func (s SignIn) loopback(ctx context.Context, challenge, state string) (string, error) {
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("failed to listen for the browser: %w", err)
	}
	codes := make(chan string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 || q.Get("code") == "" {
			http.Error(w, "This is not the sign-in bp is waiting for.", http.StatusBadRequest)
			return
		}
		select {
		case codes <- q.Get("code"):
		default:
		}
		http.Redirect(w, r, s.Origin+"/app/authorized", http.StatusFound)
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: loopbackTimeout}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		// Lets the browser get its redirect before the server stops.
		stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), loopbackTimeout)
		defer cancel()
		_ = srv.Shutdown(stop)
	}()

	link := s.authorizeURL(challenge, "http://"+ln.Addr().String()+"/callback", state)
	opened := s.OpenURL != nil && s.OpenURL(link) == nil
	if err = s.Show(link, opened); err != nil {
		return "", err
	}
	select {
	case code := <-codes:
		return code, nil
	case <-ctx.Done():
		return "", fmt.Errorf("stopped waiting for the browser: %w", context.Cause(ctx))
	}
}

// authorizeURL is the web app's sign-in page for bp.
func (s SignIn) authorizeURL(challenge, redirect, state string) string {
	q := url.Values{}
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("redirect_uri", redirect)
	q.Set("state", state)
	if s.intent != "" {
		q.Set("intent", s.intent)
	}
	return s.Origin + "/app/authorize?" + q.Encode()
}

// randomString returns n random bytes in unpadded base64url.
func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to draw random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

const (
	// verifierBytes makes a 43-character PKCE verifier, the shortest
	// RFC 7636 allows, and the length the server expects.
	verifierBytes = 32
	// stateBytes is the length of the state bp checks the browser brings
	// back.
	stateBytes = 16
	// loopbackTimeout bounds the loopback server's reads and its stop.
	loopbackTimeout = 5 * time.Second
)
