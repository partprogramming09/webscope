package code

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const vueStdRoot = "testdata/stacks/vue-std"

// callHeads turns the "VERB url  file:line" lines of a module into "VERB url".
func callHeads(m *frontModule) []string {
	var out []string
	for _, c := range m.calls {
		head, _, _ := strings.Cut(c, "  ")
		out = append(out, head)
	}
	return out
}

func TestFrontCalls(t *testing.T) {
	cases := []struct {
		name, body string
		want       []string
	}{
		{"axios baseURL", "const x = axios.create({ baseURL: '/api/v1' })\nx.get('/orders')\n", []string{"GET /api/v1/orders"}},
		{"axios baseURL already in the URL", "const x = axios.create({ baseURL: '/api' })\nx.get('/api/orders')\n", []string{"GET /api/orders"}},
		{"axios baseURL in a variable", "const base = '/api'\nconst x = axios.create({ baseURL: base })\nx.get('/orders')\n", []string{"GET /orders"}},
		{"one baseURL per instance", "const a = axios.create({ baseURL: '/a' })\nconst b = axios.create({ baseURL: '/b' })\na.get('/x')\nb.get('/x')\n", []string{"GET /a/x", "GET /b/x"}},
		{"ky", "ky.get('/api/orders/1')\nky.post('/api/orders', {json: {}})\n", []string{"GET /api/orders/1", "POST /api/orders"}},
		{"ky.create with prefixUrl", "const api = ky.create({ prefixUrl: '/api/v1' })\napi.get('orders')\n", []string{"GET /api/v1/orders"}},
		{"ky.extend with prefixUrl", "const api = ky.extend({ prefixUrl: '/api' })\napi.delete('orders/1')\n", []string{"DELETE /api/orders/1"}},
		{"a URL built with +", "axios.put('orders/' + id + '/close')\nhttp.get(`orders/${id}` + '/items')\n", []string{"PUT orders/${id}/close", "GET orders/${id}/items"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, h := range scanCalls(map[string]string{"a.ts": c.body})(c.body) {
				got = append(got, h.verb+" "+h.url)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestAdapter(t *testing.T) {
	cases := []struct {
		name, dir, module, call string
		want                    []string
	}{
		{"react", "react", "orders", "GET /api/orders", []string{
			"orders /orders -> OrdersPage",
			"orders /orders/:id -> OrderPage",
			"clients /clients -> ClientsPage",
		}},
		{"next", "next", "orders", "GET /api/orders", []string{
			"orders /orders -> app/orders/page.tsx",
			"orders /orders/{id} -> app/orders/[id]/page.tsx",
			"cart /cart -> app/(shop)/cart/page.tsx",
			"about /about -> pages/about.tsx",
		}},
		{"nuxt", "nuxt", "orders", "GET /api/orders", []string{
			"home / -> pages/index.vue",
			"orders /orders/{id} -> pages/orders/[id].vue",
		}},
		{"angular", "angular", "orders", "GET /orders", []string{
			"home / -> HomeComponent",
			"orders orders -> -",
			"clients clients -> ClientsComponent",
			"orders /orders -> OrdersComponent",
			"orders /orders/:id -> OrderComponent",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := filepath.Join("testdata", "stacks", c.dir)
			mods, names, err := (&Tool{Front: root}).stack().Front.Modules(root)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, n := range names {
				for _, r := range mods[n].routes {
					got = append(got, n+" "+r.path+" -> "+r.view)
					if strings.HasPrefix(r.view, "pages/api/") || strings.Contains(r.path, "(") {
						t.Errorf("not a screen: %s %s", r.path, r.view)
					}
				}
			}
			want := slices.Clone(c.want)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("routes %v, want %v", got, want)
			}
			if heads := callHeads(mods[c.module]); !slices.Contains(heads, c.call) {
				t.Errorf("%s: lacks call %q in %v", c.module, c.call, heads)
			}
		})
	}
}

func TestAdapterVueStdRoutes(t *testing.T) {
	for _, c := range []struct{ path, module string }{
		{"/orders", "orders"}, {"/orders/:id", "orders"}, {"/clients", "clients"}, {"/", "home"},
		{"/{id}", "home"}, {"/(shop)/cart", "cart"}, {"/{id}/orders", "orders"},
	} {
		if got := routeModule(c.path); got != c.module {
			t.Errorf("%s: module %q, want %q", c.path, got, c.module)
		}
	}
	mods, names, err := (vueStd{}).Modules(vueStdRoot)
	if err != nil {
		t.Fatal(err)
	}
	for module, want := range map[string][]string{"orders": {"/orders", "/orders/:id"}, "clients": {"/clients"}} {
		m := mods[module]
		if m == nil {
			t.Fatalf("no module %q in %v", module, names)
		}
		var got []string
		for _, r := range m.routes {
			got = append(got, r.path)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: routes %v, want %v", module, got, want)
		}
	}
	if r := mods["orders"].routes[0]; r.name != "orders" || r.view != "../views/OrdersView.vue" {
		t.Errorf("first order route: %+v", r)
	}
}

func TestAdapterVueStdCallsGoToTheModuleOfTheFileOrTheURL(t *testing.T) {
	mods, _, err := (vueStd{}).Modules(vueStdRoot)
	if err != nil {
		t.Fatal(err)
	}
	for module, want := range map[string][]string{
		"orders":  {"POST /api/orders", "GET /api/orders/1"},
		"clients": {"GET /api/clients"},
		"shared":  {"GET /api/health"},
	} {
		got := callHeads(mods[module])
		for _, w := range want {
			if !slices.Contains(got, w) {
				t.Errorf("%s: lacks %q in %v", module, w, got)
			}
		}
		if len(got) != len(want) {
			t.Errorf("%s: got %v, want %v", module, got, want)
		}
	}
	if got := callHeads(mods["orders"]); slices.Contains(got, "GET /api/clients") || slices.Contains(got, "GET /api/health") {
		t.Errorf("orders got calls of other modules: %v", got)
	}
}

func TestAdapterVueStdComposablesAndStores(t *testing.T) {
	mods, _, err := (vueStd{}).Modules(vueStdRoot)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(mods["orders"].composables, "src/composables/useOrders.js") {
		t.Errorf("orders composables: %v", mods["orders"].composables)
	}
	if !slices.Contains(mods["orders"].stores, "src/stores/useOrders.js") {
		t.Errorf("orders stores: %v", mods["orders"].stores)
	}
	if !slices.Contains(mods["shared"].stores, "src/stores/useAuth.js") {
		t.Errorf("shared stores: %v", mods["shared"].stores)
	}
}

func TestAdapterVueStdMapListsTheRouteAndItsCalls(t *testing.T) {
	out, err := code(t, &Tool{Front: vueStdRoot}, "map", map[string]any{"module": "orders"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## orders", "route /orders (orders) -> ../views/OrdersView.vue", "api POST /api/orders", "api GET /api/orders/1",
		"composable src/composables/useOrders.js", "store src/stores/useOrders.js",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "GET /api/clients") || strings.Contains(out, "GET /api/health") {
		t.Errorf("orders shows calls of other modules:\n%s", out)
	}
}

func TestAdapterVueStdModuleFolderWithoutRoute(t *testing.T) {
	cases := []struct{ rel, url, want string }{
		{"src/runtime/modules/leads/api/leadApi.ts", "/leads", "leads"},
		{"src/modules/x.ts", "/x", "shared"},
		{"src/api/http.ts", "/ping", "shared"},
		{"src/views/OrdersView.vue", "/api/orders", "orders"},
	}
	for _, c := range cases {
		if got := moduleOf(c.rel, c.url, []string{"orders", "shared"}); got != c.want {
			t.Errorf("moduleOf(%q, %q) = %q, want %q", c.rel, c.url, got, c.want)
		}
	}
}

func TestAdapterReviewEdges(t *testing.T) {
	routes := func(rs []frontRoute) []string {
		var out []string
		for _, r := range rs {
			out = append(out, r.path+" "+r.view)
		}
		return out
	}
	cases := []struct {
		name string
		got  []string
		want []string
	}{
		{"react parent with children", routes(reactRoutes("a.jsx", "createBrowserRouter([{ path: '/', element: <Root />, children: [{ path: 'orders', element: <O /> }] }])")), []string{"/ Root", "orders O"}},
		{"react element before path", routes(reactRoutes("a.jsx", `<Route element={<Orders />} path="/orders" />`)), []string{"/orders Orders"}},
	}
	src := "const x = axios.create({ headers: { a: 1 }, baseURL: '/api' })\nconst y = axios.create({ timeout: 1 })\nconst z = axios.create({ baseURL: '/v1' })\nx.get('/orders')\ny.get('/a')\nz.get('v1/b')"
	var heads []string
	for _, c := range scanCalls(map[string]string{"a": src})(src) {
		heads = append(heads, c.verb+" "+c.url)
	}
	cases = append(cases, struct {
		name string
		got  []string
		want []string
	}{"baseURL after nested object, no semicolons, no double prefix", heads, []string{"GET /api/orders", "GET /a", "GET v1/b"}})
	for _, c := range cases {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
}

func TestAdapterNextAppAtRootBesideSrc(t *testing.T) {
	d := t.TempDir()
	for p, s := range map[string]string{"app/orders/page.tsx": "x", "src/lib/a.ts": "x"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(d, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mods, _, err := nextStd{}.Modules(d)
	if err != nil || mods["orders"] == nil || len(mods["orders"].routes) != 1 || mods["orders"].routes[0].view != "app/orders/page.tsx" {
		t.Fatalf("orders module = %+v, err %v", mods["orders"], err)
	}
}
