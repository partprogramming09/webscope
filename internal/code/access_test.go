package code

import (
	"strings"
	"testing"
)

const accessHead = "<?php\nnamespace App\\Modules\\Sales\\Orders\\Controllers;\nuse App\\Modules\\Sales\\Orders\\Requests\\SaveRequest;\nuse App\\Modules\\Sales\\Orders\\Services\\OrderService;\n"

// accessTree is a small modular Laravel whose controller, routes and provider the cases replace.
func accessTree(t *testing.T, over map[string]string) *Tool {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"artisan": "",
		"bootstrap/app.php": `<?php
use App\Http\Middleware\CheckPermission;
use App\Http\Middleware\ApiEnabled;
return Application::configure()->withMiddleware(function ($middleware) {
    $middleware->api(append: [\App\Http\Middleware\Locale::class]);
    $middleware->alias(['screen' => CheckPermission::class, 'enabled' => ApiEnabled::class, 'tagged' => \App\Http\Middleware\Locale::class]);
});`,
		"app/Http/Middleware/CheckPermission.php":                   "<?php\nnamespace App\\Http\\Middleware;\nclass CheckPermission { function handle($r, $n, $s) { if (!$x) { abort(403); } return $n($r); } }",
		"app/Http/Middleware/ApiEnabled.php":                        "<?php\nnamespace App\\Http\\Middleware;\nclass ApiEnabled { function handle($r, $n) { if (!$x) { abort(403); } return $n($r); } }",
		"app/Http/Middleware/StaffOnly.php":                         "<?php\nnamespace App\\Http\\Middleware;\nclass StaffOnly { function handle($r, $n) { abort_unless($r->user()->staff, 403); return $n($r); } }",
		"app/Http/Middleware/Locale.php":                            "<?php\nnamespace App\\Http\\Middleware;\nclass Locale { function handle($r, $n) { return $n($r); } }",
		"app/Modules/Sales/Orders/OrdersServiceProvider.php":        `<?php Route::prefix('api')->middleware(['api', 'auth:sanctum', 'enabled'])->group(module_path('Sales/Orders', 'Routes/api.php'));`,
		"app/Modules/Sales/Orders/Routes/api.php":                   "<?php\nuse App\\Modules\\Sales\\Orders\\Controllers\\OrdersController;\nRoute::delete('orders/{order}', [OrdersController::class, 'destroy']);\n",
		"app/Modules/Sales/Orders/Controllers/OrdersController.php": accessHead + "class OrdersController { public function destroy($id) { return 1; } }",
		"app/Modules/Sales/Orders/Requests/SaveRequest.php":         "<?php\nnamespace App\\Modules\\Sales\\Orders\\Requests;\nclass SaveRequest { public function authorize(): bool { return true; } }",
		"app/Modules/Sales/Orders/Services/OrderService.php":        "<?php\nnamespace App\\Modules\\Sales\\Orders\\Services;\nclass OrderService { function plain() { return 1; } function guarded() { $this->gate(); } function gate() { if (! $this->user->hasPermission('X')) { return; } } function closed() { abort(403, 'closed'); } function syncPermissions() { return 1; } }",
	}
	for k, v := range over {
		files[k] = v
	}
	writeTree(t, root, files)
	return &Tool{Backend: root}
}

func TestAccessPutsEachEndpointInItsGroup(t *testing.T) {
	const (
		ctl      = "app/Modules/Sales/Orders/Controllers/OrdersController.php"
		provider = "app/Modules/Sales/Orders/OrdersServiceProvider.php"
		routes   = "app/Modules/Sales/Orders/Routes/api.php"
		request  = "app/Modules/Sales/Orders/Requests/SaveRequest.php"
	)
	class := func(body string) string {
		return accessHead + "class OrdersController {\n public function __construct(private OrderService $orders) {}\n" + body + "\n}"
	}
	static := func(entries string) string {
		return class("public static function middleware(): array { return [" + entries + "]; }\n public function destroy($id) { return 1; }")
	}
	action := func(body string) string { return class("public function destroy($id) { " + body + " }") }
	route := func(r string) string {
		return "<?php\nuse App\\Modules\\Sales\\Orders\\Controllers\\OrdersController;\n" + r
	}
	const plain = "Route::delete('orders/{order}', [OrdersController::class, 'destroy'])"
	login, none, part, forbid, ok := accessTitles[noPermission], accessTitles[noLogin], accessTitles[unreadPart], accessTitles[only403], accessTitles[hasPermission]
	for name, c := range map[string]struct {
		file, text, group, note string
	}{
		"only the login of the provider": {ctl, action("return 1;"), login, ""},
		"no login at all":                {provider, `<?php Route::middleware(['api'])->group(module_path('Sales/Orders', 'Routes/api.php'));`, none, ""},
		"a signature instead of a login": {provider, `<?php Route::middleware(['api', 'enabled'])->group(base_path('app/Modules/Sales/Orders/Routes/api.php'));`, none, "also enabled"},
		"the login in the route file":    {provider, `<?php $this->loadRoutesFrom(__DIR__.'/Routes/api.php');`, none, ""},

		"static middleware for this method":       {ctl, static("(new Middleware('screen:ORDERS,DEL'))->only(['destroy'])"), ok, "screen:ORDERS,DEL"},
		"static middleware with a named argument": {ctl, static("new Middleware('permission:orders.delete', only: ['destroy'])"), ok, "permission:orders.delete"},
		"static middleware for all":               {ctl, static("'screen:ORDERS'"), ok, "screen:ORDERS"},
		"static middleware for another method":    {ctl, static("(new Middleware('screen:ORDERS,INS'))->only(['store'])"), login, ""},
		"static middleware except this one":       {ctl, static("(new Middleware('screen:ORDERS'))->except(['destroy'])"), login, ""},
		"a closure as middleware":                 {ctl, static("fn ($r, $next) => $next($r)"), part, "closure"},
		"a middleware list that is built":         {ctl, class("public static function middleware(): array { return array_merge(parent::middleware(), []); }\n public function destroy($id) {}"), part, "middleware() of"},
		"a parameter does not make a permission":  {ctl, static("'tagged:x'"), login, "also tagged:x"},
		"constructor middleware":                  {ctl, accessHead + "class OrdersController { function __construct() { $this->middleware('can:delete,order')->only('destroy'); } function destroy() {} }", ok, "can:delete,order"},
		"constructor middleware of another":       {ctl, accessHead + "class OrdersController { function __construct() { $this->middleware('can:create', ['only' => ['store']]); } function destroy() {} }", login, ""},
		"authorizeResource":                       {ctl, accessHead + "class OrdersController { function __construct() { $this->authorizeResource(Order::class); } function destroy() {} }", ok, "authorizeResource"},
		"an attribute on the method":              {ctl, accessHead + "class OrdersController { #[Authorize('delete', 'order')]\n public function destroy() {} }", ok, "can:delete,order"},
		"an attribute on another method":          {ctl, accessHead + "class OrdersController { #[Authorize('create')]\n public function store() {}\n public function destroy() {} }", login, ""},

		"authorize in the method":            {ctl, action("$this->authorize('delete', $id);"), ok, "authorize()"},
		"a gate in the method":               {ctl, action("Gate::authorize('delete');"), ok, "Gate::authorize()"},
		"a check two calls away":             {ctl, action("return $this->orders->guarded();"), ok, "OrderService.php"},
		"a check in a comment":               {ctl, action("// $this->authorize('delete');\n return 1;"), login, ""},
		"saving permissions is not asking":   {ctl, action("return $this->orders->syncPermissions();"), login, ""},
		"a 403 that may be a business rule":  {ctl, action("return $this->orders->closed();"), forbid, "OrderService.php"},
		"a FormRequest that lets everybody":  {ctl, class("public function destroy(SaveRequest $r) { return 1; }"), login, ""},
		"the controller file does not exist": {ctl, "<?php", login, "the method is not in it"},

		"the permission on the route":     {routes, route(plain + "->middleware('screen:ORDERS,DEL');"), ok, "screen:ORDERS,DEL"},
		"can on the route":                {routes, route(plain + "->can('delete', 'order');"), ok, "can:delete,order"},
		"the permission on a group":       {routes, route("Route::middleware(['screen:ORDERS'])->group(function () {\n" + plain + ";\n});"), ok, "screen:ORDERS"},
		"a group that closed before":      {routes, route("Route::middleware(['screen:ORDERS'])->group(function () {\n});\n" + plain + ";"), login, ""},
		"a group with an array":           {routes, route("Route::group(['middleware' => ['screen:ORDERS']], function () {\n" + plain + ";\n});"), ok, "screen:ORDERS"},
		"a class with its parameter":      {routes, route("use App\\Http\\Middleware\\CheckPermission;\n" + plain + "->middleware(CheckPermission::class.':ORDERS');"), ok, "CheckPermission:ORDERS"},
		"a class that looks at the user":  {routes, route(plain + "->middleware(\\App\\Http\\Middleware\\StaffOnly::class);"), ok, "StaffOnly"},
		"a class that looks at a setting": {routes, route(plain + "->middleware(\\App\\Http\\Middleware\\ApiEnabled::class);"), login, "also ApiEnabled"},
		"a permission built at run time":  {routes, route(plain + "->middleware('can:'.$x);"), ok, "can:…"},
		"a middleware in a variable":      {routes, route(plain + "->middleware($guards);"), part, "$guards"},
		"the login taken off":             {routes, route(plain + "->withoutMiddleware('auth:sanctum');"), none, "withoutMiddleware auth:sanctum"},
		"another middleware taken off":    {routes, route(plain + "->withoutMiddleware('enabled');"), login, "withoutMiddleware enabled"},
		"the token must hold the ability": {routes, route(plain + "->middleware('abilities:portal');"), ok, "abilities:portal"},
		"any ability is no permission":    {routes, route(plain + "->middleware('abilities:*');"), login, "also abilities:*"},

		"nothing loads the file":          {provider, "<?php", part, "what loads"},
		"loaded through a variable":       {provider, `<?php Route::middleware('api')->group($file);`, part, "what loads"},
		"the group of the kernel logs in": {"bootstrap/app.php", "<?php\n$middleware->api(prepend: [\\App\\Http\\Middleware\\Authenticate::class]);\n$middleware->alias([]);", login, ""},
		"a provider inside a group":       {provider, "<?php Route::middleware(['auth', 'screen:ALL'])->group(function () { Route::prefix('api')->group(module_path('Sales/Orders', '/Routes/api.php')); });", ok, "screen:ALL"},
		"a request that asks":             {request, "", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			over := map[string]string{c.file: c.text}
			if name == "a request that asks" {
				over = map[string]string{ctl: class("public function destroy(SaveRequest $r) { return 1; }"), request: "<?php\nnamespace App\\Modules\\Sales\\Orders\\Requests;\nclass SaveRequest { public function authorize(): bool { return $this->user()->isAdmin; } }"}
				c.group, c.note = ok, "authorize() of SaveRequest"
			}
			if name == "the group of the kernel logs in" {
				over[provider] = `<?php Route::middleware('api')->group(module_path('Sales/Orders', 'Routes/api.php'));`
			}
			out, err := accessTree(t, over).access(map[string]any{"module": "orders"})
			if err != nil {
				t.Fatal(err)
			}
			_, rest, found := strings.Cut(out, "## "+c.group+": 1 (1 write)\nDELETE orders/{} -> OrdersController@destroy")
			if !found || strings.Count(out, "\n## ") != 1 {
				t.Fatalf("want the group %q alone:\n%s", c.group, out)
			}
			if !strings.Contains(rest, c.note) || c.note == "" && strings.Contains(rest, "[") {
				t.Errorf("want the note %q:\n%s", c.note, out)
			}
		})
	}
}

func TestAccessOfAWholeBackendTheFrontAndTheLimits(t *testing.T) {
	c := accessTree(t, map[string]string{
		"app/Modules/Sales/Orders/Routes/api.php": "<?php\nuse App\\Modules\\Sales\\Orders\\Controllers\\OrdersController;\nRoute::delete('orders/{order}', [OrdersController::class, 'destroy']);\n// Route::delete('old', [OrdersController::class, 'destroy']);\nRoute::get('orders/ping', function () { return 1; });\nRoute::get('orders', [OrdersController::class, 'index']);\n",
	})
	c.Front = t.TempDir()
	writeTree(t, c.Front, map[string]string{
		"package.json":                                      `{"dependencies":{"vue":"3"}}`,
		"src/modules/sales/orders/routes.ts":                "export default [{ path: '/orders', component: () => import('./views/OrdersView.vue') }]",
		"src/modules/sales/orders/views/OrdersView.vue":     "<template><v-btn v-if=\"can('DEL', 'ORDERS')\" @click=\"x\" /></template><script setup>\nimport { useOrders } from '../composables/useOrders'\n</script>",
		"src/modules/sales/orders/composables/useOrders.ts": "export const del = (id: number) => axios.delete(`/api/orders/${id}`)\n",
	})
	ask := func(m string) string {
		t.Helper()
		out, err := c.access(map[string]any{"module": m})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := ask("orders")
	for _, want := range []string{"2 endpoints", "## login, no permission seen: 2 (1 write)", "can(DEL,ORDERS), and calls: DELETE orders/{}", "group api also runs: Locale", "1 routes of these files answer with a closure", "OrdersServiceProvider.php:1, middleware: api, auth:sanctum, enabled"} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
	}
	if strings.Index(out, "DELETE orders") > strings.Index(out, "GET orders") {
		t.Errorf("a write goes first:\n%s", out)
	}
	hook := accessTree(t, map[string]string{
		"app/Modules/Sales/Orders/OrdersServiceProvider.php":        `<?php Route::middleware('api')->group(module_path('Sales/Orders', 'Routes/api.php'));`,
		"app/Modules/Sales/Orders/Controllers/OrdersController.php": accessHead + "class OrdersController { public function destroy($r) { if (! hash_equals($a, $b)) { return 0; } } }",
	})
	if out, _ := hook.access(map[string]any{"module": "orders"}); !strings.Contains(out, "OrdersController@destroy:5  [a hash or a signature is compared at app/") {
		t.Errorf("a webhook with a signature says so:\n%s", out)
	}
	if out := ask("GET /api/orders"); !strings.Contains(out, "1 endpoints") {
		t.Errorf("a request names one endpoint:\n%s", out)
	}
	if out := ask(""); !strings.Contains(out, "Sales/Orders\t2\t1\t0\t2\t0\t0\t0") {
		t.Errorf("one line per module:\n%s", out)
	}
	if out := ask("zebra"); !strings.Contains(out, "no route of the backend contains") {
		t.Error(out)
	}
	if _, err := (&Tool{Backend: "testdata/stacks/express"}).access(nil); err == nil || !strings.Contains(err.Error(), "Laravel only") {
		t.Errorf("another stack: %v", err)
	}
	std, err := (&Tool{Backend: "testdata/stacks/laravel-std"}).access(map[string]any{"module": "orders"})
	if err != nil || !strings.Contains(std, "what loads routes/api.php was not found") {
		t.Errorf("a file nobody loads accuses nobody: %v\n%s", err, std)
	}
}
