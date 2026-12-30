// Package httpapi is the website's JSON API (docs/design/api.md).
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

const (
	minSearch = 2 // characters; web/src/pages/SearchPage.tsx has the same limit
	maxSearch = 100
)

// Data is where the answers come from: *store.Site, or a fake in tests.
type Data interface {
	Houses(ctx context.Context) ([]store.SiteHouse, error)
	Search(ctx context.Context, houseID int32, text string) ([]store.ItemSummary, error)
	Item(ctx context.Context, houseID, itemID int32) (*store.ItemDetail, error)
	Sources(ctx context.Context, houseID, itemID int32) (*store.Sources, error)
	VendorDeals(ctx context.Context, houseID int32) (*store.VendorDeals, error)
	Tooltip(ctx context.Context, itemID int32) (*store.Tooltip, error)
	Professions(ctx context.Context) ([]store.Profession, error)
	Crafts(ctx context.Context, houseID, professionID int32) (*store.Crafts, error)
}

// errBadRequest is a request that can't be answered as asked.
type errBadRequest string

func (e errBadRequest) Error() string { return string(e) }

// New returns the API's routes.
func New(data Data, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	handle := func(pattern string, answer func(r *http.Request) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			body, err := answer(r)
			respond(w, r, log, body, err)
		})
	}
	handle("GET /api/houses", func(r *http.Request) (any, error) {
		return data.Houses(r.Context())
	})
	handle("GET /api/houses/{house}/items", func(r *http.Request) (any, error) {
		house, err := pathID(r, "house")
		if err != nil {
			return nil, err
		}
		text, err := searchText(r)
		if err != nil {
			return nil, err
		}
		return data.Search(r.Context(), house, text)
	})
	handle("GET /api/houses/{house}/items/{item}", func(r *http.Request) (any, error) {
		house, item, err := houseAndID(r, "item")
		if err != nil {
			return nil, err
		}
		return data.Item(r.Context(), house, item)
	})
	handle("GET /api/houses/{house}/items/{item}/sources", func(r *http.Request) (any, error) {
		house, item, err := houseAndID(r, "item")
		if err != nil {
			return nil, err
		}
		return data.Sources(r.Context(), house, item)
	})
	handle("GET /api/houses/{house}/vendor-deals", func(r *http.Request) (any, error) {
		house, err := pathID(r, "house")
		if err != nil {
			return nil, err
		}
		return data.VendorDeals(r.Context(), house)
	})
	handle("GET /api/items/{item}/tooltip", func(r *http.Request) (any, error) {
		item, err := pathID(r, "item")
		if err != nil {
			return nil, err
		}
		return data.Tooltip(r.Context(), item)
	})
	handle("GET /api/professions", func(r *http.Request) (any, error) {
		return data.Professions(r.Context())
	})
	handle("GET /api/houses/{house}/professions/{profession}/crafts", func(r *http.Request) (any, error) {
		house, profession, err := houseAndID(r, "profession")
		if err != nil {
			return nil, err
		}
		return data.Crafts(r.Context(), house, profession)
	})
	return mux
}

func pathID(r *http.Request, name string) (int32, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 32)
	if err != nil || id < 1 {
		return 0, errBadRequest(name + " must be a positive number")
	}
	return int32(id), nil
}

// houseAndID reads the house and one more ID from the address.
func houseAndID(r *http.Request, name string) (house, id int32, err error) {
	if house, err = pathID(r, "house"); err != nil {
		return 0, 0, err
	}
	id, err = pathID(r, name)
	return house, id, err
}

func searchText(r *http.Request) (string, error) {
	text := strings.TrimSpace(r.URL.Query().Get("search"))
	n := utf8.RuneCountInString(text)
	// Postgres rejects text with a zero byte or broken UTF-8.
	if n < minSearch || n > maxSearch || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return "", errBadRequest("search must be 2 to 100 characters")
	}
	return text, nil
}

// respond writes body, or err as {"error": "..."}. Unexpected errors are
// logged and not shown, because they can describe the database.
func respond(w http.ResponseWriter, r *http.Request, log *slog.Logger, body any, err error) {
	status := http.StatusOK
	var bad errBadRequest
	switch {
	case err == nil:
		// Prices change hourly. "private" keeps shared caches out while the site is.
		w.Header().Set("Cache-Control", "private, max-age=300")
	case errors.As(err, &bad):
		status, body = http.StatusBadRequest, message(bad.Error())
	case errors.Is(err, store.ErrNotFound):
		status, body = http.StatusNotFound, message("not found")
	case r.Context().Err() != nil:
		return // the visitor left, for example by typing another letter
	default:
		log.Error("request failed", "path", r.URL.Path, "err", err)
		status, body = http.StatusInternalServerError, message("something went wrong")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Warn("writing response", "path", r.URL.Path, "err", err)
	}
}

func message(text string) map[string]string {
	return map[string]string{"error": text}
}
