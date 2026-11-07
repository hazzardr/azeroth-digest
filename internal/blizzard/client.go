// Package blizzard is a client for the Battle.net Game Data API, scoped to WoW: Forever.
package blizzard

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

const tokenURL = "https://oauth.battle.net/token" //nolint:gosec // public OAuth endpoint, not a credential

// Region is a Battle.net API region. China is not supported: it uses a separate host and developer account.
type Region string

const (
	RegionUS Region = "us"
	RegionEU Region = "eu"
	RegionKR Region = "kr"
	RegionTW Region = "tw"
)

// ParseRegion validates a region string.
func ParseRegion(s string) (Region, error) {
	switch r := Region(s); r {
	case RegionUS, RegionEU, RegionKR, RegionTW:
		return r, nil
	default:
		return "", fmt.Errorf("unsupported region %q", s)
	}
}

// BaseURL is the regional API host.
func (r Region) BaseURL() string { return "https://" + string(r) + ".api.blizzard.com" }

// DynamicNamespace holds realm-like data: rulesets and auctions.
func (r Region) DynamicNamespace() string { return "dynamic-forever-" + string(r) }

// StaticNamespace holds game data: items, professions, recipes.
func (r Region) StaticNamespace() string { return "static-forever-" + string(r) }

// ClassicStaticNamespace is Classic Era's game data. Forever's static namespace is missing many items (about 40%
// of those listed at launch); Classic Era has them, with the same IDs.
func (r Region) ClassicStaticNamespace() string { return "static-classic1x-" + string(r) }

// ProfileNamespace holds characters and guilds.
func (r Region) ProfileNamespace() string { return "profile-forever-" + string(r) }

// ErrNotModified is returned when a conditional request (If-Modified-Since) gets 304: the document hasn't been
// republished since the given time.
var ErrNotModified = errors.New("blizzard api: not modified")

// StatusError is returned for any non-200 response other than 304.
// The API answers 404 for an existing namespace with nothing at the path, and 403 for an unknown namespace.
type StatusError struct {
	StatusCode int
	URL        string
	Body       string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("blizzard api: %s returned %d: %s", e.URL, e.StatusCode, e.Body)
}

// Client calls the Game Data API for one region with an app (client credentials) token.
type Client struct {
	region  Region
	baseURL string
	http    *http.Client
}

// NewClient builds a client that fetches and refreshes app tokens automatically.
func NewClient(ctx context.Context, region Region, clientID, clientSecret string) *Client {
	cfg := clientcredentials.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		TokenURL:     tokenURL,
		AuthStyle:    oauth2.AuthStyleInHeader,
	}
	// Full AH snapshots are several MB; leave generous headroom.
	base := &http.Client{Timeout: 2 * time.Minute}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, base)
	return NewClientWithHTTP(region, region.BaseURL(), cfg.Client(ctx))
}

// NewClientWithHTTP builds a client around an existing HTTP client, which must already add authorization.
// Mainly for tests.
func NewClientWithHTTP(region Region, baseURL string, httpClient *http.Client) *Client {
	return &Client{region: region, baseURL: baseURL, http: httpClient}
}

// Region returns the client's region.
func (c *Client) Region() Region { return c.region }

// get fetches path in namespace, decodes the body into v, and returns the response's Last-Modified time
// (zero if absent). If ifModifiedSince is non-zero the request is conditional, and ErrNotModified means the
// document is unchanged since then (Blizzard answers 304 with an empty body).
func (c *Client) get(ctx context.Context, path, namespace string, ifModifiedSince time.Time, v any) (time.Time, error) {
	u, err := url.Parse(c.baseURL + path)
	if err != nil {
		return time.Time{}, fmt.Errorf("build url: %w", err)
	}
	q := u.Query()
	q.Set("namespace", namespace)
	q.Set("locale", "en_US")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return time.Time{}, fmt.Errorf("build request: %w", err)
	}
	if !ifModifiedSince.IsZero() {
		// Blizzard accepts the standard two-digit-day format even though it sends one-digit days itself.
		req.Header.Set("If-Modified-Since", ifModifiedSince.UTC().Format(http.TimeFormat))
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return time.Time{}, fmt.Errorf("GET %s: %w", u.Path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return time.Time{}, ErrNotModified
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return time.Time{}, &StatusError{StatusCode: resp.StatusCode, URL: u.Path, Body: string(body)}
	}
	if err := json.UnmarshalRead(resp.Body, v); err != nil {
		return time.Time{}, fmt.Errorf("decode %s: %w", u.Path, err)
	}
	return parseLastModified(resp.Header.Get("Last-Modified")), nil
}

// Blizzard sends single-digit days ("Thu, 5 Nov 2026 21:17:20 GMT"), which http.ParseTime rejects because
// http.TimeFormat requires "05". The "2" layout accepts one or two digits.
const lastModifiedLayout = "Mon, 2 Jan 2006 15:04:05 GMT"

// parseLastModified returns the zero time if s is empty or unparseable.
func parseLastModified(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(lastModifiedLayout, s); err == nil {
		return t
	}
	t, _ := http.ParseTime(s)
	return t
}
