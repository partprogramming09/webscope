package code

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNodeMapBackFixtures(t *testing.T) {
	cases := []struct {
		name    string
		dir     string
		query   string
		adapter string
		want    []string
	}{
		{
			name:    "express",
			dir:     filepath.Join("testdata", "stacks", "express"),
			query:   "orders",
			adapter: "express adapter",
			want: []string{
				"api GET orders -> src/routes/orders.js:7 ordersService.list",
				"api POST orders -> src/routes/orders.js:8 ordersService.create",
				"api GET orders/{} -> src/routes/orders.js:9 ordersService.show",
				"api DELETE orders/{} -> src/routes/orders.js:9 ordersService.remove",
				"api GET orders/{}/items -> src/routes/items.js:4 inline",
				"api POST orders/{}/items -> src/routes/items.js:5 inline",
				"  tables: orders",
			},
		},
		{
			name:    "nest",
			dir:     filepath.Join("testdata", "stacks", "nest"),
			query:   "orders",
			adapter: "nest adapter",
			want: []string{
				"api GET orders -> src/orders/orders.controller.ts:10 OrdersController.findAll",
				"api GET orders/{} -> src/orders/orders.controller.ts:15 OrdersController.findOne",
				"api POST orders -> src/orders/orders.controller.ts:20 OrdersController.create",
				"api DELETE orders/{} -> src/orders/orders.controller.ts:25 OrdersController.remove",
				"  tables: order_items, orders",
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
		})
	}
}

func TestNodeBackEdgeCases(t *testing.T) {
	t.Run("import outside backend is never resolved", func(t *testing.T) {
		outer := t.TempDir()
		if err := os.WriteFile(filepath.Join(outer, "secret.js"), []byte("router.get('/leaked', h)\nconst x = db('secret_table')\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		back := filepath.Join(outer, "app")
		if err := os.MkdirAll(back, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(back, "package.json"), []byte(`{"dependencies":{"express":"4"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(back, "index.js"), []byte("const s = require('../secret');\napp.use('/api/s', s);\napp.get('/health', ok);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := (&Tool{Backend: back}).mapBack(map[string]any{"query": "leaked"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "leaked") && strings.Contains(out, "api GET") {
			t.Errorf("resolved import outside backend:\n%s", out)
		}
		outHealth, err := (&Tool{Backend: back}).mapBack(map[string]any{"query": "health"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(outHealth, "api GET health -> index.js:3 ok") || strings.Contains(outHealth, "secret_table") {
			t.Errorf("unexpected health output:\n%s", outHealth)
		}
	})

	t.Run("router cycle terminates", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"package.json": `{"dependencies":{"express":"4"}}`,
			"src/app.js":   "const a = require('./a');\napp.use('/api', a);\n",
			"src/a.js":     "const b = require('./b');\nrouter.get('/ping', ping);\nrouter.use('/b', b);\n",
			"src/b.js":     "const a = require('./a');\nrouter.get('/pong', pong);\nrouter.use('/a', a);\n",
		})
		out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "p"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "api GET ping") || !strings.Contains(out, "api GET b/pong") {
			t.Errorf("missing routes in cycle test:\n%s", out)
		}
	})

	t.Run("ignores d.ts and spec/test files", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"package.json":           `{"dependencies":{"@nestjs/core":"10"}}`,
			"src/types.d.ts":         "@Controller('ghost')\nclass G { @Get() a() {} }\n",
			"src/app.spec.ts":        "@Controller('ghost')\nclass S { @Get() b() {} }\n",
			"src/real.controller.ts": "@Controller({ path: 'invoices' })\nexport class InvoicesController {\n  @Get()\n  list() { return { tableName: 'invoices' }; }\n}\n",
		})
		out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "invoices"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "api GET invoices -> src/real.controller.ts:3 InvoicesController.list") || !strings.Contains(out, "  tables: invoices") {
			t.Errorf("unexpected output:\n%s", out)
		}
		outGhost, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "ghost"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(outGhost, "api GET ghost") {
			t.Errorf("d.ts or spec.ts should be ignored:\n%s", outGhost)
		}
	})
}

func TestNodeConsumersDotColumn(t *testing.T) {
	for _, dir := range []string{"express", "nest"} {
		t.Run(dir, func(t *testing.T) {
			out, err := (&Tool{Backend: filepath.Join("testdata", "stacks", dir)}).consumers(map[string]any{"column_only": "status"})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, "status") {
				t.Errorf("consumers did not find .status in %s:\n%s", dir, out)
			}
		})
	}
}
