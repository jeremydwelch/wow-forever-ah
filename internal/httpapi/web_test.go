package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jeremydwelch/wow-forever-ah/internal/httpapi"
)

func TestWeb(t *testing.T) {
	web := httpapi.Web(fstest.MapFS{
		"index.html":       {Data: []byte("the page")},
		"assets/app-1a.js": {Data: []byte("the code")},
	})
	for _, tt := range []struct {
		path   string
		status int
		body   string
		cache  string
	}{
		{"/", http.StatusOK, "the page", "no-cache"},
		{"/houses/114/items/2589", http.StatusOK, "the page", "no-cache"},
		{"/assets/app-1a.js", http.StatusOK, "the code", "public, max-age=31536000, immutable"},
		{"/assets/app-old.js", http.StatusNotFound, "not found", ""},
		{"/../secret", http.StatusBadRequest, "invalid", ""},
	} {
		w := httptest.NewRecorder()
		web.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil))
		if w.Code != tt.status || !strings.Contains(w.Body.String(), tt.body) || w.Header().Get("Cache-Control") != tt.cache {
			t.Errorf("%s: got %d %q, cache %q", tt.path, w.Code, w.Body, w.Header().Get("Cache-Control"))
		}
	}
}
