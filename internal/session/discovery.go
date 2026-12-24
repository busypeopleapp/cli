package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// DiscoveryPath is where every host of the web app (a workspace, the
// admin host, the app domain) says where its API is.
const DiscoveryPath = "/.well-known/busypeople.json"

// Errors of ParseAddress and Discover.
var (
	// ErrInvalidAddress is an address that is not a web URL or a host.
	ErrInvalidAddress = errors.New("invalid address")
	// ErrNotBusyPeople is a host that doesn't say where its API is.
	ErrNotBusyPeople = errors.New("not a BusyPeople address")
)

// Address is a host of the web app, as the user gave it.
type Address struct {
	// Origin is its scheme, host and port: https://team.example.com.
	Origin string
	// Host is its host and port, lowercase: team.example.com.
	Host string
	// Hostname is its host without the port.
	Hostname string
}

// Discovery is what a host of the web app says about its instance.
type Discovery struct {
	// APIURL is the API's origin: https://api.example.com.
	APIURL string `json:"api_url"`
	// AppDomain is the domain whose subdomains are the workspaces.
	AppDomain string `json:"app_domain"`
	// Version is the web app's version, when it says it.
	Version string `json:"version,omitempty"`
}

// ParseAddress reads a web app address: a URL (https://team.example.com,
// its path ignored) or a bare host (team.example.com), which is https.
func ParseAddress(raw string) (Address, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return Address{}, ErrInvalidAddress
	}
	host := strings.ToLower(u.Host)
	return Address{Origin: u.Scheme + "://" + host, Host: host, Hostname: strings.ToLower(u.Hostname())}, nil
}

// Discover reads the discovery document of addr's host.
func Discover(ctx context.Context, client *http.Client, addr Address) (Discovery, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr.Origin+DiscoveryPath, http.NoBody)
	if err != nil {
		return Discovery{}, fmt.Errorf("failed to ask %s: %w", addr.Host, err)
	}
	res, err := client.Do(req)
	if err != nil {
		return Discovery{}, fmt.Errorf("failed to reach %s: %w", addr.Host, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return Discovery{}, ErrNotBusyPeople
	}
	var d Discovery
	if err = json.NewDecoder(io.LimitReader(res.Body, maxDiscovery)).Decode(&d); err != nil {
		return Discovery{}, ErrNotBusyPeople
	}
	if !originShape.MatchString(d.APIURL) || !domainShape.MatchString(d.AppDomain) {
		return Discovery{}, ErrNotBusyPeople
	}
	d.APIURL = strings.TrimSuffix(d.APIURL, "/")
	d.AppDomain = strings.ToLower(d.AppDomain)
	return d, nil
}

// AdminHostname is the instance's admin host.
func (d Discovery) AdminHostname() string {
	return "admin." + d.AppDomain
}

// Slug returns the workspace of hostname: its first label when hostname
// is a subdomain of the app domain, other than the admin host.
func (d Discovery) Slug(hostname string) (string, bool) {
	slug, ok := strings.CutSuffix(hostname, "."+d.AppDomain)
	if !ok || slug == "" || strings.Contains(slug, ".") || hostname == d.AdminHostname() {
		return "", false
	}
	return slug, true
}

// maxDiscovery is the most of a discovery document read.
const maxDiscovery = 64 << 10

// The shapes the web app checks too (packages/lib/src/domains/discovery.ts).
var (
	originShape = regexp.MustCompile(`^https?://[A-Za-z0-9.-]+(:\d+)?/?$`)
	domainShape = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)
)
