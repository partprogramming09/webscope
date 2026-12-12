package code

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/partprogramming09/webscope/internal/fsx"
)

func TestPyMapBackFixtures(t *testing.T) {
	cases := []struct {
		name    string
		dir     string
		query   string
		adapter string
		want    []string
		forbid  []string
	}{
		{
			name:    "django",
			dir:     filepath.Join("testdata", "stacks", "django"),
			query:   "orders",
			adapter: "django adapter",
			want: []string{
				"api GET orders -> orders/urls.py:11 views.list_orders",
				"api ANY orders/create -> orders/urls.py:12 views.create_order",
				"api GET orders/{} -> orders/urls.py:13 OrderDetailView.get",
				"api DELETE orders/{} -> orders/urls.py:13 OrderDetailView.delete",
				"api GET drf-orders -> orders/urls.py:7 OrderViewSet",
				"api POST drf-orders -> orders/urls.py:7 OrderViewSet",
				"api DELETE drf-orders/{} -> orders/urls.py:7 OrderViewSet",
				"  tables: orders, orders_orderitem",
			},
		},
		{
			name:    "django readonly viewset",
			dir:     filepath.Join("testdata", "stacks", "django"),
			query:   "audits",
			adapter: "django adapter",
			want: []string{
				"api GET audits -> orders/urls.py:8 AuditViewSet",
				"api GET audits/{} -> orders/urls.py:8 AuditViewSet",
			},
			forbid: []string{"api POST audits", "api DELETE audits"},
		},
		{
			name:    "fastapi",
			dir:     filepath.Join("testdata", "stacks", "fastapi"),
			query:   "orders",
			adapter: "fastapi adapter",
			want: []string{
				"api GET orders -> app/routers/orders.py:8 list_orders",
				"api GET orders/{} -> app/routers/orders.py:13 get_order",
				"api POST orders -> app/routers/orders.py:18 create_order",
				"  tables: orders",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := (&Tool{Backend: tc.dir}).mapBack(map[string]any{"query": tc.query})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, tc.adapter) {
				t.Errorf("missing adapter %q in:\n%s", tc.adapter, out)
			}
			if strings.Contains(out, "(estimate)") {
				t.Errorf("exact adapter must not print (estimate):\n%s", out)
			}
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q in:\n%s", w, out)
				}
			}
			for _, f := range tc.forbid {
				if strings.Contains(out, f) {
					t.Errorf("unexpected %q in:\n%s", f, out)
				}
			}
		})
	}
}

func TestPyBackEdgeCases(t *testing.T) {
	t.Run("include outside backend is never resolved", func(t *testing.T) {
		outer := t.TempDir()
		if err := os.WriteFile(filepath.Join(outer, "secret.py"), []byte("from django.urls import path\nurlpatterns = [path('leaked/', secret_fn)]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		back := filepath.Join(outer, "app")
		if err := os.MkdirAll(back, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(back, "manage.py"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(back, "urls.py"), []byte("from django.urls import include, path\nurlpatterns = [path('s/', include('..secret')), path('health/', ok)]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := (&Tool{Backend: back}).mapBack(map[string]any{"query": "leaked"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "api ANY") {
			t.Errorf("resolved include outside backend:\n%s", out)
		}
		outHealth, err := (&Tool{Backend: back}).mapBack(map[string]any{"query": "health"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(outHealth, "api ANY health -> urls.py:2 ok") {
			t.Errorf("missing health route:\n%s", outHealth)
		}
	})

	t.Run("include cycle terminates", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"manage.py": "",
			"a/urls.py": "from django.urls import include, path\nurlpatterns = [path('ping/', ping), path('b/', include('b.urls'))]\n",
			"b/urls.py": "from django.urls import include, path\nurlpatterns = [path('pong/', pong), path('a/', include('a.urls'))]\n",
		})
		out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "p"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "api ANY ping") || !strings.Contains(out, "api ANY b/pong") {
			t.Errorf("missing routes in cycle test:\n%s", out)
		}
	})

	t.Run("huge file over MaxBytes is skipped", func(t *testing.T) {
		huge := strings.Repeat("# padding\n", int(fsx.MaxBytes/10)+100) + "@router.get('/huge')\ndef huge(): pass\n"
		root := genTree(t, map[string]string{
			"requirements.txt": "fastapi==0.115.0\n",
			"app/huge.py":      huge,
			"app/ok.py":        "from fastapi import APIRouter\nrouter = APIRouter()\n@router.get('/ok')\ndef ok(): pass\n",
		})
		out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "huge"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "api GET huge") {
			t.Errorf("huge file should have been skipped:\n%s", out)
		}
	})

	t.Run("weird regex in re_path does not crash", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"manage.py": "",
			"urls.py":   "from django.urls import re_path\nurlpatterns = [re_path(r'^items/(?P<slug>[a-z0-9_-]+)/([0-9]+)$', show_item)]\n",
		})
		out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "items"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "api ANY items/{}/{} -> urls.py:2 show_item") {
			t.Errorf("unexpected re_path output:\n%s", out)
		}
	})

	t.Run("route cap emits notice", func(t *testing.T) {
		var sb strings.Builder
		sb.WriteString("from fastapi import APIRouter\nrouter = APIRouter()\n")
		for i := 0; i < maxPyRoutes+5; i++ {
			fmt.Fprintf(&sb, "@router.get('/r%d')\ndef h%d(): pass\n", i, i)
		}
		root := genTree(t, map[string]string{
			"pyproject.toml": "dependencies = ['fastapi']\n",
			"app/main.py":    sb.String(),
		})
		out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "r1"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, fmt.Sprintf("route walk stopped at %d routes", maxPyRoutes)) {
			t.Errorf("missing cap notice in:\n%s", out)
		}
	})

	t.Run("consumers matches python column patterns", func(t *testing.T) {
		dir := filepath.Join("testdata", "stacks", "django")
		out, err := (&Tool{Backend: dir}).consumers(map[string]any{"column_only": "status"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "orders/views.py") || !strings.Contains(out, "status='open'") {
			t.Errorf("missing python filter(status=) hit in:\n%s", out)
		}
	})
}

func TestPyContract(t *testing.T) {
	cases := []struct {
		name     string
		dir      string
		endpoint string
		want     []string
		forbid   []string
	}{
		{
			name:     "django DRF explicit serializer",
			dir:      filepath.Join("testdata", "stacks", "django"),
			endpoint: "POST /api/orders/create",
			want: []string{
				"contract ANY orders/create -> views.create_order",
				"rules OrderCreateSerializer  orders/serializers.py: 3 keys, 1 required",
			},
			forbid: []string{"incomplete:"},
		},
		{
			name:     "django DRF ModelSerializer with Meta.fields",
			dir:      filepath.Join("testdata", "stacks", "django"),
			endpoint: "POST /api/drf-orders",
			want: []string{
				"contract POST drf-orders -> OrderViewSet",
				"rules OrderSerializer  orders/serializers.py: 3 keys, 0 required",
				"incomplete:",
			},
		},
		{
			name:     "fastapi pydantic BaseModel with inheritance",
			dir:      filepath.Join("testdata", "stacks", "fastapi"),
			endpoint: "POST /api/orders",
			want: []string{
				"contract POST orders -> create_order",
				"rules OrderIn  app/schemas.py: 4 keys, 1 required",
			},
			forbid: []string{"incomplete:"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := (&Tool{Backend: tc.dir}).contract(map[string]any{"endpoint": tc.endpoint})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q in:\n%s", w, out)
				}
			}
			for _, f := range tc.forbid {
				if strings.Contains(out, f) {
					t.Errorf("unexpected %q in:\n%s", f, out)
				}
			}
		})
	}

	t.Run("serializer not found", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"manage.py": "",
			"urls.py":   "from django.urls import path\nfrom views import V\nurlpatterns = [path('x/', V.as_view())]\n",
			"views.py":  "class V:\n    serializer_class = MissingSerializer\n    def post(self, req): pass\n",
		})
		out, err := (&Tool{Backend: root}).contract(map[string]any{"endpoint": "POST /x"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "rules MissingSerializer (file not found") {
			t.Errorf("expected file not found notice:\n%s", out)
		}
	})

	t.Run("pydantic model imported from outside backend is not resolved", func(t *testing.T) {
		outer := t.TempDir()
		if err := os.WriteFile(filepath.Join(outer, "ext.py"), []byte("from pydantic import BaseModel\nclass ExtIn(BaseModel):\n    secret: str\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		back := filepath.Join(outer, "app")
		if err := os.MkdirAll(back, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(back, "requirements.txt"), []byte("fastapi\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(back, "main.py"), []byte("from fastapi import FastAPI\nfrom ..ext import ExtIn\napp = FastAPI()\n@app.post('/x')\ndef create(body: ExtIn): pass\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := (&Tool{Backend: back}).contract(map[string]any{"endpoint": "POST /x"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "rules ExtIn (file not found") {
			t.Errorf("should not resolve model outside backend:\n%s", out)
		}
	})
}

func TestPyFlowsAndCases(t *testing.T) {
	front := filepath.Join("testdata", "stacks", "vue-std")
	for _, back := range []string{"django", "fastapi"} {
		t.Run(back, func(t *testing.T) {
			tl := &Tool{Backend: filepath.Join("testdata", "stacks", back), Front: front}
			if _, err := tl.flows(map[string]any{"module": "orders"}); err != nil && !strings.Contains(err.Error(), "no ") {
				t.Errorf("flows(%s) unexpected error: %v", back, err)
			}
			if _, err := tl.cases(map[string]any{"module": "orders"}); err != nil && !strings.Contains(err.Error(), "no ") {
				t.Errorf("cases(%s) unexpected error: %v", back, err)
			}
		})
	}
}

// maxHostileWalk bounds a walk over a hostile file; the old quadratic scans took 15s to over 20s without -race, the linear ones about 0.2s,
// so 10s still catches a quadratic scan and leaves room for a loaded CI runner; raceFactor widens it under -race.
const maxHostileWalk = 10 * raceFactor * time.Second

func TestPyReviewFindings(t *testing.T) {
	t.Run("map_back findings", func(t *testing.T) {
		cases := []struct {
			name   string
			files  map[string]string
			query  string
			want   []string
			forbid []string
		}{
			{
				name: "1_fastapi_multiline_decorator",
				files: map[string]string{
					"requirements.txt": "fastapi==0.115.0\n",
					"app/orders.py":    "from fastapi import APIRouter\nrouter = APIRouter(prefix='/v1')\n@router.post(\n    '/orders',\n    response_model=dict,\n)\ndef create_order():\n    return {}\n",
				},
				query: "orders",
				want:  []string{"api POST v1/orders -> app/orders.py:3 create_order"},
			},
			{
				name: "2_django_include_router_urls",
				files: map[string]string{
					"manage.py": "",
					"urls.py":   "from django.urls import include, path\nfrom rest_framework.routers import DefaultRouter\nrouter = DefaultRouter()\nrouter.register('orders', OrderViewSet)\nurlpatterns = [\n    path('x/api/', include(router.urls)),\n    path('v2/', include((router.urls, 'v2'))),\n    path('other/', include(dynamic_urls)),\n]\n",
				},
				query: "orders",
				want: []string{
					"api GET x/api/orders -> urls.py:4 OrderViewSet",
					"api GET x/api/orders/{} -> urls.py:4 OrderViewSet",
					"api GET v2/orders -> urls.py:4 OrderViewSet",
				},
				forbid: []string{"include(router.urls)", "include(dynamic_urls)", "api GET orders ->"},
			},
			{
				name: "3_django_non_router_register_ignored",
				files: map[string]string{
					"manage.py": "",
					"urls.py":   "from django.urls import path\nregistry.register('ghost', fn)\nurlpatterns = [path('real/', fn)]\n",
				},
				query:  "ghost",
				forbid: []string{"api GET ghost", "api POST ghost"},
			},
			{
				name: "7_django_require_method_decorators",
				files: map[string]string{
					"manage.py": "",
					"views.py":  "from django.views.decorators.http import require_POST, require_GET, require_http_methods\n@require_POST\ndef create_item(req): pass\n@require_GET\ndef get_item(req): pass\n@require_http_methods(['GET', 'POST'])\ndef both_item(req): pass\n",
					"urls.py":   "from django.urls import path\nfrom . import views\nurlpatterns = [\n    path('create/', views.create_item),\n    path('get/', views.get_item),\n    path('both/', views.both_item),\n]\n",
				},
				query: "item",
				want: []string{
					"api POST create -> urls.py:4 views.create_item",
					"api GET get -> urls.py:5 views.get_item",
					"api GET both -> urls.py:6 views.both_item",
					"api POST both -> urls.py:6 views.both_item",
				},
				forbid: []string{"api ANY create", "api ANY get", "api ANY both"},
			},
			{
				name: "8_fastapi_include_router_per_variable",
				files: map[string]string{
					"requirements.txt": "fastapi==0.115.0\n",
					"app/routes.py":    "from fastapi import APIRouter\nr1 = APIRouter(prefix='/a')\nr2 = APIRouter(prefix='/b')\n@r1.get('/one')\ndef one(): pass\n@r2.get('/two')\ndef two(): pass\n",
					"app/main.py":      "from fastapi import FastAPI\nfrom app.routes import r1\napp = FastAPI()\napp.include_router(r1, prefix='/v1')\n",
				},
				query:  "o",
				want:   []string{"api GET v1/a/one -> app/routes.py:4 one", "api GET b/two -> app/routes.py:6 two"},
				forbid: []string{"api GET v1/b/two"},
			},
			{
				name: "9_django_drf_generic_views",
				files: map[string]string{
					"manage.py": "",
					"views.py":  "class OrderList(ListCreateAPIView):\n    pass\nclass OrderDetail(RetrieveUpdateDestroyAPIView):\n    pass\n",
					"urls.py":   "from django.urls import path\nfrom .views import OrderList, OrderDetail\nurlpatterns = [\n    path('orders/', OrderList.as_view()),\n    path('orders/<int:pk>/', OrderDetail.as_view()),\n]\n",
				},
				query: "orders",
				want: []string{
					"api GET orders -> urls.py:4 OrderList.get",
					"api POST orders -> urls.py:4 OrderList.post",
					"api GET orders/{} -> urls.py:5 OrderDetail.get",
					"api PUT orders/{} -> urls.py:5 OrderDetail.put",
					"api PATCH orders/{} -> urls.py:5 OrderDetail.patch",
					"api DELETE orders/{} -> urls.py:5 OrderDetail.delete",
				},
				forbid: []string{"api ANY orders"},
			},
			{
				name: "10_py_tables_comments_and_models_pkg",
				files: map[string]string{
					"manage.py":              "",
					"orders/models/order.py": "from django.db import models\nclass Order(models.Model):\n    pass\nclass Ghost(models.Model):\n    pass\n",
					"orders/views.py":        "from orders.models.order import Order, Ghost\n# Ghost.objects.all()\n\"\"\"Ghost.objects.filter()\"\"\"\ndef list_orders(req):\n    return Order.objects.all()\n",
					"orders/urls.py":         "from django.urls import path\nfrom . import views\nurlpatterns = [path('orders/', views.list_orders)]\n",
				},
				query:  "orders",
				want:   []string{"  tables: orders_order"},
				forbid: []string{"models_order", "orders_ghost"},
			},
			{
				name: "12_isPySource_skips_conftest_and_settings",
				files: map[string]string{
					"requirements.txt": "fastapi==0.115.0\n",
					"conftest.py":      "from fastapi import APIRouter\nrouter = APIRouter()\n@router.get('/from-conftest')\ndef f(): pass\n",
					"settings_dev.py":  "from fastapi import APIRouter\nrouter = APIRouter()\n@router.get('/from-settings')\ndef g(): pass\n",
					"app/main.py":      "from fastapi import APIRouter\nrouter = APIRouter()\n@router.get('/ok')\ndef ok(): pass\n",
				},
				query:  "o",
				want:   []string{"api GET ok"},
				forbid: []string{"from-conftest", "from-settings"},
			},
			{
				name: "13_fastapi_skips_docstring_decorators",
				files: map[string]string{
					"requirements.txt": "fastapi==0.115.0\n",
					"app/main.py":      "from fastapi import FastAPI\napp = FastAPI()\n\"\"\"\n@app.get('/ghost-real')\n\"\"\"\n@app.get('/real')\ndef real(): pass\n",
				},
				query:  "real",
				want:   []string{"api GET real -> app/main.py:6 real"},
				forbid: []string{"ghost-real"},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				root := genTree(t, tc.files)
				out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": tc.query})
				if err != nil {
					t.Fatal(err)
				}
				for _, w := range tc.want {
					if !strings.Contains(out, w) {
						t.Errorf("missing %q in:\n%s", w, out)
					}
				}
				for _, f := range tc.forbid {
					if strings.Contains(out, f) {
						t.Errorf("unexpected %q in:\n%s", f, out)
					}
				}
			})
		}
	})

	t.Run("4_dos_caps_under_2s", func(t *testing.T) {
		// (a-i) 300,000 unclosed path( calls in Django urls.py
		rootDJ := genTree(t, map[string]string{
			"manage.py": "",
			"urls.py":   "from django.urls import path\n" + strings.Repeat("path(", 300000),
		})
		start := time.Now()
		if _, err := (&Tool{Backend: rootDJ}).mapBack(map[string]any{"query": "x"}); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(start); d > maxHostileWalk {
			t.Errorf("django 300k unclosed path( took %v, want <%v", d, maxHostileWalk)
		}

		// (a-ii) 100,000 unclosed a.include_router( calls in FastAPI main.py
		rootFA := genTree(t, map[string]string{
			"requirements.txt": "fastapi\n",
			"main.py":          "from fastapi import FastAPI\napp = FastAPI()\n" + strings.Repeat("a.include_router(", 100000),
		})
		start = time.Now()
		if _, err := (&Tool{Backend: rootFA}).mapBack(map[string]any{"query": "x"}); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(start); d > maxHostileWalk {
			t.Errorf("fastapi 100k unclosed include_router( took %v, want <%v", d, maxHostileWalk)
		}

		// (b) 500 imports + 2000 path() calls
		var many strings.Builder
		for i := 0; i < 500; i++ {
			fmt.Fprintf(&many, "from mod_%d import view_%d\n", i, i)
		}
		many.WriteString("urlpatterns = [\n")
		for i := 0; i < 2000; i++ {
			fmt.Fprintf(&many, "    path('r%d/', view_%d),\n", i, i%500)
		}
		many.WriteString("]\n")
		rootB := genTree(t, map[string]string{
			"manage.py": "",
			"urls.py":   many.String(),
		})
		start = time.Now()
		if _, err := (&Tool{Backend: rootB}).mapBack(map[string]any{"query": "r1"}); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(start); d > maxHostileWalk {
			t.Errorf("500 imports + 2000 path() took %v, want <%v", d, maxHostileWalk)
		}
	})

	t.Run("5_contract_non_laravel_texts", func(t *testing.T) {
		dir := filepath.Join("testdata", "stacks", "django")
		_, err := (&Tool{Backend: dir}).contract(map[string]any{"endpoint": "GET /api/nonexistent"})
		if err == nil {
			t.Fatal("expected error for missing route")
		}
		if strings.Contains(err.Error(), "Routes/*.php") {
			t.Errorf("django missing-route error mentions Routes/*.php: %v", err)
		}
		out, err := (&Tool{Backend: dir}).contract(map[string]any{"endpoint": "POST /api/drf-orders"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "array_merge") || strings.Contains(out, "parent::rules()") {
			t.Errorf("django incomplete warning mentions Laravel: %s", out)
		}
	})

	t.Run("6_django_consumers_finds_model", func(t *testing.T) {
		dir := filepath.Join("testdata", "stacks", "django")
		out, err := (&Tool{Backend: dir}).consumers(map[string]any{"table": "orders", "column": "status"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "no model found") || !strings.Contains(out, "model: Order") {
			t.Errorf("expected django model Order in consumers:\n%s", out)
		}
	})

	t.Run("7_pickRoute_prefers_exact_method_over_ANY", func(t *testing.T) {
		routes := []backRoute{
			{method: "ANY", uri: "orders/create", action: "a"},
			{method: "POST", uri: "orders/{}", action: "b"},
		}
		got, ok := pickRoute(routes, "POST", "orders/create")
		if !ok || got.method != "POST" {
			t.Errorf("pickRoute chose %+v, want POST", got)
		}
	})

	t.Run("9_pyShortName_nested", func(t *testing.T) {
		if got := pyShortName("a.b.C"); got != "C" {
			t.Errorf("pyShortName(a.b.C) = %q, want C", got)
		}
	})

	t.Run("11_drf_read_only_and_default", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"manage.py":      "",
			"serializers.py": "from rest_framework import serializers\nclass S(serializers.Serializer):\n    id = serializers.IntegerField(read_only=True)\n    status = serializers.CharField(default='open')\n    total = serializers.IntegerField()\n",
			"views.py":       "from serializers import S\nclass V:\n    serializer_class = S\n    def post(self, req): pass\n",
			"urls.py":        "from django.urls import path\nfrom views import V\nurlpatterns = [path('s/', V.as_view())]\n",
		})
		out, err := (&Tool{Backend: root}).contract(map[string]any{"endpoint": "POST /s"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "rules S  serializers.py: 2 keys, 1 required") {
			t.Errorf("expected 2 keys, 1 required (skipping read_only, default not required):\n%s", out)
		}
	})

	t.Run("12_detect_exact_py_package", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"requirements.txt": "django-environ==0.11.2\ndjango-cors-headers==4.3.0\nfastapi-utils==0.2.1\n",
		})
		if got := Detect(root); got.Adapter != "" {
			t.Errorf("Detect matched non-exact packages: %+v", got)
		}
		rootReqComment := genTree(t, map[string]string{
			"requirements.txt": "fastapi==0.1\n# migrated from django\n",
		})
		if got := Detect(rootReqComment); got.Adapter != "fastapi" {
			t.Errorf("Detect(requirements.txt with django comment) = %+v, want fastapi", got)
		}
		rootPyprojDesc := genTree(t, map[string]string{
			"pyproject.toml": "[project]\nname = \"shop\"\ndescription = \"Rewrite of the old django shop\"\ndependencies = [\"fastapi\"]\n",
		})
		if got := Detect(rootPyprojDesc); got.Adapter != "fastapi" {
			t.Errorf("Detect(pyproject.toml with django in description) = %+v, want fastapi", got)
		}
	})
}
