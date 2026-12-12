package code

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAngularRoutesEdges(t *testing.T) {
	format := func(rs []frontRoute) []string {
		var out []string
		for _, r := range rs {
			out = append(out, r.path+" -> "+r.view)
		}
		return out
	}
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{
			name: "loadComponent with .then",
			src: `import { Routes } from '@angular/router';
			export const routes: Routes = [
				{ path: 'users', loadComponent: () => import('./users/users.component').then(m => m.UsersComponent) },
				{ path: 'roles', loadComponent: () => import('./roles/roles.component').then((m) => m.RolesComponent) },
			];`,
			want: []string{"users -> UsersComponent", "roles -> RolesComponent"},
		},
		{
			name: "parent with children",
			src: `provideRouter([
				{ path: 'admin', component: AdminLayout, children: [
					{ path: '', component: DashboardComponent },
					{ path: ':id', component: DetailComponent },
				] },
			])`,
			want: []string{"admin -> AdminLayout", "admin -> DashboardComponent", "admin/:id -> DetailComponent"},
		},
		{
			name: "entry wider than 400 bytes keeps component",
			src: `import { Routes } from '@angular/router';
			export const routes: Routes = [
				{ path: 'long', ` + strings.Repeat("data: { a: 1 }, ", 60) + `component: LongComponent },
			];`,
			want: []string{"long -> LongComponent"},
		},
		{
			name: "wildcard and redirectTo omitted",
			src: `RouterModule.forRoot([
				{ path: '', redirectTo: 'orders', pathMatch: 'full' },
				{ path: 'orders', component: OrdersComponent },
				{ path: '**', component: NotFoundComponent },
			])`,
			want: []string{"orders -> OrdersComponent"},
		},
		{
			name: "file without @angular/router or router call returns nothing",
			src:  `export const Routes = [{ path: 'orders', component: OrdersComponent }];`,
			want: nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := format(angularRoutes("app.routes.ts", c.src))
			if !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestAngularLoadChildrenPrefixes(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  map[string][]string
	}{
		{
			name: "missing .ts target is ignored",
			files: map[string]string{
				"src/app/app.routes.ts": `import { Routes } from '@angular/router';
export const routes: Routes = [{ path: 'orders', loadChildren: () => import('./missing.routes').then(m => m.R) }];`,
			},
			want: map[string][]string{},
		},
		{
			name: "loadChildren cycle a -> b -> a terminates",
			files: map[string]string{
				"src/app/a.routes.ts": `import { Routes } from '@angular/router';
export const A: Routes = [{ path: 'a', loadChildren: () => import('./b.routes').then(m => m.B) }];`,
				"src/app/b.routes.ts": `import { Routes } from '@angular/router';
export const B: Routes = [{ path: 'b', loadChildren: () => import('./a.routes').then(m => m.A) }];`,
			},
			want: map[string][]string{
				"src/app/a.routes.ts": {"a/b"},
				"src/app/b.routes.ts": {"b/a"},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := resolveAngularChildPrefixes(c.files)
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for k, w := range c.want {
				if !slices.Equal(got[k], w) {
					t.Errorf("prefix[%q] = %v, want %v", k, got[k], w)
				}
			}
		})
	}
}

func TestAngularHttpClientCalls(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "this.http generic with template env and post",
			body: "this.http.get<Order[]>(`${environment.apiUrl}/orders`);\nthis.http.post<Order>('/api/orders', body);\n",
			want: []string{"GET /orders", "POST /api/orders"},
		},
		{
			name: "constructor injected HttpClient custom name",
			body: "constructor(private client: HttpClient) {}\nrun() { return this.client.delete<void>('/api/orders/1'); }\n",
			want: []string{"DELETE /api/orders/1"},
		},
		{
			name: "inject(HttpClient) custom name",
			body: "private backend = inject(HttpClient);\nrun() { return this.backend.patch<Order>('/api/orders/1', body); }\n",
			want: []string{"PATCH /api/orders/1"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, h := range scanCalls(map[string]string{"orders.service.ts": c.body})(c.body) {
				got = append(got, h.verb+" "+h.url)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestAngularRoutesHostile40kLines(t *testing.T) {
	var b strings.Builder
	b.WriteString("import { Routes } from '@angular/router';\nexport const routes: Routes = [\n")
	for i := 0; i < 40000; i++ {
		b.WriteString("{ path: 'a',\n")
	}
	src := b.String()
	start := time.Now()
	got := angularRoutes("hostile.routes.ts", src)
	if dur := time.Since(start); dur > maxHostileWalk {
		t.Errorf("angularRoutes on 40k unclosed lines took %v, want <%v", dur, maxHostileWalk)
	}
	if len(got) != 40000 {
		t.Errorf("got %d routes, want 40000", len(got))
	}
}

func TestAngularModulesChildrenAndMultiParent(t *testing.T) {
	writeFiles := func(t *testing.T, files map[string]string) string {
		t.Helper()
		dir := t.TempDir()
		for rel, content := range files {
			p := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	collectPaths := func(t *testing.T, dir string) []string {
		t.Helper()
		mods, _, err := (angularStd{}).Modules(dir)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, m := range mods {
			for _, r := range m.routes {
				out = append(out, r.path+" -> "+r.view)
			}
		}
		slices.Sort(out)
		return out
	}

	t.Run("inline children with component and loadChildren", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{
			"src/app/app.routes.ts": `import { Routes } from '@angular/router';
export const routes: Routes = [
	{ path: 'admin', component: AdminLayout, children: [
		{ path: 'users', component: UsersComponent },
		{ path: 'orders', loadChildren: () => import('./orders.routes').then(m => m.ORDERS_ROUTES) },
	] },
];`,
			"src/app/orders.routes.ts": `import { Routes } from '@angular/router';
export const ORDERS_ROUTES: Routes = [
	{ path: '', component: OrdersListComponent },
	{ path: ':id', component: OrderDetailComponent },
];`,
		})
		got := collectPaths(t, dir)
		for _, want := range []string{
			"admin -> AdminLayout",
			"admin/users -> UsersComponent",
			"/admin/orders -> OrdersListComponent",
			"/admin/orders/:id -> OrderDetailComponent",
		} {
			if !slices.Contains(got, want) {
				t.Errorf("missing %q in %v", want, got)
			}
		}
	})

	t.Run("same child loaded from two parents gets both prefixes", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{
			"src/app/app.routes.ts": `import { Routes } from '@angular/router';
export const routes: Routes = [
	{ path: 'orders', loadChildren: () => import('./orders.routes').then(m => m.ORDERS_ROUTES) },
	{ path: 'shop', loadChildren: () => import('./orders.routes').then(m => m.ORDERS_ROUTES) },
];`,
			"src/app/orders.routes.ts": `import { Routes } from '@angular/router';
export const ORDERS_ROUTES: Routes = [
	{ path: '', component: OrdersListComponent },
	{ path: ':id', component: OrderDetailComponent },
];`,
		})
		got := collectPaths(t, dir)
		for _, want := range []string{
			"/orders -> OrdersListComponent",
			"/orders/:id -> OrderDetailComponent",
			"/shop -> OrdersListComponent",
			"/shop/:id -> OrderDetailComponent",
		} {
			if !slices.Contains(got, want) {
				t.Errorf("missing %q in %v", want, got)
			}
		}
	})

	t.Run("loadChildren wider than 400 bytes keeps prefix", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{
			"src/app/app.routes.ts": `import { Routes } from '@angular/router';
export const routes: Routes = [
	{ path: 'wide', ` + strings.Repeat("data: { a: 1 }, ", 60) + `loadChildren: () => import('./orders.routes').then(m => m.ORDERS_ROUTES) },
];`,
			"src/app/orders.routes.ts": `import { Routes } from '@angular/router';
export const ORDERS_ROUTES: Routes = [
	{ path: '', component: OrdersListComponent },
];`,
		})
		got := collectPaths(t, dir)
		if !slices.Contains(got, "/wide -> OrdersListComponent") {
			t.Errorf("missing %q in %v", "/wide -> OrdersListComponent", got)
		}
	})
}
