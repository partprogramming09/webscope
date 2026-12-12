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

	t.Run("manifest-symlink-and-oversized-ignored", func(t *testing.T) {
		outside := t.TempDir()
		realPom := filepath.Join(outside, "pom.xml")
		if err := os.WriteFile(realPom, []byte(`<project>spring-boot-starter-web</project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		d := t.TempDir()
		if err := os.Symlink(realPom, filepath.Join(d, "pom.xml")); err != nil {
			t.Fatal(err)
		}
		if got := Detect(d); got.Adapter != "" {
			t.Errorf("symlink pom.xml: got %+v, want empty Found", got)
		}

		dBig := t.TempDir()
		bigPom := "<project>spring-boot-starter-web" + strings.Repeat(" ", fsx.MaxBytes+100) + "</project>"
		if err := os.WriteFile(filepath.Join(dBig, "pom.xml"), []byte(bigPom), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := Detect(dBig); got.Adapter != "" {
			t.Errorf("oversized pom.xml: got %+v, want empty Found", got)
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

func TestNetAndSpringContract(t *testing.T) {
	t.Setenv("WEBSCOPE_STACK", "")
	cases := []struct {
		name, dir, endpoint string
		want, absent        []string
	}{
		{
			name:     "aspnet-dto-inheritance",
			dir:      "dotnet",
			endpoint: "POST /api/orders",
			want:     []string{"contract POST orders -> OrdersController.Create", "rules OrderDto  Dtos/OrderDto.cs: 3 keys, 2 required"},
			absent:   []string{"Ignored", "incomplete"},
		},
		{
			name:     "aspnet-record",
			dir:      "dotnet",
			endpoint: "PUT /api/orders/1",
			want:     []string{"contract PUT orders/{} -> OrdersController.Update", "rules OrderIn  Dtos/OrderDto.cs: 2 keys, 1 required"},
		},
		{
			name:     "spring-request-inheritance",
			dir:      "spring",
			endpoint: "POST /api/orders",
			want:     []string{"contract POST orders -> OrderController.create", "rules OrderRequest  src/main/java/demo/OrderRequest.java: 3 keys, 2 required"},
			absent:   []string{"ignored", "incomplete"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := filepath.Join("testdata", "stacks", c.dir)
			out, err := (&Tool{Backend: root}).contract(map[string]any{"endpoint": c.endpoint})
			if err != nil {
				t.Fatal(err)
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

	t.Run("missing-dto-and-external-type", func(t *testing.T) {
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, "App.csproj"), []byte(`<Project Sdk="Microsoft.NET.Sdk.Web"></Project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		ctrl := "[ApiController]\n[Route(\"api/items\")]\npublic class ItemsController {\n  [HttpPost]\n  public void Add([FromBody] MissingDto dto) {}\n}\n"
		if err := os.WriteFile(filepath.Join(d, "ItemsController.cs"), []byte(ctrl), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := (&Tool{Backend: d}).contract(map[string]any{"endpoint": "POST /api/items"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "rules MissingDto (file not found") {
			t.Errorf("expected missing DTO notice, got:\n%s", out)
		}
		rs, _, _, _, _ := aspnetBack{}.Rules(d, backRoute{method: "POST", uri: "items", action: filepath.Join(d, "ItemsController.cs") + ":5 ItemsController.Add"})
		if rs.literal {
			t.Errorf("missing DTO must set literal=false")
		}

		d2 := t.TempDir()
		if err := os.WriteFile(filepath.Join(d2, "pom.xml"), []byte(`<project>org.springframework.boot</project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		jctrl := "@RestController\n@RequestMapping(\"/api/items\")\npublic class ItemController {\n  @PostMapping\n  public void add(@Valid @RequestBody ExternalReq req) {}\n}\n"
		if err := os.WriteFile(filepath.Join(d2, "ItemController.java"), []byte(jctrl), 0o644); err != nil {
			t.Fatal(err)
		}
		rs2, _, _, _, _ := springBack{}.Rules(d2, backRoute{method: "POST", uri: "items", action: filepath.Join(d2, "ItemController.java") + ":5 ItemController.add"})
		if rs2.literal || rs2.file != "" {
			t.Errorf("external Java type must have literal=false and empty file, got %+v", rs2)
		}
	})
}

func TestNetAndSpringFlowsAndCases(t *testing.T) {
	t.Setenv("WEBSCOPE_STACK", "")
	front := filepath.Join("testdata", "stacks", "vue-std")
	for _, dir := range []string{"dotnet", "spring"} {
		t.Run(dir, func(t *testing.T) {
			tl := &Tool{Backend: filepath.Join("testdata", "stacks", dir), Front: front}
			if _, err := tl.flows(map[string]any{"module": "orders"}); err != nil {
				t.Errorf("flows(%s): %v", dir, err)
			}
			if _, err := tl.cases(map[string]any{"module": "orders"}); err != nil {
				t.Errorf("cases(%s): %v", dir, err)
			}
		})
	}
}
