package code

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/partprogramming09/webscope/internal/fsx"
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

func TestNodeContract(t *testing.T) {
	cases := []struct {
		name     string
		files    map[string]string
		endpoint string
		want     []string
	}{
		{
			name:     "nest dto fixture",
			endpoint: "POST /api/orders",
			want:     []string{"contract POST orders -> OrdersController.create", "rules CreateOrderDto", "3 keys, 2 required"},
		},
		{
			name: "express zod validate middleware",
			files: map[string]string{
				"package.json":  `{"dependencies":{"express":"4","zod":"3"}}`,
				"src/schema.ts": "export const OrderSchema = z.object({\n  customer_id: z.string(),\n  status: z.string().nullable(),\n  notes: z.string().optional(),\n  tag: z.string().nullish(),\n});\n",
				"src/app.ts":    "import { OrderSchema } from './schema';\napp.post('/api/orders', validate(OrderSchema), createOrder);\n",
			},
			endpoint: "POST /api/orders",
			want:     []string{"contract POST orders -> createOrder", "rules OrderSchema", "4 keys, 2 required"},
		},
		{
			name: "express zod parse in handler",
			files: map[string]string{
				"package.json": `{"dependencies":{"express":"4","zod":"3"}}`,
				"src/app.js":   "const ctrl = require('./ctrl');\napp.post('/api/orders', ctrl.create);\n",
				"src/ctrl.js":  "const CreateSchema = z.object({\n  total: z.number(),\n});\nexports.create = (req) => CreateSchema.safeParse(req.body);\n",
			},
			endpoint: "POST /api/orders",
			want:     []string{"rules CreateSchema", "1 keys, 1 required"},
		},
		{
			name: "express zod extend is non-literal",
			files: map[string]string{
				"package.json": `{"dependencies":{"express":"4","zod":"3"}}`,
				"src/app.ts":   "const ExtSchema = z.object({\n  id: z.string(),\n}).extend({ extra: z.string() });\napp.post('/api/orders', validate(ExtSchema), h);\n",
			},
			endpoint: "POST /api/orders",
			want:     []string{"rules ExtSchema", "incomplete:"},
		},
		{
			name: "express joi reports none with cause",
			files: map[string]string{
				"package.json": `{"dependencies":{"express":"4","joi":"17"}}`,
				"src/app.js":   "const s = Joi.object({ a: Joi.string() });\napp.post('/api/orders', (req) => s.validate(req.body));\n",
			},
			endpoint: "POST /api/orders",
			want:     []string{"rules: none (Joi schema is not read (zod only))"},
		},
		{
			name: "express-validator reports none with cause",
			files: map[string]string{
				"package.json": `{"dependencies":{"express":"4","express-validator":"7"}}`,
				"src/app.js":   "const { validationResult } = require('express-validator');\napp.post('/api/orders', (req) => validationResult(req));\n",
			},
			endpoint: "POST /api/orders",
			want:     []string{"rules: none (express-validator middleware is not read (zod only))"},
		},
		{
			name: "nest missing dto",
			files: map[string]string{
				"package.json":     `{"dependencies":{"@nestjs/core":"10"}}`,
				"src/orders.ct.ts": "import { GhostDto } from './ghost.dto';\n@Controller('orders')\nexport class C {\n  @Post()\n  add(@Body() dto: GhostDto) {}\n}\n",
			},
			endpoint: "POST /api/orders",
			want:     []string{"rules GhostDto (file not found:"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			back := filepath.Join("testdata", "stacks", "nest")
			if tc.files != nil {
				back = genTree(t, tc.files)
			}
			out, err := (&Tool{Backend: back}).contract(map[string]any{"endpoint": tc.endpoint})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q in:\n%s", w, out)
				}
			}
		})
	}

	t.Run("zod schema imported outside backend is not read", func(t *testing.T) {
		outer := t.TempDir()
		if err := os.WriteFile(filepath.Join(outer, "outside.ts"), []byte("export const OutSchema = z.object({ secret: z.string() });\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		back := filepath.Join(outer, "app")
		if err := os.MkdirAll(back, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(back, "package.json"), []byte(`{"dependencies":{"express":"4","zod":"3"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(back, "app.ts"), []byte("import { OutSchema } from '../outside';\napp.post('/api/orders', validate(OutSchema), h);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := (&Tool{Backend: back}).contract(map[string]any{"endpoint": "POST /api/orders"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "rules OutSchema (file not found:") || strings.Contains(out, "secret") {
			t.Errorf("unexpected output:\n%s", out)
		}
	})
}

func TestNodeFlowsAndCases(t *testing.T) {
	front := filepath.Join("testdata", "stacks", "react")
	for _, backName := range []string{"express", "nest"} {
		back := filepath.Join("testdata", "stacks", backName)
		t.Run(backName, func(t *testing.T) {
			tool := &Tool{Backend: back, Front: front}
			if out, err := tool.flows(map[string]any{"module": "orders"}); err != nil && !strings.Contains(err.Error(), "no module") {
				t.Errorf("flows unexpected err: %v\nout: %s", err, out)
			}
			if out, err := tool.cases(map[string]any{"module": "orders"}); err != nil && !strings.Contains(err.Error(), "no module") {
				t.Errorf("cases unexpected err: %v\nout: %s", err, out)
			}
		})
	}
}

func TestNodeReviewFindings(t *testing.T) {
	t.Run("A1 express diamond router walk is capped", func(t *testing.T) {
		files := map[string]string{
			"package.json": `{"dependencies":{"express":"4"}}`,
		}
		const depth = 12 // 2^12 = 4096 paths > maxNodeRoutes (2000)
		for i := 0; i < depth; i++ {
			files[fmt.Sprintf("src/f%d.js", i)] = fmt.Sprintf(
				"const next = require('./f%d');\nrouter.use('/a', next);\nrouter.use('/b', next);\n",
				i+1,
			)
		}
		files[fmt.Sprintf("src/f%d.js", depth)] = "router.get('/leaf', leafHandler);\n"
		root := genTree(t, files)
		out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "leaf"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "route walk stopped at ") {
			t.Errorf("expected route walk cap notice in:\n%s", out)
		}
	})

	t.Run("A2 express pure cycle still reports routes", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"package.json": `{"dependencies":{"express":"4"}}`,
			"src/a.js":     "const b = require('./b');\nrouter.get('/alpha', ha);\nrouter.use('/b', b);\n",
			"src/b.js":     "const a = require('./a');\nrouter.get('/beta', hb);\nrouter.use('/a', a);\n",
		})
		out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "a"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "api GET alpha") || !strings.Contains(out, "api GET b/beta") {
			t.Errorf("expected routes from pure cycle in:\n%s", out)
		}
	})

	t.Run("A3 oversized direct reads are skipped", func(t *testing.T) {
		bigPad := strings.Repeat("// pad\n", fsx.MaxBytes/7+100)
		root := genTree(t, map[string]string{
			"package.json":         `{"dependencies":{"express":"4"}}`,
			"prisma/schema.prisma": bigPad + "\nmodel Order {\n  @@map(\"huge_orders\")\n}\n",
			"src/app.js":           "app.get('/orders', () => prisma.order.findMany());\n",
		})
		out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "orders"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "huge_orders") {
			t.Errorf("oversized schema.prisma should be skipped:\n%s", out)
		}
	})

	t.Run("R1 nest contract does not leak DTO from next route", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"package.json": `{"dependencies":{"@nestjs/core":"10"}}`,
			"src/items.controller.ts": `
class CreateDto {
  name: string;
}
class UpdateDto {
  title: string;
}
@Controller('items')
export class ItemsController {
  @Post('create')
  c(@Body(new ValidationPipe()) dto: CreateDto) {}

  @Post('field')
  f(@Body('campo') campo: string) {}

  @Put('update')
  u(@Body() dto: UpdateDto) {}
}
`,
		})
		out1, err := (&Tool{Backend: root}).contract(map[string]any{"endpoint": "POST /api/items/create"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out1, "rules CreateDto") || strings.Contains(out1, "UpdateDto") {
			t.Errorf("expected CreateDto, got:\n%s", out1)
		}
		out2, err := (&Tool{Backend: root}).contract(map[string]any{"endpoint": "POST /api/items/field"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out2, "rules: none (") || strings.Contains(out2, "UpdateDto") {
			t.Errorf("expected rules: none without leaking UpdateDto, got:\n%s", out2)
		}
	})

	t.Run("R2 express middleware before router and multiline ES import", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"package.json": `{"dependencies":{"express":"4"}}`,
			"src/app.ts": "import {\n  ordersRouter,\n  r\n} from './routes/orders';\n" +
				"app.use('/v1', auth, ordersRouter);\n" +
				"app.use('/v2', [a, b], r);\n",
			"src/routes/orders.ts": "router.get('/orders', list);\n",
		})
		out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "orders"})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"api GET v1/orders", "api GET v2/orders"} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in:\n%s", want, out)
			}
		}
	})

	t.Run("R3 nest controller and method decorator forms", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"package.json": `{"dependencies":{"@nestjs/core":"10"}}`,
			"src/alpha.controller.ts": "@Controller({ version: '1', path: 'alpha' })\n" +
				"export class AlphaController {\n  @Get('one')\n  one() {}\n}\n",
			"src/multi.controller.ts": "@Controller(['bone', 'btwo'])\n" +
				"export class MultiController {\n  @All('xx')\n  all() {}\n  @Get(['pp', 'qq'])\n  both() {}\n}\n",
			"src/dyn.controller.ts": "@Controller(ROUTES.C)\n" +
				"export class DynController {\n  @Get('zz')\n  zz() {}\n}\n",
		})
		cases := []struct {
			query string
			want  []string
		}{
			{"alpha", []string{"api GET alpha/one -> src/alpha.controller.ts:3 AlphaController.one"}},
			{"xx", []string{"api ALL bone/xx", "api ALL btwo/xx"}},
			{"pp", []string{"api GET bone/pp", "api GET btwo/pp"}},
			{"qq", []string{"api GET bone/qq", "api GET btwo/qq"}},
			{"zz", []string{"api GET {}/zz", "(prefix not literal)"}},
		}
		for _, tc := range cases {
			out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": tc.query})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("query %q: missing %q in:\n%s", tc.query, w, out)
				}
			}
		}
	})

	t.Run("R4 multiple controllers in one file", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"package.json": `{"dependencies":{"@nestjs/core":"10"}}`,
			"src/both.controller.ts": `
@Controller('first')
export class FirstController {
  @Get('a')
  one() {}
}

@Controller('second')
export class SecondController {
  @Get('b')
  two() {}
}
`,
		})
		out1, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "first"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out1, "api GET first/a -> src/both.controller.ts:4 FirstController.one") {
			t.Errorf("missing first controller route:\n%s", out1)
		}
		out2, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "second"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out2, "api GET second/b -> src/both.controller.ts:10 SecondController.two") {
			t.Errorf("missing second controller route:\n%s", out2)
		}
	})

	t.Run("R5 nest DTO inline decorators and extends", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"package.json": `{"dependencies":{"@nestjs/core":"10"}}`,
			"src/inline.controller.ts": `
class InlineDto {
  @IsString() id: string;
  @IsOptional() @IsString() name: string;
  note?: string;
}
class ExtendedDto extends PartialType(InlineDto) {
  @IsString() extra: string;
}
@Controller('dto')
export class DtoController {
  @Post('inline')
  a(@Body() dto: InlineDto) {}

  @Post('ext')
  b(@Body() dto: ExtendedDto) {}
}
`,
		})
		out1, err := (&Tool{Backend: root}).contract(map[string]any{"endpoint": "POST /api/dto/inline"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out1, "3 keys, 1 required") {
			t.Errorf("expected 3 keys, 1 required in:\n%s", out1)
		}
		out2, err := (&Tool{Backend: root}).contract(map[string]any{"endpoint": "POST /api/dto/ext"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out2, "incomplete:") {
			t.Errorf("expected incomplete for extends PartialType in:\n%s", out2)
		}
	})

	t.Run("R6 zod inline object, default, nested optional and partial", func(t *testing.T) {
		cases := []struct {
			name   string
			schema string
			want   string
		}{
			{"one-line object", "const S = z.object({ a: z.string(), b: z.string().optional() });", "2 keys, 1 required"},
			{"default is optional", "const S = z.object({\n  a: z.string(),\n  b: z.string().default('x'),\n});", "2 keys, 1 required"},
			{"nested optional does not affect outer", "const S = z.object({\n  nested: z.object({ x: z.string().optional() }),\n});", "1 keys, 1 required"},
			{"partial makes all optional", "const S = z.object({\n  a: z.string(),\n  b: z.number(),\n}).partial();", "2 keys, 0 required"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				root := genTree(t, map[string]string{
					"package.json": `{"dependencies":{"express":"4","zod":"3"}}`,
					"src/app.ts":   tc.schema + "\napp.post('/api/items', validate(S), h);\n",
				})
				out, err := (&Tool{Backend: root}).contract(map[string]any{"endpoint": "POST /api/items"})
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(out, tc.want) {
					t.Errorf("missing %q in:\n%s", tc.want, out)
				}
			})
		}
	})

	t.Run("R7 setGlobalPrefix ignores comments and test files", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"package.json": `{"dependencies":{"@nestjs/core":"10"}}`,
			"src/main.ts": "// app.setGlobalPrefix('fake1');\n" +
				"/* app.setGlobalPrefix('fake2'); */\n",
			"test/app.e2e-spec.ts": "app.setGlobalPrefix('fake3');\n",
			"src/orders.controller.ts": "@Controller('orders')\n" +
				"export class OrdersController {\n  @Get()\n  list() {}\n}\n",
		})
		out, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "orders"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "api GET orders ->") {
			t.Errorf("expected unprefixed orders route:\n%s", out)
		}
		for _, bad := range []string{"fake1", "fake2", "fake3"} {
			if strings.Contains(out, bad) {
				t.Errorf("unexpected global prefix %q in:\n%s", bad, out)
			}
		}
	})

	t.Run("R8 and R10 express multiline routes, any router id, leading slash only", func(t *testing.T) {
		root := genTree(t, map[string]string{
			"package.json": `{"dependencies":{"express":"4"}}`,
			"src/app.js": "router.post(\n  '/multi',\n  h1\n);\n" +
				"r.get('/twoo',\n  h2\n);\n" +
				"const port = app.get('port');\n",
		})
		outMulti, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "multi"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(outMulti, "api POST multi -> src/app.js:1 h1") {
			t.Errorf("missing multiline POST route:\n%s", outMulti)
		}
		outTwoo, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "twoo"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(outTwoo, "api GET twoo -> src/app.js:5 h2") {
			t.Errorf("missing r.get route:\n%s", outTwoo)
		}
		outPort, err := (&Tool{Backend: root}).mapBack(map[string]any{"query": "port"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(outPort, "api GET port") {
			t.Errorf("app.get('port') must not be treated as a route:\n%s", outPort)
		}
	})

	t.Run("R-consumers neutral wording for express and nest", func(t *testing.T) {
		for _, dir := range []string{"express", "nest"} {
			out, err := (&Tool{Backend: filepath.Join("testdata", "stacks", dir)}).consumers(map[string]any{
				"table":  "orders",
				"column": "status",
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, bad := range []string{"DB::table", "$this->COLUMN"} {
				if strings.Contains(out, bad) {
					t.Errorf("%s consumers must not contain %q:\n%s", dir, bad, out)
				}
			}
		}
	})
}
