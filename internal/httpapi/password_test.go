package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/httpapi"
)

func TestRequirePassword(t *testing.T) {
	// A fake clock, so the wait after a wrong password takes no real time.
	synctest.Test(t, func(t *testing.T) {
		ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
		site := httpapi.RequirePassword("open sesame", ok)
		do := func(method, path, body string, cookies ...*http.Cookie) *http.Response {
			r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
			for _, c := range cookies {
				r.AddCookie(c)
			}
			w := httptest.NewRecorder()
			site.ServeHTTP(w, r)
			return w.Result()
		}

		for _, cookie := range []string{"", "open sesame", "0"} {
			if got := do("GET", "/api/houses", "", &http.Cookie{Name: "__session", Value: cookie}); got.StatusCode != http.StatusUnauthorized {
				t.Errorf("cookie %q: got %d, want 401", cookie, got.StatusCode)
			}
		}
		for _, body := range []string{`{"password":"wrong"}`, `{"password":""}`, `{}`, `nonsense`, `{"password":"` + strings.Repeat("a", 2000) + `"}`} {
			start := time.Now()
			got := do("POST", "/api/login", body)
			if got.StatusCode != http.StatusUnauthorized || len(got.Cookies()) != 0 {
				t.Errorf("login with %.30s: got %d and %d cookies, want 401 and none", body, got.StatusCode, len(got.Cookies()))
			}
			if time.Since(start) < time.Second {
				t.Errorf("login with %.30s was answered at once, which allows fast guessing", body)
			}
		}

		login := do("POST", "/api/login", `{"password":"open sesame"}`)
		if login.StatusCode != http.StatusNoContent || len(login.Cookies()) != 1 {
			t.Fatalf("right password: got %d and %d cookies", login.StatusCode, len(login.Cookies()))
		}
		session := login.Cookies()[0]
		if !session.HttpOnly || !session.Secure || strings.Contains(session.Value, "sesame") {
			t.Errorf("unsafe cookie: %v", session)
		}
		if got := do("GET", "/api/houses", "", session); got.StatusCode != http.StatusTeapot {
			t.Errorf("signed in: got %d, want to get through", got.StatusCode)
		}
	})
}
