package code

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/partprogramming09/webscope/internal/input"
)

func genTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestGenericBackRoutes(t *testing.T) {
	cases := []struct {
		name, file, body string
		want             []string
	}{
		{"express", "src/users.js", "router.get('/api/users/:id', h)\napp.post(\"/api/users\", h)\n", []string{"GET users/{}", "POST users"}},
		{"nest", "src/cats.controller.ts", "@Controller('cats')\nclass C {\n  @Get(':id')\n  one() {}\n  @Post()\n  add() {}\n}\n", []string{"GET cats/{}", "POST cats"}},
		{"fastapi", "app/main.py", "@app.get(\"/items/{item_id}\")\n@router.post('/items')\n", []string{"GET items/{}", "POST items"}},
		{"flask", "app.py", "@app.route('/ping', methods=['POST'])\n@app.route('/ping/all')\n", []string{"POST ping", "GET ping/all"}},
		{"django", "shop/urls.py", "urlpatterns = [path('orders/<int:pk>/', v)]\n", []string{"ANY orders/{}"}},
		{"spring", "src/UserController.java", "@RequestMapping(\"/users\")\nclass U {\n  @GetMapping(\"/{}\")\n  void one() {}\n  @DeleteMapping\n  void del() {}\n}\n", []string{"GET users/{}", "DELETE users"}},
		{"dotnet", "Controllers/OrdersController.cs", "[Route(\"orders\")]\nclass O {\n  [HttpGet(\"{}\")]\n  void One() {}\n}\n", []string{"GET orders/{}"}},
		{"laravel-plain", "routes/web.php", "Route::get('/status', fn() => 1);\n", []string{"GET status"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := genTree(t, map[string]string{c.file: c.body})
			t.Setenv("WEBSCOPE_STACK", "generic/generic")
			out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": strings.Fields(c.want[0])[1][:3]})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, "estimate") {
				t.Errorf("header does not say estimate:\n%s", out)
			}
			for _, w := range c.want {
				line := "api " + w + " ->"
				if !strings.Contains(out, line) {
					t.Errorf("missing %q in:\n%s", line, out)
				}
			}
			for _, l := range strings.Split(out, "\n") {
				if strings.HasPrefix(l, "api ") && !strings.Contains(l, "(estimate)") {
					t.Errorf("api line without (estimate): %s", l)
				}
			}
		})
	}
}

func TestGenericFrontCalls(t *testing.T) {
	root := genTree(t, map[string]string{
		"src/shop/api.ts":    "const http = axios.create({baseURL: '/api'})\nhttp.get<X>('/api/orders/1')\naxios.post(`${BASE}/api/orders`, b)\nfetch('/api/ping', {method: 'DELETE'})\nfetch('/api/plain')\n",
		"src/shop/routes.ts": "export const routes = [{ path: '/orders', component: Orders }]\n",
	})
	t.Setenv("WEBSCOPE_STACK", "generic/generic")
	out, err := (&Tool{Front: root}).mapFront(map[string]any{"module": "shop"})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"api GET /api/orders/1  src/shop/api.ts:2 (estimate)", "api POST /api/orders  src/shop/api.ts:3 (estimate)", "api DELETE /api/ping", "api GET /api/plain", "route /orders", "estimate"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in:\n%s", w, out)
		}
	}
}

func TestGenericGateForExactActions(t *testing.T) {
	root := genTree(t, map[string]string{"package.json": `{"dependencies":{"express":"4"}}`})
	for _, action := range []string{"contract", "flows", "cases"} {
		_, err := (&Tool{Backend: root, Front: root}).do(context.Background(), input.Args{Action: action, Args: map[string]any{"endpoint": "x", "module": "x"}})
		if err == nil || !strings.Contains(err.Error(), action+" needs an exact adapter; detected generic/generic") || !strings.Contains(err.Error(), ". Next: map / map_back") {
			t.Errorf("%s: got %v", action, err)
		}
	}
}
