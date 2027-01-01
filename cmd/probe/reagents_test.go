package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
)

// fakeStatic serves a tiny static namespace: Tailoring (one tier, recipes 100
// to 102, recipe 100 listed in two categories) and a [DNT] test profession
// that must never be fetched. fail maps paths to the status they return.
func fakeStatic(t *testing.T, fail map[string]int) *blizzard.Client {
	t.Helper()
	items := map[string]string{
		"2320": `{"id":2320,"name":"Coarse Thread","purchase_price":10,"purchase_quantity":1,"sell_price":2}`,
		"2589": `{"id":2589,"name":"Linen Cloth","purchase_price":55,"purchase_quantity":1,"sell_price":13}`,
		"3371": `{"id":3371,"name":"Empty Vial","purchase_price":20,"purchase_quantity":5,"sell_price":1}`,
		"2996": `{"id":2996,"name":"Bolt of Linen Cloth","purchase_price":160,"purchase_quantity":1,"sell_price":40}`,
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ref := func(p string, id int, name string) string {
			return fmt.Sprintf(`{"key":{"href":"%s%s?namespace=static-forever-us"},"id":%d,"name":%q}`, srv.URL, p, id, name)
		}
		if code, ok := fail[r.URL.Path]; ok {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(code)
			return
		}
		switch p := r.URL.Path; {
		case p == "/token":
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":86399}`))
		case p == "/data/wow/profession/index":
			_, _ = w.Write([]byte(`{"professions":[` + ref("/data/wow/profession/197", 197, "Tailoring") + `,` +
				ref("/data/wow/profession/999", 999, "Test Profession [DNT]") + `]}`))
		case p == "/data/wow/profession/197":
			_, _ = w.Write([]byte(`{"id":197,"skill_tiers":[` + ref("/data/wow/profession/197/skill-tier/10", 10, "Tailoring") + `]}`))
		case p == "/data/wow/profession/197/skill-tier/10":
			_, _ = w.Write([]byte(`{"categories":[
				{"name":"Cloth","recipes":[` + ref("/data/wow/recipe/100", 100, "Bolt") + `,` + ref("/data/wow/recipe/101", 101, "Shirt") + `]},
				{"name":"Misc","recipes":[` + ref("/data/wow/recipe/100", 100, "Bolt") + `,` + ref("/data/wow/recipe/102", 102, "Bag") + `]}]}`))
		case p == "/data/wow/recipe/100":
			_, _ = w.Write([]byte(`{"reagents":[{"reagent":{"id":2589,"name":"Linen Cloth"},"quantity":2}]}`))
		case p == "/data/wow/recipe/101":
			_, _ = w.Write([]byte(`{"reagents":[{"reagent":{"id":2996,"name":"Bolt of Linen Cloth"},"quantity":1},{"reagent":{"id":2320,"name":"Coarse Thread"},"quantity":1}]}`))
		case p == "/data/wow/recipe/102":
			_, _ = w.Write([]byte(`{"reagents":[{"reagent":{"id":2996,"name":"Bolt of Linen Cloth"},"quantity":3}]}`))
		case strings.HasPrefix(p, "/data/wow/profession/999"):
			t.Errorf("fetched the [DNT] profession: %s", p)
			http.NotFound(w, r)
		case strings.HasPrefix(p, "/data/wow/item/"):
			body, ok := items[strings.TrimPrefix(p, "/data/wow/item/")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c, err := blizzard.New("us", "id", "secret", blizzard.WithAPIBase(srv.URL), blizzard.WithTokenURL(srv.URL+"/token"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func testVendorList(t *testing.T) *catalog.VendorItems {
	t.Helper()
	v, err := catalog.ParseVendorItems([]byte(`{"source":"test","items":[
		{"id":2320,"name":"Coarse Thread"},
		{"id":3371,"name":"Empty Vial"},
		{"id":2589,"name":"Linen"},
		{"id":4291,"name":"Silken Thread"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func problems(rep *reagentsReport) string {
	var out []string
	for _, p := range rep.VendorProblems {
		out = append(out, fmt.Sprintf("%d: %s", p.ID, p.Problem))
	}
	return strings.Join(out, "; ")
}

func TestReagentsReport(t *testing.T) {
	rep, err := buildReagentsReport(context.Background(), fakeStatic(t, nil), testVendorList(t), 2)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Recipes != 3 || rep.incomplete() {
		t.Errorf("recipes = %d (want 3, recipe 100 deduped), failures %d/%d", rep.Recipes, rep.RecipeFailures, rep.ItemFailures)
	}
	var got []string
	for _, r := range rep.Reagents {
		got = append(got, fmt.Sprintf("%d %s x%d %v vendor=%v per=%d", r.ID, r.Name, r.Recipes, r.Professions, r.Vendor, r.PurchaseQty))
	}
	want := []string{
		"2320 Coarse Thread x1 [Tailoring] vendor=true per=1",
		"2589 Linen Cloth x1 [Tailoring] vendor=true per=1",
		"2996 Bolt of Linen Cloth x2 [Tailoring] vendor=false per=1",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("reagents:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	wantProblems := `2589: API name is "Linen Cloth"; 3371: not a reagent in any recipe; 4291: item not found`
	if p := problems(rep); p != wantProblems {
		t.Errorf("problems = %s\nwant %s", p, wantProblems)
	}
}

func TestReagentsReportCountsFailures(t *testing.T) {
	rep, err := buildReagentsReport(context.Background(), fakeStatic(t, map[string]int{
		"/data/wow/recipe/101": http.StatusNotFound,
		"/data/wow/item/2320":  http.StatusInternalServerError,
	}), testVendorList(t), 2)
	if err != nil {
		t.Fatal(err)
	}
	if rep.RecipeFailures != 1 || rep.ItemFailures != 1 || !rep.incomplete() {
		t.Errorf("failures = %d recipes, %d items; want 1, 1", rep.RecipeFailures, rep.ItemFailures)
	}
	// 2320 failed (not "not found"), and "not a reagent" is skipped for 3371
	// because a recipe failed.
	wantProblems := `2320: item request failed; rerun to check this entry; 2589: API name is "Linen Cloth"; 4291: item not found`
	if p := problems(rep); p != wantProblems {
		t.Errorf("problems = %s\nwant %s", p, wantProblems)
	}
}

func TestAllRecipesFailsOnBadTier(t *testing.T) {
	for _, path := range []string{"/data/wow/profession/197", "/data/wow/profession/197/skill-tier/10"} {
		c := fakeStatic(t, map[string]int{path: http.StatusNotFound})
		if _, err := allRecipes(context.Background(), c, c.StaticNamespace(), 2); err == nil || !strings.Contains(err.Error(), "404") {
			t.Errorf("%s returning 404: err = %v, want a 404 error", path, err)
		}
	}
}

func TestReagentsReportCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := buildReagentsReport(ctx, fakeStatic(t, nil), testVendorList(t), 2); err == nil {
		t.Error("cancelled context should return an error, not a partial report")
	}
}

func TestCheckVendorListNoPrice(t *testing.T) {
	items := map[int64]itemInfo{2320: {status: 200, name: "Coarse Thread"}}
	vendor, err := catalog.ParseVendorItems([]byte(`{"source":"test","items":[{"id":2320,"name":"Coarse Thread"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := checkVendorList(vendor, items, nil, true)
	if len(got) != 1 || got[0].Problem != "no purchase_price" {
		t.Errorf("got %+v, want no purchase_price", got)
	}
}
