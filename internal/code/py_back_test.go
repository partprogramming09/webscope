package code

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
