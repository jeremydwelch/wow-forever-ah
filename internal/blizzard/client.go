// Package blizzard is a minimal client for Blizzard's Game Data API as used by
// WoW Forever: OAuth client-credentials tokens, namespaced GETs, gzip,
// conditional requests and retry with backoff.
package blizzard

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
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
	// Longest wait a Retry-After header can ask for. If every request is told to
	// wait, the scraper must still finish inside its 25-minute timeout.
	maxRetryAfter = 30 * time.Second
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

// tokenError is a refused token request. It isn't a StatusError, so a 404 here
// can't be mistaken for a missing document.
type tokenError struct{ resp *Response }

func (e *tokenError) Error() string {
	return fmt.Sprintf("token request: HTTP %d: %s (check BLIZZARD_CLIENT_ID/SECRET)", e.resp.Status, e.resp.Snippet())
}

// do fetches rawURL, retrying failures that may pass.
func (c *Client) do(ctx context.Context, rawURL string, ifModifiedSince time.Time) (*Response, error) {
	for attempt := 1; ; attempt++ {
		resp, err := c.once(ctx, rawURL, ifModifiedSince)
		if err == nil && resp.Status == http.StatusUnauthorized && attempt == 1 {
			// Token expired or revoked early: get a new one and retry.
			c.invalidateToken()
			continue
		}
		if attempt >= maxAttempts || !retryable(resp, err) {
			return resp, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(c.retryWait(attempt, resp, err)):
		}
	}
}

// answer returns the HTTP response behind a result, or nil if there was none.
func answer(resp *Response, err error) *Response {
	var te *tokenError
	if errors.As(err, &te) {
		return te.resp
	}
	return resp
}

// retryable reports whether trying again may help: there was no usable answer,
// or the server is overloaded or failing.
func retryable(resp *Response, err error) bool {
	r := answer(resp, err)
	return r == nil || r.Status == http.StatusTooManyRequests || r.Status >= 500
}

// retryWait is how long to wait after a failed attempt.
func (c *Client) retryWait(attempt int, resp *Response, err error) time.Duration {
	if r := answer(resp, err); r != nil {
		if d, ok := retryAfter(r.Header); ok {
			return min(d, maxRetryAfter)
		}
	}
	return c.backoff(attempt)
}

// once makes one attempt, getting a token first if needed.
func (c *Client) once(ctx context.Context, rawURL string, ifModifiedSince time.Time) (*Response, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if !ifModifiedSince.IsZero() {
		req.Header.Set("If-Modified-Since", ifModifiedSince.UTC().Format(http.TimeFormat))
	}
	return c.send(req)
}

// send makes the request and reads the whole response.
func (c *Client) send(req *http.Request) (*Response, error) {
	// Setting this ourselves turns off Go's transparent decompression, which
	// lets us measure the on-the-wire size.
	req.Header.Set("Accept-Encoding", "gzip")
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
	body, err := decompress(wire, res.Header.Get("Content-Encoding"))
	if err != nil {
		return nil, err
	}
	r := &Response{
		URL:       req.URL.String(),
		Status:    res.StatusCode,
		Body:      body,
		WireBytes: len(wire),
		Header:    res.Header,
		Duration:  time.Since(start),
	}
	if t, err := http.ParseTime(res.Header.Get("Last-Modified")); err == nil {
		r.LastModified = t
	}
	return r, nil
}

func decompress(wire []byte, encoding string) ([]byte, error) {
	if encoding != "gzip" || len(wire) == 0 {
		return wire, nil
	}
	zr, err := gzip.NewReader(bytes.NewReader(wire))
	if err != nil {
		return nil, fmt.Errorf("gzip: %w", err)
	}
	body, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("gzip: %w", err)
	}
	return body, nil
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
	res, err := c.send(req)
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	if !res.OK() {
		return "", &tokenError{res}
	}

	var tr struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(res.Body, &tr); err != nil {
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
