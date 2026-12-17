package code

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/partprogramming09/webscope/internal/db"
	"github.com/partprogramming09/webscope/internal/fsx"
)

const stdRoot = "testdata/stacks/laravel-std"

// stdTool is a tool over the standard Laravel fixture, with no front.
func stdTool() *Tool {
	return &Tool{Src: &db.Source{}, Backend: stdRoot}
}

func TestLaravelStdRoutes(t *testing.T) {
	files, _, err := fsx.PHPFiles(stdRoot)
	if err != nil {
		t.Fatal(err)
	}
	const ctrl = `App\Http\Controllers\OrderController`
	forms := []struct {
		form string
		want []backRoute
	}{
		{"Route::post", []backRoute{
			{method: "POST", uri: "orders", action: ctrl + "@store"},
		}},
		{"Route::get in routes/web.php", []backRoute{
			{method: "GET", uri: "orders", action: ctrl + "@index"},
		}},
		{"apiResource with only", []backRoute{
			{method: "GET", uri: "invoices", action: ctrl + "@index"},
			{method: "GET", uri: "invoices/{}", action: ctrl + "@show"},
		}},
		{"resource with except, create and edit kept", []backRoute{
			{method: "GET", uri: "products", action: ctrl + "@index"},
			{method: "GET", uri: "products/create", action: ctrl + "@create"},
			{method: "POST", uri: "products", action: ctrl + "@store"},
			{method: "GET", uri: "products/{}", action: ctrl + "@show"},
			{method: "GET", uri: "products/{}/edit", action: ctrl + "@edit"},
			{method: "PUT", uri: "products/{}", action: ctrl + "@update"},
		}},
		{"Route::prefix('x')->group", []backRoute{
			{method: "GET", uri: "admin/orders", action: ctrl + "@index"},
		}},
		{"Route::group(['prefix'=>'x'], ...)", []backRoute{
			{method: "PUT", uri: "v1/orders/{}", action: ctrl + "@update"},
		}},
		{"Route::match with two verbs", []backRoute{
			{method: "PUT", uri: "drafts/{}", action: ctrl + "@update"},
			{method: "POST", uri: "drafts/{}", action: ctrl + "@update"},
		}},
		{"Route::match with one verb as a string", []backRoute{
			{method: "PATCH", uri: "drafts/{}/send", action: ctrl + "@update"},
		}},
		{"Route::controller(X::class)->group with string methods", []backRoute{
			{method: "GET", uri: "shipments", action: ctrl + "@index"},
			{method: "DELETE", uri: "shipments/{}", action: ctrl + "@destroy"},
		}},
	}
	got := map[backRoute]bool{}
	for _, r := range (laravelStd{}).Routes(files, fsx.Lines{}) {
		got[backRoute{method: r.method, uri: r.uri, action: r.action}] = true
	}
	total := 0
	for _, f := range forms {
		total += len(f.want)
		for _, w := range f.want {
			if !got[w] {
				t.Errorf("%s: missing %s %s %s", f.form, w.method, w.uri, w.action)
			}
		}
	}
	if len(got) != total {
		t.Errorf("got %d routes, want %d: %v", len(got), total, got)
	}
}

func TestLaravelStdMapBackReachesTheControllerAndModel(t *testing.T) {
	out, err := code(t, stdTool(), "map_back", map[string]any{"query": "orders"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"api POST orders -> OrderController@store",
		"app/Http/Controllers/OrderController.php:",
		"model app/Models/Order.php -> table orders",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
}

func TestLaravelStdContractReadsStoreOrderRequest(t *testing.T) {
	out, err := code(t, stdTool(), "contract", map[string]any{"endpoint": "POST /api/orders"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"contract POST orders -> OrderController@store",
		"app/Http/Controllers/OrderController.php:",
		"StoreOrderRequest.php: 2 keys, 2 required",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
}

func TestLaravelStdIsForcedByEnv(t *testing.T) {
	t.Setenv("WEBSCOPE_STACK", "laravel-std/generic")
	c := &Tool{Src: &db.Source{}, Backend: filepath.Join("testdata", "stacks", "laravel-plain")}
	if s := c.stack(); s.Back.Name() != "laravel-std" {
		t.Errorf("forced backend answers through %s", s.Back.Name())
	}
}

func TestAdapterLaravelStdNamedMethodRoute(t *testing.T) {
	if !methodCall.MatchString("Route::get('/x', 'index')->name('x');") {
		t.Fatal("a controller-group route with ->name() is not read")
	}
}

func TestMapBackReadsAMethodAndAPathOutsideAPI(t *testing.T) {
	cases := []struct {
		stack, query, want, not string
	}{
		{"laravel-std", "GET /orders", "api GET orders -> OrderController@index", "api POST orders"},
		{"laravel-std", "get http://localhost:8000/orders?page=2", "api GET orders -> OrderController@index", "api POST orders"},
		{"laravel-std", "GET /orders/", "api GET orders -> OrderController@index", "api POST orders"},
		{"laravel-std", "GET /", "no module or route contains «GET /»", "api "},
		{"laravel-std", "GET http://localhost:8000/api", "no module or route contains «GET http://localhost:8000/api»", "no route matches"},
		{"dotnet", "GET /health", "api ANY health -> ", "no route matches"},
	}
	for _, c := range cases {
		tool := &Tool{Src: &db.Source{}, Backend: filepath.Join("testdata", "stacks", c.stack)}
		out, err := code(t, tool, "map_back", map[string]any{"query": c.query})
		if err != nil {
			t.Fatalf("%s %q: %v", c.stack, c.query, err)
		}
		if !strings.Contains(out, c.want) || strings.Contains(out, c.not) {
			t.Errorf("%s %q: want %q and not %q:\n%s", c.stack, c.query, c.want, c.not, out)
		}
	}
}
