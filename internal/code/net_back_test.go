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
				"api GET orders/{} -> Controllers/OrdersController.cs:15 OrdersController.GetOne\n  tables: orders",
				"api POST orders -> Controllers/OrdersController.cs:22 OrdersController.Create\n  tables: orders",
				"api PUT orders/{} -> Controllers/OrdersController.cs:29 OrdersController.Update\n  tables: invoices",
			},
			absent: []string{"commented", "estimate", "tables: invoices, orders"},
		},
		{
			name:    "aspnet-root-route",
			dir:     "dotnet",
			query:   "health",
			adapter: "aspnet adapter",
			want:    []string{"api ANY health -> Controllers/OrdersController.cs:", "OrdersController.Health"},
			absent:  []string{"tables:"},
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
				"api GET orders/{} -> src/main/java/demo/OrderController.java:17 OrderController.getOne\n  tables: order_audit, orders",
				"api POST orders -> src/main/java/demo/OrderController.java:22 OrderController.create\n  tables: order_audit, orders",
				"api DELETE orders/a -> src/main/java/demo/OrderController.java:29 OrderController.deleteBoth",
				"api DELETE orders/b -> src/main/java/demo/OrderController.java:29 OrderController.deleteBoth",
				"api GET orders/ping -> src/main/java/demo/OrderController.java:32 OrderController.ping",
			},
			absent: []string{"commented", "estimate", "OrderController.ping\n  tables:", "OrderController.deleteBoth\n  tables:"},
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

// A test file outside the common folder of the sources (src/test next to src/main) is not a use of the table.
func TestSpringConsumersSkipTestTree(t *testing.T) {
	t.Setenv("WEBSCOPE_STACK", "")
	root := t.TempDir()
	for name, body := range map[string]string{
		"pom.xml":                     `<project>spring-boot-starter-web</project>`,
		"src/main/java/Order.java":    "@Entity @Table(name=\"orders\") public class Order { private int total; }\n",
		"src/test/java/Fixtures.java": "public class Fixtures { Order o; int total; }\n",
	} {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := (&Tool{Backend: root}).consumers(map[string]any{"table": "orders", "column": "total"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "1 files use the table") || strings.Contains(out, "Fixtures") {
		t.Errorf("src/test counted as a use:\n%s", out)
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
		// A linked manifest is followed (monorepos), as before this adapter; a link to a folder is not read.
		if got := Detect(d); got.Adapter != "spring" {
			t.Errorf("symlink pom.xml: got %+v, want spring", got)
		}
		dDir := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(dDir, "pom.xml")); err != nil {
			t.Fatal(err)
		}
		if got := Detect(dDir); got.Adapter != "" {
			t.Errorf("pom.xml linked to a folder: got %+v, want empty Found", got)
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

	t.Run("routes-review-fixes", func(t *testing.T) {
		// Finding 4: backend under build/ directory (absolute path contains "build")
		buildRoot := filepath.Join(t.TempDir(), "build", "app")
		if err := os.MkdirAll(buildRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(buildRoot, "App.csproj"), []byte(`<Project Sdk="Microsoft.NET.Sdk.Web"></Project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(buildRoot, "Program.cs"), []byte("app.MapGet(\"/ok\", H);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := (&Tool{Backend: buildRoot}).mapBack(map[string]any{"query": "ok"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "api GET ok -> Program.cs:") {
			t.Errorf("backend under build/ should find routes, got:\n%s", out)
		}

		// Finding 4 (node): express backend under tests/ directory
		nodeRoot := filepath.Join(t.TempDir(), "tests", "app")
		if err := os.MkdirAll(nodeRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(nodeRoot, "package.json"), []byte(`{"dependencies":{"express":"4.0.0"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(nodeRoot, "app.js"), []byte("const app = express(); app.get('/ok', h);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		outNode, err := (&Tool{Backend: nodeRoot}).mapBack(map[string]any{"query": "ok"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(outNode, "api GET ok -> app.js:") {
			t.Errorf("express backend under tests/ should find routes, got:\n%s", outNode)
		}

		// Findings 7, 9, 10 (Spring): produces/consumes, one-line @GetMapping, brace in string
		spDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(spDir, "pom.xml"), []byte(`<project>org.springframework.boot</project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		spCtrl := `@RestController
@RequestMapping("/api/orders")
public class OrderController {
    @GetMapping(value = "/list", produces = "application/json")
    public String list() { return "{"; }

    @PostMapping(consumes = "application/json")
    public String create() { return "ok"; }

    @GetMapping("/ping") public String ping() { return "pong"; }

    @GetMapping("/after")
    public String after() { return "after"; }
}
`
		if err := os.WriteFile(filepath.Join(spDir, "OrderController.java"), []byte(spCtrl), 0o644); err != nil {
			t.Fatal(err)
		}
		spOut, err := (&Tool{Backend: spDir}).mapBack(map[string]any{"query": "orders"})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"api GET orders/list -> OrderController.java:",
			"api POST orders -> OrderController.java:",
			"api GET orders/ping -> OrderController.java:",
			"api GET orders/after -> OrderController.java:",
		} {
			if !strings.Contains(spOut, want) {
				t.Errorf("spring routes missing %q in:\n%s", want, spOut)
			}
		}
		if strings.Contains(spOut, "application/json") {
			t.Errorf("spring routes leaked produces/consumes literal:\n%s", spOut)
		}

		// Findings 8, 10 (ASP.NET): Name = "GetWeather", brace in string
		csDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(csDir, "App.csproj"), []byte(`<Project Sdk="Microsoft.NET.Sdk.Web"></Project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		csCtrl := `[ApiController]
[Route("[controller]")]
public class WeatherController : ControllerBase {
    [HttpGet(Name = "GetWeather")]
    public string Get() { return "{"; }

    [HttpGet("next")]
    public string Next() { return "ok"; }
}
`
		if err := os.WriteFile(filepath.Join(csDir, "WeatherController.cs"), []byte(csCtrl), 0o644); err != nil {
			t.Fatal(err)
		}
		csOut, err := (&Tool{Backend: csDir}).mapBack(map[string]any{"query": "weather"})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"api GET weather -> WeatherController.cs:",
			"api GET weather/next -> WeatherController.cs:",
		} {
			if !strings.Contains(csOut, want) {
				t.Errorf("aspnet routes missing %q in:\n%s", want, csOut)
			}
		}
		if strings.Contains(csOut, "GetWeather") {
			t.Errorf("aspnet routes leaked Name= parameter:\n%s", csOut)
		}
	})

	t.Run("tables-word-boundary-and-receiver", func(t *testing.T) {
		// Finding 11 (ASP.NET): order.Items.Count must not attribute DbSet Items when DbContext is _db
		csDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(csDir, "App.csproj"), []byte(`<Project Sdk="Microsoft.NET.Sdk.Web"></Project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		dbCtx := `public class AppDbContext : DbContext {
    public DbSet<Order> Orders { get; set; }
    public DbSet<Item> Items { get; set; }
}
`
		if err := os.WriteFile(filepath.Join(csDir, "AppDbContext.cs"), []byte(dbCtx), 0o644); err != nil {
			t.Fatal(err)
		}
		csCtrl := `[ApiController]
[Route("api/orders")]
public class OrdersController : ControllerBase {
    private readonly AppDbContext _db;
    public OrdersController(AppDbContext db) => _db = db;

    [HttpGet("count")]
    public int Count(Order order) {
        return order.Items.Count;
    }

    [HttpGet("all")]
    public object All() {
        return _db.Items.ToList();
    }
}
`
		if err := os.WriteFile(filepath.Join(csDir, "OrdersController.cs"), []byte(csCtrl), 0o644); err != nil {
			t.Fatal(err)
		}
		csOut, err := (&Tool{Backend: csDir}).mapBack(map[string]any{"query": "orders"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(csOut, "OrdersController.Count\n  tables:") {
			t.Errorf("order.Items.Count falsely attributed DbSet Items:\n%s", csOut)
		}
		if !strings.Contains(csOut, "OrdersController.All\n  tables: Items") {
			t.Errorf("_db.Items should attribute Items:\n%s", csOut)
		}

		// Finding 11 (Spring): PreOrderRepository must not match OrderRepository
		spDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(spDir, "pom.xml"), []byte(`<project>org.springframework.boot</project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(spDir, "OrderRepository.java"), []byte(`public interface OrderRepository extends JpaRepository<Order, Long> {}`), 0o644); err != nil {
			t.Fatal(err)
		}
		spCtrl := `@RestController
@RequestMapping("/api/pre")
public class PreController {
    private final PreOrderRepository pre;
    @GetMapping("/list")
    public String list() { return pre.findAll(); }
}
`
		if err := os.WriteFile(filepath.Join(spDir, "PreController.java"), []byte(spCtrl), 0o644); err != nil {
			t.Fatal(err)
		}
		spOut, err := (&Tool{Backend: spDir}).mapBack(map[string]any{"query": "pre"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(spOut, "tables:") {
			t.Errorf("PreOrderRepository falsely matched OrderRepository:\n%s", spOut)
		}
	})

	t.Run("2000-routes-table-lookup-fast", func(t *testing.T) {
		csDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(csDir, "App.csproj"), []byte(`<Project Sdk="Microsoft.NET.Sdk.Web"></Project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		var cb strings.Builder
		for i := 0; i < 2000; i++ {
			fmt.Fprintf(&cb, "app.MapGet(\"/r/%d\", H);\n", i)
		}
		if err := os.WriteFile(filepath.Join(csDir, "Program.cs"), []byte(cb.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if _, err := (&Tool{Backend: csDir}).mapBack(map[string]any{"query": "r/1"}); err != nil {
			t.Fatal(err)
		}
		if dur := time.Since(start); dur > maxHostileWalk {
			t.Errorf("aspnet 2000 routes map_back took %v, want <%v", dur, maxHostileWalk)
		}

		spDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(spDir, "pom.xml"), []byte(`<project>org.springframework.boot</project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		var sb strings.Builder
		sb.WriteString("@RestController\n@RequestMapping(\"/r\")\npublic class RController {\n")
		for i := 0; i < 2000; i++ {
			fmt.Fprintf(&sb, "  @GetMapping(\"/%d\")\n  public String h%d() { return \"ok\"; }\n", i, i)
		}
		sb.WriteString("}\n")
		if err := os.WriteFile(filepath.Join(spDir, "RController.java"), []byte(sb.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		start = time.Now()
		if _, err := (&Tool{Backend: spDir}).mapBack(map[string]any{"query": "r/1"}); err != nil {
			t.Fatal(err)
		}
		if dur := time.Since(start); dur > maxHostileWalk {
			t.Errorf("spring 2000 routes map_back took %v, want <%v", dur, maxHostileWalk)
		}
	})

	t.Run("oversized-file-skipped", func(t *testing.T) {
		d := t.TempDir()
		big := strings.Repeat("// pad\n", fsx.MaxBytes/7+100) + "\napp.MapGet(\"/big\", H);\n"
		p := filepath.Join(d, "Program.cs")
		if err := os.WriteFile(p, []byte(big), 0o644); err != nil {
			t.Fatal(err)
		}
		if rs, _ := aspnetRoutesCapped(d, []string{p}); len(rs) != 0 {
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
		_, _ = aspnetRoutesCapped(d, []string{cs})
		if dur := time.Since(start); dur > maxHostileWalk {
			t.Errorf("aspnet 300k unclosed [HttpGet( took %v, want <%v", dur, maxHostileWalk)
		}

		java := filepath.Join(d, "Hostile.java")
		if err := os.WriteFile(java, []byte(strings.Repeat("@GetMapping(", 300000)), 0o644); err != nil {
			t.Fatal(err)
		}
		start = time.Now()
		_, _ = springRoutesCapped(d, []string{java})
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

	t.Run("contract-review-fixes", func(t *testing.T) {
		// Finding 5 (ASP.NET): multiline params with attribute containing ')'
		csDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(csDir, "App.csproj"), []byte(`<Project Sdk="Microsoft.NET.Sdk.Web"></Project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		csCtrl := `[ApiController]
[Route("api/orders")]
public class OrdersController : ControllerBase {
    [HttpPost]
    public IActionResult Create(
        [FromHeader(Name = "x")] string h,
        [FromBody] CreateReq req) { return Ok(); }
}
public class CreateReq {
    [Required]
    public string Name { get; set; }
}
`
		if err := os.WriteFile(filepath.Join(csDir, "OrdersController.cs"), []byte(csCtrl), 0o644); err != nil {
			t.Fatal(err)
		}
		csOut, err := (&Tool{Backend: csDir}).contract(map[string]any{"endpoint": "POST /api/orders"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(csOut, "rules CreateReq  OrdersController.cs: 1 keys, 1 required") {
			t.Errorf("aspnet multiline params failed:\n%s", csOut)
		}

		// Findings 5 & 6 (Spring): multiline params with @RequestParam(...) and same-line annotations on fields
		spDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(spDir, "pom.xml"), []byte(`<project>org.springframework.boot</project>`), 0o644); err != nil {
			t.Fatal(err)
		}
		spCtrl := `@RestController
@RequestMapping("/api/orders")
public class OrderController {
    @PostMapping
    public void create(
        @RequestParam(name = "x") String x,
        @Valid @RequestBody Req req) {}
}
class Req {
    @NotNull private String a;
    @NotBlank @Size(max = 5) private String b;
    @NotEmpty
    private String d;
}
`
		if err := os.WriteFile(filepath.Join(spDir, "OrderController.java"), []byte(spCtrl), 0o644); err != nil {
			t.Fatal(err)
		}
		spOut, err := (&Tool{Backend: spDir}).contract(map[string]any{"endpoint": "POST /api/orders"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(spOut, "rules Req  OrderController.java: 3 keys, 3 required") {
			t.Errorf("spring multiline params / same-line annotations failed:\n%s", spOut)
		}
	})

	t.Run("hostile-40k-unclosed-types", func(t *testing.T) {
		for _, tc := range []struct {
			name, decl string
		}{
			{"unclosed-class", "public class Evil {\n"},
			{"unclosed-record", "public record Evil(\n"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				d := t.TempDir()
				if err := os.WriteFile(filepath.Join(d, "App.csproj"), []byte(`<Project Sdk="Microsoft.NET.Sdk.Web"></Project>`), 0o644); err != nil {
					t.Fatal(err)
				}
				ctrl := "[ApiController]\n[Route(\"api/o\")]\npublic class OController {\n  [HttpPost]\n  public void C([FromBody] Evil dto) {}\n}\n"
				if err := os.WriteFile(filepath.Join(d, "OController.cs"), []byte(ctrl), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(d, "Evil.cs"), []byte(strings.Repeat(tc.decl, 40000)), 0o644); err != nil {
					t.Fatal(err)
				}
				start := time.Now()
				if _, err := (&Tool{Backend: d}).contract(map[string]any{"endpoint": "POST /api/o"}); err != nil {
					t.Fatal(err)
				}
				if dur := time.Since(start); dur > maxHostileWalk {
					t.Errorf("%s took %v, want <%v", tc.name, dur, maxHostileWalk)
				}
			})
		}
	})

	t.Run("contract-under-build-dir", func(t *testing.T) {
		for _, tc := range []struct {
			dir, want string
		}{
			{"dotnet", "rules OrderDto  Dtos/OrderDto.cs: 3 keys, 2 required"},
			{"spring", "rules OrderRequest  src/main/java/demo/OrderRequest.java: 3 keys, 2 required"},
		} {
			t.Run(tc.dir, func(t *testing.T) {
				dst := filepath.Join(t.TempDir(), "build", "app")
				src := filepath.Join("testdata", "stacks", tc.dir)
				if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
					t.Fatal(err)
				}
				out, err := (&Tool{Backend: dst}).contract(map[string]any{"endpoint": "POST /api/orders"})
				if err != nil {
					t.Fatalf("contract under build/app failed: %v", err)
				}
				if !strings.Contains(out, tc.want) {
					t.Errorf("missing %q in:\n%s", tc.want, out)
				}
			})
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
