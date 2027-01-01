package httpapi_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/httpapi"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

type fake struct{}

func (fake) Houses(context.Context) ([]store.SiteHouse, error) {
	return nil, errors.New("password is hunter2")
}

func (fake) Status(context.Context) ([]store.HouseUpdate, error) {
	return []store.HouseUpdate{{ID: 114}}, nil
}

func (fake) Search(_ context.Context, _ int32, text string) ([]store.ItemSummary, error) {
	return []store.ItemSummary{{ItemBase: store.ItemBase{Name: text}}}, nil
}

func (fake) Item(_ context.Context, _, item int32) (*store.ItemDetail, error) {
	if item == 404 {
		return nil, store.ErrNotFound
	}
	return &store.ItemDetail{}, nil
}

func (fake) Sources(context.Context, int32, int32) (*store.Sources, error) {
	return &store.Sources{}, nil
}

func (fake) Options(_ context.Context, _, _ int32, have, without []int32) (*store.Options, error) {
	return &store.Options{Unpriced: len(have) + 10*len(without)}, nil
}

func (fake) VendorDeals(context.Context, int32) (*store.VendorDeals, error) {
	return &store.VendorDeals{}, nil
}

func (fake) Flips(context.Context, int32) (*store.Flips, error) {
	return &store.Flips{}, nil
}

func (fake) Tooltip(context.Context, int32) (*store.Tooltip, error) {
	return &store.Tooltip{}, nil
}

func (fake) Professions(context.Context) ([]store.Profession, error) {
	return []store.Profession{{Name: "Alchemy"}}, nil
}

func (fake) Crafts(_ context.Context, _, profession int32) (*store.Crafts, error) {
	return &store.Crafts{Crafts: []store.Craft{{RecipeID: profession}}}, nil
}

func TestAPI(t *testing.T) {
	var logged strings.Builder
	api := httpapi.New(fake{}, slog.New(slog.NewTextHandler(&logged, nil)))
	for _, tt := range []struct {
		path   string
		status int
		body   string
	}{
		{"/api/houses/114/items?search=%20linen%20", http.StatusOK, `"name":"linen"`},
		{"/api/houses/114/items?search=a", http.StatusBadRequest, "2 to 100"},
		{"/api/houses/114/items?search=a%00b", http.StatusBadRequest, "2 to 100"},
		{"/api/houses/114/items?search=%ff%ff", http.StatusBadRequest, "2 to 100"},
		{"/api/houses/0/items?search=linen", http.StatusBadRequest, "house must be"},
		{"/api/houses/114/items/99999999999", http.StatusBadRequest, "item must be"},
		{"/api/houses/114/items/1", http.StatusOK, `"variants"`},
		{"/api/houses/114/items/404", http.StatusNotFound, "not found"},
		{"/api/houses/114/items/1/sources", http.StatusOK, `"recipes"`},
		{"/api/houses/114/items/x/sources", http.StatusBadRequest, "item must be"},
		{"/api/houses/114/items/1/options", http.StatusOK, `"unpriced":0`},
		{"/api/houses/114/items/1/options?have=2320,2589", http.StatusOK, `"unpriced":2`},
		{"/api/houses/114/items/1/options?have=2320&without=202", http.StatusOK, `"unpriced":11`},
		{"/api/houses/114/items/1/options?without=x", http.StatusBadRequest, "without must be"},
		{"/api/houses/114/items/1/options?have=2320,", http.StatusBadRequest, "have must be"},
		{"/api/houses/114/items/1/options?have=1" + strings.Repeat(",1", 500), http.StatusBadRequest, "at most 500"},
		{"/api/houses/114/vendor-deals", http.StatusOK, `"deals"`},
		{"/api/houses/114/flips", http.StatusOK, `"flips"`},
		{"/api/houses/x/flips", http.StatusBadRequest, "house must be"},
		{"/api/items/1/tooltip", http.StatusOK, `"lines"`},
		{"/api/items/x/tooltip", http.StatusBadRequest, "item must be"},
		{"/api/status", http.StatusOK, `"id":114`},
		{"/api/professions", http.StatusOK, `"name":"Alchemy"`},
		{"/api/houses/114/professions/171/crafts", http.StatusOK, `"recipeId":171`},
		{"/api/houses/114/professions/x/crafts", http.StatusBadRequest, "profession must be"},
		{"/api/houses", http.StatusInternalServerError, "something went wrong"},
	} {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil))
		if w.Code != tt.status || !strings.Contains(w.Body.String(), tt.body) {
			t.Errorf("%s: got %d %s, want %d with %q", tt.path, w.Code, w.Body, tt.status, tt.body)
		}
		if strings.Contains(w.Body.String(), "hunter2") {
			t.Errorf("%s shows an internal error", tt.path)
		}
		if cached := w.Header().Get("Cache-Control") != ""; cached != (tt.status == http.StatusOK) {
			t.Errorf("%s: only good answers may be cached", tt.path)
		}
	}
	if !strings.Contains(logged.String(), "hunter2") {
		t.Error("the internal error wasn't logged")
	}
}
