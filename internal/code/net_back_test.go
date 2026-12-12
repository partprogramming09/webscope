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

func TestNetAndSpringMapBack(t *testing.T) {
	t.Setenv("WEBSCOPE_STACK", "")
	cases := []struct {
		name, dir, query, adapter string
		want                      []string
		absent                    []string
	}{
		{
			name:    "aspnet-controller",
			dir:     "dotnet",
			query:   "orders",
			adapter: "aspnet adapter",
			want: []string{
				"api GET orders/{} -> Controllers/OrdersController.cs:",
				"OrdersController.GetOne",
				"api POST orders -> Controllers/OrdersController.cs:",
				"OrdersController.Create",
				"api PUT orders/{} -> Controllers/OrdersController.cs:",
				"tables: invoices, orders",
			},
			absent: []string{"commented", "estimate"},
		},
		{
			name:    "aspnet-root-route",
			dir:     "dotnet",
			query:   "health",
			adapter: "aspnet adapter",
			want:    []string{"api ANY health -> Controllers/OrdersController.cs:", "OrdersController.Health"},
		},
		{
			name:    "aspnet-minimal-api",
			dir:     "dotnet",
			query:   "v2/items",
			adapter: "aspnet adapter",
			want: []string{
				"api GET v2/items/{} -> Program.cs:",
				"GetItem",
				"api POST v2/items -> Program.cs:",
				"CreateItem",
			},
		},
		{
			name:    "spring-controller",
			dir:     "spring",
			query:   "orders",
			adapter: "spring adapter",
			want: []string{
				"api GET orders/{} -> src/main/java/demo/OrderController.java:",
				"OrderController.getOne",
				"api POST orders -> src/main/java/demo/OrderController.java:",
				"OrderController.create",
				"api DELETE orders/a -> src/main/java/demo/OrderController.java:",
				"api DELETE orders/b -> src/main/java/demo/OrderController.java:",
				"api GET orders/ping -> src/main/java/demo/OrderController.java:",
				"tables: order_audit, orders",
			},
			absent: []string{"commented", "estimate"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := filepath.Join("testdata", "stacks", c.dir)
			out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": c.query})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, c.adapter) {
				t.Errorf("header missing %q:\n%s", c.adapter, out)
			}
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q in:\n%s", w, out)
				}
			}
			for _, a := range c.absent {
				if strings.Contains(out, a) {
					t.Errorf("unexpected %q in:\n%s", a, out)
				}
			}
		})
	}
}

func TestNetAndSpringConsumers(t *testing.T) {
	t.Setenv("WEBSCOPE_STACK", "")
	for _, tc := range []struct {
		dir, table, col, want string
	}{
		{"dotnet", "orders", "total", "OrdersController.cs"},
		{"spring", "orders", "total", "Order.java"},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			root := filepath.Join("testdata", "stacks", tc.dir)
			out, err := (&Tool{Backend: root}).consumers(map[string]any{"table": tc.table, "column": tc.col})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, tc.want) {
				t.Errorf("missing %q in:\n%s", tc.want, out)
			}
		})
	}
}

func TestNetAndSpringEdgeCases(t *testing.T) {
	t.Run("commented-manifest-does-not-detect", func(t *testing.T) {
		d := t.TempDir()
		pom := "<project><!-- spring-boot-starter-web org.springframework.boot --></project>"
		if err := os.WriteFile(filepath.Join(d, "pom.xml"), []byte(pom), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := Detect(d); got.Adapter != "generic" || got.Label != "spring" {
			t.Errorf("commented pom.xml: got %+v, want generic/spring", got)
		}
		d2 := t.TempDir()
		gr := "// org.springframework.boot\n/* spring-boot-starter-web */\nplugins { id 'java' }\n"
		if err := os.WriteFile(filepath.Join(d2, "build.gradle"), []byte(gr), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := Detect(d2); got.Adapter != "generic" || got.Label != "gradle" {
			t.Errorf("commented build.gradle: got %+v, want generic/gradle", got)
		}
	})

	t.Run("oversized-file-skipped", func(t *testing.T) {
		d := t.TempDir()
		big := strings.Repeat("// pad\n", fsx.MaxBytes/7+100) + "\napp.MapGet(\"/big\", H);\n"
		p := filepath.Join(d, "Program.cs")
		if err := os.WriteFile(p, []byte(big), 0o644); err != nil {
			t.Fatal(err)
		}
		if rs, _ := aspnetRoutesCapped([]string{p}); len(rs) != 0 {
			t.Errorf("oversized file produced %d routes, want 0", len(rs))
		}
	})

	t.Run("route-cap-notice", func(t *testing.T) {
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, "App.csproj"), []byte(`<Project Sdk="Microsoft.NET.Sdk.Web"></Project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for i := 0; i < maxNetRoutes+50; i++ {
			fmt.Fprintf(&b, "app.MapGet(\"/r/%d\", H);\n", i)
		}
		if err := os.WriteFile(filepath.Join(d, "Program.cs"), []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := (&Tool{Backend: d}).mapBack(map[string]any{"query": "r/1"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, fmt.Sprintf("route walk stopped at %d routes", maxNetRoutes)) {
			t.Errorf("missing cap notice in:\n%s", out)
		}
	})

	t.Run("hostile-300k-unclosed-parens", func(t *testing.T) {
		d := t.TempDir()
		cs := filepath.Join(d, "Hostile.cs")
		if err := os.WriteFile(cs, []byte(strings.Repeat("[HttpGet(", 300000)), 0o644); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		_, _ = aspnetRoutesCapped([]string{cs})
		if dur := time.Since(start); dur > maxHostileWalk {
			t.Errorf("aspnet 300k unclosed [HttpGet( took %v, want <%v", dur, maxHostileWalk)
		}

		java := filepath.Join(d, "Hostile.java")
		if err := os.WriteFile(java, []byte(strings.Repeat("@GetMapping(", 300000)), 0o644); err != nil {
			t.Fatal(err)
		}
		start = time.Now()
		_, _ = springRoutesCapped([]string{java})
		if dur := time.Since(start); dur > maxHostileWalk {
			t.Errorf("spring 300k unclosed @GetMapping( took %v, want <%v", dur, maxHostileWalk)
		}
	})
}
