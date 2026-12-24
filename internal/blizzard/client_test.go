package blizzard

import (
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeAPI serves a token endpoint and a configurable data handler.
type fakeAPI struct {
	srv        *httptest.Server
	tokenCalls atomic.Int32
	expiresIn  string
	tokenFails []int // statuses to answer the first token requests with
	data       http.HandlerFunc
}

func newFakeAPI(t *testing.T, data http.HandlerFunc) *fakeAPI {
	t.Helper()
	f := &fakeAPI{expiresIn: "86399", data: data}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			id, secret, ok := r.BasicAuth()
			if !ok || id != "id" || secret != "secret" {
				http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
				return
			}
			if err := r.ParseForm(); err != nil || r.Form.Get("grant_type") != "client_credentials" {
				http.Error(w, "bad grant", http.StatusBadRequest)
				return
			}
			n := f.tokenCalls.Add(1)
			if int(n) <= len(f.tokenFails) {
				w.WriteHeader(f.tokenFails[n-1])
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"tok` + string(rune('0'+n)) + `","token_type":"bearer","expires_in":` + f.expiresIn + `}`))
			return
		}
		f.data(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAPI) client(t *testing.T, secret string) *Client {
	t.Helper()
	c, err := New("us", "id", secret, WithAPIBase(f.srv.URL), WithTokenURL(f.srv.URL+"/token"))
	if err != nil {
		t.Fatal(err)
	}
	c.backoff = func(int) time.Duration { return time.Millisecond }
	return c
}

func TestGetSendsAuthNamespaceAndDecompresses(t *testing.T) {
	lm := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer tok1" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.URL.Query().Get("namespace"); got != "dynamic-forever-us" {
			t.Errorf("namespace = %q", got)
		}
		if got := r.URL.Query().Get("locale"); got != "en_US" {
			t.Errorf("locale = %q", got)
		}
		if ims := r.Header.Get("If-Modified-Since"); ims != "" {
			if t2, _ := http.ParseTime(ims); !t2.Before(lm) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
		w.Header().Set("Last-Modified", lm.Format(http.TimeFormat))
		w.Header().Set("Content-Encoding", "gzip")
		zw := gzip.NewWriter(w)
		_, _ = zw.Write([]byte(`{"hello":"` + strings.Repeat("x", 1000) + `"}`))
		_ = zw.Close()
	})
	c := f.client(t, "secret")
	ctx := context.Background()

	res, err := c.Get(ctx, "/data/wow/ruleset/index", c.DynamicNamespace(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK() {
		t.Fatalf("status %d", res.Status)
	}
	if !strings.HasPrefix(string(res.Body), `{"hello":"xxx`) {
		t.Errorf("body not decompressed: %q", res.Snippet())
	}
	if res.WireBytes >= len(res.Body) {
		t.Errorf("wire bytes %d should be smaller than body %d", res.WireBytes, len(res.Body))
	}
	if !res.LastModified.Equal(lm) {
		t.Errorf("LastModified = %v, want %v", res.LastModified, lm)
	}

	res, err = c.Get(ctx, "/data/wow/ruleset/index", c.DynamicNamespace(), lm)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != http.StatusNotModified {
		t.Errorf("conditional GET status = %d, want 304", res.Status)
	}
	if n := f.tokenCalls.Load(); n != 1 {
		t.Errorf("token fetched %d times, want 1 (cached)", n)
	}
}

func TestTokenRefreshedBeforeExpiry(t *testing.T) {
	f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{}`)) })
	f.expiresIn = "600" // inside the 5-minute slack after 6 minutes
	c := f.client(t, "secret")
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }

	for range 2 {
		if _, err := c.Get(context.Background(), "/x", "ns", time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.tokenCalls.Load(); n != 1 {
		t.Fatalf("token calls = %d, want 1", n)
	}
	now = now.Add(6 * time.Minute)
	if _, err := c.Get(context.Background(), "/x", "ns", time.Time{}); err != nil {
		t.Fatal(err)
	}
	if n := f.tokenCalls.Load(); n != 2 {
		t.Errorf("token calls = %d, want 2 after nearing expiry", n)
	}
}

func TestUnauthorizedRefreshesTokenOnce(t *testing.T) {
	f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer tok1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})
	res, err := f.client(t, "secret").Get(context.Background(), "/x", "ns", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK() {
		t.Errorf("status = %d, want 200 after token refresh", res.Status)
	}
}

func TestRetriesOn429ThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})
	res, err := f.client(t, "secret").Get(context.Background(), "/x", "ns", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK() || calls.Load() != 3 {
		t.Errorf("status %d after %d calls, want 200 after 3", res.Status, calls.Load())
	}
}

func TestGivesUpAfterMaxAttempts(t *testing.T) {
	var calls atomic.Int32
	f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	res, err := f.client(t, "secret").Get(context.Background(), "/x", "ns", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != http.StatusServiceUnavailable || calls.Load() != maxAttempts {
		t.Errorf("status %d after %d calls, want 503 after %d", res.Status, calls.Load(), maxAttempts)
	}
}

func TestBadCredentialsErrorHidesSecret(t *testing.T) {
	f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {})
	_, err := f.client(t, "wrong-secret-value").Get(context.Background(), "/x", "ns", time.Time{})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "wrong-secret-value") {
		t.Errorf("error leaks secret: %v", err)
	}
}

func TestGetHrefRefusesOtherHosts(t *testing.T) {
	f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("locale") != "en_US" {
			t.Errorf("locale not added to href")
		}
		_, _ = w.Write([]byte(`{}`))
	})
	c := f.client(t, "secret")
	if _, err := c.GetHref(context.Background(), "https://evil.example.com/data?namespace=x"); err == nil {
		t.Error("expected refusal for foreign host")
	}
	res, err := c.GetHref(context.Background(), f.srv.URL+"/data/wow/recipe/1?namespace=static-forever-us")
	if err != nil || !res.OK() {
		t.Errorf("same-host href failed: %v", err)
	}
}

func TestTokenRequestRetries(t *testing.T) {
	const down = http.StatusServiceUnavailable
	tests := []struct {
		name  string
		fails []int
		calls int32
		ok    bool
	}{
		{"recovers", []int{down, http.StatusTooManyRequests}, 3, true},
		{"gives up", []int{down, down, down, down, down}, maxAttempts, false},
		{"refused credentials", []int{http.StatusUnauthorized}, 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{}`)) })
			f.tokenFails = tt.fails
			_, err := f.client(t, "secret").Get(context.Background(), "/x", "ns", time.Time{})
			if (err == nil) != tt.ok || f.tokenCalls.Load() != tt.calls {
				t.Errorf("err %v after %d token calls, want ok=%v after %d", err, f.tokenCalls.Load(), tt.ok, tt.calls)
			}
		})
	}
}

func TestRetryWait(t *testing.T) {
	c := &Client{backoff: func(int) time.Duration { return time.Second }}
	answered := func(retryAfter string) *Response {
		return &Response{Status: http.StatusTooManyRequests, Header: http.Header{"Retry-After": {retryAfter}}}
	}
	tests := []struct {
		name string
		resp *Response
		err  error
		want time.Duration
	}{
		{"no answer", nil, errors.New("connection reset"), time.Second},
		{"unreadable header", answered("soon"), nil, time.Second},
		{"short", answered("7"), nil, 7 * time.Second},
		{"capped", answered("3600"), nil, maxRetryAfter},
		{"token request capped", nil, &tokenError{answered("3600")}, maxRetryAfter},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.retryWait(1, tt.resp, tt.err); got != tt.want {
				t.Errorf("wait = %v, want %v", got, tt.want)
			}
		})
	}
}
