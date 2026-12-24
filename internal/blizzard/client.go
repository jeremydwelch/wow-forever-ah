// Package blizzard is a minimal client for Blizzard's Game Data API as used by
// WoW Forever: OAuth client-credentials tokens, namespaced GETs, gzip,
// conditional requests and retry with backoff.
package blizzard

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultTokenURL = "https://oauth.battle.net/token"
	// Refresh the token this long before it actually expires.
	tokenSlack  = 5 * time.Minute
	maxAttempts = 4
)

// Client is safe for concurrent use.
type Client struct {
	region       string
	apiBase      string
	tokenURL     string
	clientID     string
	clientSecret string
	locale       string
	http         *http.Client
	now          func() time.Time
	backoff      func(attempt int) time.Duration

	mu     sync.Mutex
	token  string
	expiry time.Time
}

// Option customizes a Client.
type Option func(*Client)

// WithAPIBase overrides the API host (e.g. for tests).
func WithAPIBase(u string) Option { return func(c *Client) { c.apiBase = strings.TrimRight(u, "/") } }

// WithTokenURL overrides the OAuth token endpoint (e.g. for tests).
func WithTokenURL(u string) Option { return func(c *Client) { c.tokenURL = u } }

// WithHTTPClient sets the underlying HTTP client.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http = h } }

// New returns a client for region "us" or "eu".
func New(region, clientID, clientSecret string, opts ...Option) (*Client, error) {
	if region != "us" && region != "eu" {
		return nil, fmt.Errorf("unsupported region %q", region)
	}
	if clientID == "" || clientSecret == "" {
		return nil, fmt.Errorf("client ID and secret are required")
	}
	c := &Client{
		region:       region,
		apiBase:      "https://" + region + ".api.blizzard.com",
		tokenURL:     defaultTokenURL,
		clientID:     clientID,
		clientSecret: clientSecret,
		locale:       "en_US",
		http:         &http.Client{Timeout: 90 * time.Second},
		now:          time.Now,
		backoff:      defaultBackoff,
	}
	for _, o := range opts {
		o(c)
	}
	return c, nil
}

// Region returns "us" or "eu".
func (c *Client) Region() string { return c.region }

// DynamicNamespace is where Forever auction data lives.
func (c *Client) DynamicNamespace() string { return "dynamic-forever-" + c.region }

// StaticNamespace is the namespace for Forever item and recipe data. About half
// of the AH's gear is missing from it: see StaticClassicNamespace.
func (c *Client) StaticNamespace() string { return "static-forever-" + c.region }

// Response is a completed HTTP exchange. Non-2xx statuses are returned as
// responses, not errors, so callers can record them.
type Response struct {
	URL          string
	Status       int
	Body         []byte // decompressed
	WireBytes    int    // bytes received before decompression
	LastModified time.Time
	Header       http.Header
	Duration     time.Duration
}

// OK reports whether the status is 200.
func (r *Response) OK() bool { return r.Status == http.StatusOK }

// Snippet returns the start of the body, for error messages.
func (r *Response) Snippet() string { return snippet(r.Body) }

// Get fetches path (e.g. "/data/wow/ruleset/index") in namespace. A non-zero
// ifModifiedSince sends a conditional request (304 means unchanged).
func (c *Client) Get(ctx context.Context, path, namespace string, ifModifiedSince time.Time) (*Response, error) {
	u, err := url.Parse(c.apiBase + path)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("namespace", namespace)
	q.Set("locale", c.locale)
	u.RawQuery = q.Encode()
	return c.do(ctx, u.String(), ifModifiedSince)
}

// GetHref fetches a link taken from an API response (a key.href). It refuses
// links to any host other than the API host, so the token is never sent elsewhere.
func (c *Client) GetHref(ctx context.Context, href string) (*Response, error) {
	u, err := url.Parse(href)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(c.apiBase)
	if err != nil {
		return nil, err
	}
	if u.Host != base.Host {
		return nil, fmt.Errorf("refusing to follow link to %q (API host is %q)", u.Host, base.Host)
	}
	u.Scheme = base.Scheme
	q := u.Query()
	if q.Get("locale") == "" {
		q.Set("locale", c.locale)
	}
	u.RawQuery = q.Encode()
	return c.do(ctx, u.String(), time.Time{})
}

func (c *Client) do(ctx context.Context, rawURL string, ifModifiedSince time.Time) (*Response, error) {
	var lastErr error
	for attempt := 1; ; attempt++ {
		tok, err := c.accessToken(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.once(ctx, rawURL, tok, ifModifiedSince)
		wait := c.backoff(attempt)
		switch {
		case err != nil:
			lastErr = err
		case resp.Status == http.StatusUnauthorized && attempt == 1:
			// Token expired or revoked early: get a new one and retry.
			c.invalidateToken()
			continue
		case resp.Status == http.StatusTooManyRequests || resp.Status >= 500:
			if attempt >= maxAttempts {
				return resp, nil
			}
			if d, ok := retryAfter(resp.Header); ok {
				wait = d
			}
		default:
			return resp, nil
		}
		if attempt >= maxAttempts {
			return nil, lastErr
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
}

func (c *Client) once(ctx context.Context, rawURL, token string, ifModifiedSince time.Time) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	// Setting this ourselves turns off Go's transparent decompression, which
	// lets us measure the on-the-wire size.
	req.Header.Set("Accept-Encoding", "gzip")
	if !ifModifiedSince.IsZero() {
		req.Header.Set("If-Modified-Since", ifModifiedSince.UTC().Format(http.TimeFormat))
	}

	start := time.Now()
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	wire, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}
	body := wire
	if res.Header.Get("Content-Encoding") == "gzip" && len(wire) > 0 {
		zr, err := gzip.NewReader(bytes.NewReader(wire))
		if err != nil {
			return nil, fmt.Errorf("gzip: %w", err)
		}
		if body, err = io.ReadAll(zr); err != nil {
			return nil, fmt.Errorf("gzip: %w", err)
		}
	}

	r := &Response{
		URL:       rawURL,
		Status:    res.StatusCode,
		Body:      body,
		WireBytes: len(wire),
		Header:    res.Header,
		Duration:  time.Since(start),
	}
	if lm := res.Header.Get("Last-Modified"); lm != "" {
		if t, err := http.ParseTime(lm); err == nil {
			r.LastModified = t
		}
	}
	return r, nil
}

func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && c.now().Before(c.expiry.Add(-tokenSlack)) {
		return c.token, nil
	}

	form := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(c.clientID, c.clientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token request: HTTP %d: %s (check BLIZZARD_CLIENT_ID/SECRET)", res.StatusCode, snippet(body))
	}

	var tr struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tr); err != nil {
		return "", fmt.Errorf("token response: %w", err)
	}
	if tr.AccessToken == "" {
		return "", fmt.Errorf("token response has no access_token")
	}
	c.token = tr.AccessToken
	c.expiry = c.now().Add(time.Duration(tr.ExpiresIn) * time.Second)
	return c.token, nil
}

func (c *Client) invalidateToken() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = ""
}

func defaultBackoff(attempt int) time.Duration {
	base := 500 * time.Millisecond << (attempt - 1)
	return base + rand.N(250*time.Millisecond)
}

func retryAfter(h http.Header) (time.Duration, bool) {
	v := h.Get("Retry-After")
	if v == "" {
		return 0, false
	}
	if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second, true
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(time.Until(t), 0), true
	}
	return 0, false
}

func snippet(b []byte) string {
	const n = 300
	s := strings.TrimSpace(string(b))
	if len(s) > n {
		s = s[:n] + "…"
	}
	return s
}
