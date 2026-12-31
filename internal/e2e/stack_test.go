package e2e_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/session"
)

const (
	apiURL       = "https://api.example.com"
	workspaceURL = "https://team.example.com"

	// password is everybody's: the instance lives as long as the test.
	password = "correct-horse-battery-staple"
	// masterPassword opens a backup of encryption keys.
	masterPassword = "Quiet-Otter-Paints-94-Lanterns"

	// serverImage is the oldest server's release the API go.mod requires
	// works with, v1.19.0, and webImage web's release of the same day, v1.20.0.
	serverImage = "ghcr.io/busypeopleapp/server@sha256:d2a141a3a94cc0285beacc16bc408cfd7f24722d9e5dce1cb7e75481f31c8154"
	webImage    = "ghcr.io/busypeopleapp/web@sha256:4eaff8dd2c571a747f733bb101781919e471c7c10f76f8ce3dae573ad9891f13"

	// startTimeout is how long the stack has to answer once Docker started
	// it.
	startTimeout = 40 * time.Second
	stopTimeout  = time.Minute
	pollEvery    = 200 * time.Millisecond
)

// stack is a BusyPeople instance in Docker, of this test only.
type stack struct {
	project string
	env     []string
	// shared is a folder the browser reads as /shared.
	shared string
	// http reaches the instance by its real addresses (example.com).
	http *http.Client
	// mail and browser are the addresses of the mail catcher and of the
	// browser's debugging port on this machine.
	mail, browser string
	// chrome is the connection to the browser, once openBrowser made it.
	chrome context.Context //nolint:containedctx // chromedp's browser is its context.
}

// startStack starts an instance, with a workspace whose members are the
// given first names. Everything is deleted with the test.
func startStack(t *testing.T, members ...string) *stack {
	t.Helper()
	certs := t.TempDir()
	pool := writeCertificates(t, certs)
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	s := &stack{project: "bp-e2e-" + hex.EncodeToString(key[:4]), shared: t.TempDir()}
	// The browser runs as another user than this test's.
	require.NoError(t, os.Chmod(s.shared, 0o755))
	s.env = append(os.Environ(),
		"BP_E2E_CERTS="+certs,
		"BP_E2E_SHARED="+s.shared,
		"BP_E2E_SETTINGS_KEY="+base64.StdEncoding.EncodeToString(key),
		"BP_E2E_SERVER_IMAGE="+envOr("BP_E2E_SERVER_IMAGE", serverImage),
		"BP_E2E_WEB_IMAGE="+envOr("BP_E2E_WEB_IMAGE", webImage),
	)
	t.Cleanup(func() { s.stop(t) })
	began := time.Now()
	s.compose(t, "up", "--detach", "--quiet-pull")
	s.mail = "http://" + s.port(t, "mailpit", "8025")
	s.browser = "http://" + s.port(t, "browser", "9222")
	s.http = &http.Client{Timeout: time.Minute, Transport: transport(s.port(t, "caddy", "443"), pool)}
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		// It asks the server for its version.
		_, err := session.NewClient(t.Context(), s.http, apiURL, "", "", nil)
		assert.NoError(c, err)
		assert.NoError(c, s.get(t.Context(), workspaceURL+"/.well-known/busypeople.json"))
	}, startTimeout, pollEvery)
	s.setUp(t, members)
	t.Logf("instance ready in %s", time.Since(began).Round(time.Second))
	return s
}

// setUp gives the administrator a password, then makes the workspace, the
// storage of its files and its members, all through the API.
func (s *stack) setUp(t *testing.T, members []string) {
	t.Helper()
	ctx := t.Context()
	anyone := s.client(t, "", "")
	recovered, err := anyone.UsersRecoverPatchWithResponse(ctx, nil, api.UsersRecoverPatchJSONRequestBody{
		Password: password, Token: s.mailedToken(t, "admin@example.com"),
	})
	require.NoError(t, err)
	require.Less(t, recovered.StatusCode(), http.StatusMultipleChoices, string(recovered.Body))
	token, adminID := s.signIn(t, "admin@example.com", "")
	admin := s.client(t, token, "")

	files := api.StoragesLocalPostJSONRequestBody{Name: "files"}
	files.Settings.RootPath = "/files"
	storage, err := admin.StoragesLocalPostWithResponse(ctx, files)
	require.NoError(t, err)
	require.NotNil(t, storage.JSON201, string(storage.Body))
	made, err := admin.WorkspacesPostWithResponse(ctx, api.WorkspacesPostJSONRequestBody{
		Name: "Team", Slug: new("team"), Storage: &storage.JSON201.Id,
	})
	require.NoError(t, err)
	require.NotNil(t, made.JSON201, string(made.Body))
	workspace := *made.JSON201

	joined, err := admin.WorkspacesAdminIdMembersUserIdPutWithResponse(ctx, workspace.Id, adminID,
		api.WorkspacesAdminIdMembersUserIdPutJSONRequestBody{FirstName: new("Admin"), LastName: new("Example")})
	require.NoError(t, err)
	require.Less(t, joined.StatusCode(), http.StatusMultipleChoices, string(joined.Body))
	promoted, err := admin.WorkspacesAdminIdAdminsUserIdPutWithResponse(ctx, workspace.Id, adminID)
	require.NoError(t, err)
	require.Less(t, promoted.StatusCode(), http.StatusMultipleChoices, string(promoted.Body))
	token, _ = s.signIn(t, "admin@example.com", workspace.Id.String())
	inWorkspace := s.client(t, token, workspace.Id.String())
	for _, name := range members {
		added, addErr := inWorkspace.WorkspacesMembersPostWithResponse(
			ctx,
			nil,
			api.WorkspacesMembersPostJSONRequestBody{
				Email: types.Email(address(name)), FirstName: name, LastName: "Example",
			},
		)
		require.NoError(t, addErr)
		require.Less(t, added.StatusCode(), http.StatusMultipleChoices, string(added.Body))
	}
	for _, name := range members {
		activated, activateErr := anyone.UsersActivatePatchWithResponse(ctx, nil, api.UsersActivatePatchJSONRequestBody{
			Password: password, Token: s.mailedToken(t, address(name)),
		})
		require.NoError(t, activateErr)
		require.Less(t, activated.StatusCode(), http.StatusMultipleChoices, string(activated.Body))
	}
}

// signIn returns the token of a new session, and its user.
func (s *stack) signIn(t *testing.T, email, workspace string) (string, uuid.UUID) {
	t.Helper()
	res, err := s.client(t, "", workspace).SessionsPostWithResponse(t.Context(), nil, api.SessionsPostJSONRequestBody{
		Email: new(types.Email(email)), Password: new(password),
	})
	require.NoError(t, err)
	out := res.JSON201
	if out == nil {
		out = res.JSON200
	}
	require.NotNil(t, out, string(res.Body))
	require.NotNil(t, out.Session, string(res.Body))
	return out.Session.Token, out.User.Id
}

func (s *stack) client(t *testing.T, token, workspace string) *api.ClientWithResponses {
	t.Helper()
	var give func(context.Context) (string, error)
	if token != "" {
		give = func(context.Context) (string, error) { return token, nil }
	}
	c, err := session.NewClient(t.Context(), s.http, apiURL, workspace, "", give)
	require.NoError(t, err)
	return c
}

var tokenInMail = regexp.MustCompile(`https://[a-z.-]*example\.com/[a-z0-9-]+/([A-Za-z0-9_-]{40,})`)

// mailedToken waits for the mail sent to address, and returns the token of
// its link.
func (s *stack) mailedToken(t *testing.T, address string) string {
	t.Helper()
	var token string
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		var found struct {
			Messages []struct{ ID string } `json:"messages"`
		}
		s.mailJSON(t, "/api/v1/search?query=to:"+address, &found)
		if !assert.NotEmpty(c, found.Messages, "no mail for %s", address) {
			return
		}
		var mail struct{ Text string }
		s.mailJSON(t, "/api/v1/message/"+found.Messages[0].ID, &mail)
		m := tokenInMail.FindStringSubmatch(mail.Text)
		if assert.NotNil(c, m, "no link in the mail for %s: %s", address, mail.Text) {
			token = m[1]
		}
	}, startTimeout, pollEvery)
	return token
}

func (s *stack) mailJSON(t *testing.T, path string, out any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.mail+path, http.NoBody)
	require.NoError(t, err)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return // Not started yet.
	}
	defer func() { _ = res.Body.Close() }()
	_ = json.NewDecoder(res.Body).Decode(out)
}

// get fails unless link answers.
func (s *stack) get(ctx context.Context, link string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return err //nolint:wrapcheck // Shown as it is.
	}
	res, err := s.http.Do(req)
	if err != nil {
		return err //nolint:wrapcheck // Shown as it is.
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", link, res.Status)
	}
	return nil
}

// port returns the address on this machine of a port of a service.
func (s *stack) port(t *testing.T, service, port string) string {
	t.Helper()
	return strings.TrimSpace(s.compose(t, "port", service, port))
}

// compose runs docker compose on the stack, and returns its stdout.
func (s *stack) compose(t *testing.T, args ...string) string {
	t.Helper()
	out, errOut, err := s.tryCompose(t.Context(), args...)
	require.NoError(t, err, errOut)
	return out
}

func (s *stack) tryCompose(ctx context.Context, args ...string) (string, string, error) {
	args = append([]string{"compose", "-p", s.project, "-f", filepath.Join("testdata", "compose.yaml")}, args...)
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Env = s.env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err //nolint:wrapcheck // stderr says it.
}

// stop deletes the stack, its network and its data; the logs of a failed
// test are shown first.
func (s *stack) stop(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), stopTimeout)
	defer cancel()
	if t.Failed() {
		logs, _, _ := s.tryCompose(ctx, "logs", "--no-color", "--tail", "40", "init", "server", "caddy")
		t.Log(logs)
	}
	if _, errOut, err := s.tryCompose(ctx, "down", "--volumes", "--timeout", "1"); err != nil {
		t.Errorf("failed to delete the stack %s: %v\n%s", s.project, err, errOut)
	}
}

// address is the email address of the member name.
func address(name string) string { return strings.ToLower(name) + "@example.com" }

func envOr(name, value string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return value
}

// transport sends every request to the stack's front server, whatever its
// host is: example.com is never looked up. bp's live socket keeps only the
// TLS configuration of a transport, so it can't be tested here.
func transport(front string, pool *x509.CertPool) *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if !strings.HasSuffix(addr, "example.com:443") {
				return nil, fmt.Errorf("the tests don't reach %s", addr)
			}
			return (&net.Dialer{}).DialContext(ctx, network, front)
		},
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}
}

// writeCertificates writes into dir a certificate authority of this test
// (ca.crt) and the certificate of its servers (tls.crt, tls.key), and
// returns the pool that trusts it.
func writeCertificates(t *testing.T, dir string) *x509.CertPool {
	t.Helper()
	now := time.Now()
	ca := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "bp end-to-end tests"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, caKey.Public(), caKey)
	require.NoError(t, err)
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "example.com"},
		NotBefore: ca.NotBefore, NotAfter: ca.NotAfter,
		DNSNames:    []string{"example.com", "*.example.com", "mailpit"},
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca, leafKey.Public(), caKey)
	require.NoError(t, err)
	keyDER, err := x509.MarshalPKCS8PrivateKey(leafKey)
	require.NoError(t, err)
	for name, block := range map[string]*pem.Block{
		"ca.crt":  {Type: "CERTIFICATE", Bytes: caDER},
		"tls.crt": {Type: "CERTIFICATE", Bytes: leafDER},
		"tls.key": {Type: "PRIVATE KEY", Bytes: keyDER},
	} {
		// The containers read them as other users.
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(block), 0o644))
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}))
	return pool
}
