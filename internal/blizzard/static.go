package blizzard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Static game data documents: items, media, professions, skill tiers and
// recipes. Only the fields the catalog uses are decoded.

// StaticClassicNamespace is the Classic Era namespace, where about half of
// the AH's gear lives when static-forever has no copy (docs/discovery.md).
func (c *Client) StaticClassicNamespace() string { return "static-classic1x-" + c.region }

// Doc is the part every static document shares: a link to itself, whose
// namespace names the data build.
type Doc struct {
	Links struct {
		Self struct {
			Href string `json:"href"`
		} `json:"self"`
	} `json:"_links"`
}

// Build is the data build the document came from, e.g. "1.60.1_70399", or ""
// if its self link carries no versioned namespace.
func (d Doc) Build() string { return BuildFromHref(d.Links.Self.Href) }

// BuildFromHref extracts the build from a link's namespace:
// ...?namespace=static-1.60.1_70399-forever-us -> "1.60.1_70399".
func BuildFromHref(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	return BuildFromNamespace(u.Query().Get("namespace"))
}

// BuildFromNamespace returns the version part of a versioned namespace
// ("static-1.60.1_70399-forever-us" -> "1.60.1_70399"), or "" for an
// unversioned one ("static-forever-us").
func BuildFromNamespace(ns string) string {
	_, rest, ok := strings.Cut(ns, "-")
	if !ok {
		return ""
	}
	build, _, _ := strings.Cut(rest, "-")
	if build == "" || build[0] < '0' || build[0] > '9' {
		return ""
	}
	return build
}

// Ref is a reference to another document: its ID and name.
type Ref struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// TypeName is an enum value with its display name, e.g. {"COMMON", "Common"}.
type TypeName struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

// ItemDoc is /data/wow/item/{id}.
type ItemDoc struct {
	Doc
	ID               int64    `json:"id"`
	Name             string   `json:"name"`
	Quality          TypeName `json:"quality"`
	ItemClass        Ref      `json:"item_class"`
	ItemSubclass     Ref      `json:"item_subclass"`
	Level            int64    `json:"level"`
	RequiredLevel    int64    `json:"required_level"`
	IsStackable      bool     `json:"is_stackable"`
	SellPrice        int64    `json:"sell_price"`
	PurchasePrice    int64    `json:"purchase_price"`
	PurchaseQuantity int64    `json:"purchase_quantity"`
	Media            *Ref     `json:"media"`
	// Preview is what the game's tooltip shows, kept as sent; nil if absent.
	Preview json.RawMessage `json:"preview_item"`
}

// ProfessionIndexDoc is /data/wow/profession/index.
type ProfessionIndexDoc struct {
	Doc
	Professions []Ref `json:"professions"`
}

// ProfessionDoc is /data/wow/profession/{id}.
type ProfessionDoc struct {
	Doc
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Type       TypeName `json:"type"`
	SkillTiers []Ref    `json:"skill_tiers"`
}

// SkillTierDoc is /data/wow/profession/{id}/skill-tier/{id}.
type SkillTierDoc struct {
	Doc
	ID                int64            `json:"id"`
	Name              string           `json:"name"`
	MinimumSkillLevel int64            `json:"minimum_skill_level"`
	MaximumSkillLevel int64            `json:"maximum_skill_level"`
	Categories        []RecipeCategory `json:"categories"`
}

// RecipeCategory is a named group of recipes in a skill tier, e.g. "Bandages".
type RecipeCategory struct {
	Name    string `json:"name"`
	Recipes []Ref  `json:"recipes"`
}

// RecipeDoc is /data/wow/recipe/{id}.
type RecipeDoc struct {
	Doc
	ID              int64           `json:"id"`
	Name            string          `json:"name"`
	CraftedItem     *Ref            `json:"crafted_item"` // nil for enchants
	CraftedQuantity CraftedQuantity `json:"crafted_quantity"`
	Reagents        []RecipeReagent `json:"reagents"`
}

// CraftedQuantity is either a fixed value or a range. The API sends these
// as decimals ("value": 1.0), so they decode as float64.
type CraftedQuantity struct {
	Value   float64 `json:"value"`
	Minimum float64 `json:"minimum"`
	Maximum float64 `json:"maximum"`
}

// RecipeReagent is one ingredient of a recipe.
type RecipeReagent struct {
	Reagent  Ref   `json:"reagent"`
	Quantity int64 `json:"quantity"`
}

// IsNotFound reports whether err is a 404 answer.
func IsNotFound(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Status == http.StatusNotFound
}

// getDoc fetches path and decodes the 200 body into a T. Other statuses
// are a *StatusError.
func getDoc[T any](ctx context.Context, c *Client, path, namespace string) (*T, error) {
	body, err := c.getOK(ctx, path, namespace)
	if err != nil {
		return nil, err
	}
	var d T
	if err := json.Unmarshal(body, &d); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &d, nil
}

// Item fetches an item from namespace.
func (c *Client) Item(ctx context.Context, namespace string, id int64) (*ItemDoc, error) {
	return getDoc[ItemDoc](ctx, c, fmt.Sprintf("/data/wow/item/%d", id), namespace)
}

// mediaDoc is /data/wow/media/item/{id}.
type mediaDoc struct {
	Assets []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	} `json:"assets"`
}

// ItemIcon returns the icon URL from an item's media document, or "" if it
// has no icon.
func (c *Client) ItemIcon(ctx context.Context, namespace string, mediaID int64) (string, error) {
	d, err := getDoc[mediaDoc](ctx, c, fmt.Sprintf("/data/wow/media/item/%d", mediaID), namespace)
	if err != nil {
		return "", err
	}
	for _, a := range d.Assets {
		if a.Key == "icon" {
			return a.Value, nil
		}
	}
	return "", nil
}

// Professions fetches the profession index from static-forever.
func (c *Client) Professions(ctx context.Context) (*ProfessionIndexDoc, error) {
	return getDoc[ProfessionIndexDoc](ctx, c, "/data/wow/profession/index", c.StaticNamespace())
}

// Profession fetches one profession from static-forever.
func (c *Client) Profession(ctx context.Context, id int64) (*ProfessionDoc, error) {
	return getDoc[ProfessionDoc](ctx, c, fmt.Sprintf("/data/wow/profession/%d", id), c.StaticNamespace())
}

// SkillTier fetches one skill tier of a profession from static-forever.
func (c *Client) SkillTier(ctx context.Context, professionID, tierID int64) (*SkillTierDoc, error) {
	path := fmt.Sprintf("/data/wow/profession/%d/skill-tier/%d", professionID, tierID)
	return getDoc[SkillTierDoc](ctx, c, path, c.StaticNamespace())
}

// Recipe fetches one recipe from static-forever.
func (c *Client) Recipe(ctx context.Context, id int64) (*RecipeDoc, error) {
	return getDoc[RecipeDoc](ctx, c, fmt.Sprintf("/data/wow/recipe/%d", id), c.StaticNamespace())
}
