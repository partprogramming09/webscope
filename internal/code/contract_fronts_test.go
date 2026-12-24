package code

import (
	"strings"
	"testing"

	"github.com/partprogramming09/webscope/internal/db"
)

// frontContract answers contract POST /api/orders for an Express backend that requires customer and total, and a front made of files.
func frontContract(t *testing.T, pkg string, files map[string]string) string {
	t.Helper()
	back, front := realDir(t), realDir(t)
	writeTree(t, back, map[string]string{
		"package.json": `{"dependencies":{"express":"4","zod":"3"}}`,
		"src/app.js":   "const express = require('express')\nconst { z } = require('zod')\nconst app = express()\nconst orderSchema = z.object({\n  customer: z.string(),\n  total: z.number(),\n})\napp.post('/api/orders', (req, res) => {\n  res.json(orderSchema.parse(req.body))\n})\n",
	})
	writeTree(t, front, map[string]string{"package.json": `{"dependencies":{` + pkg + `}}`})
	writeTree(t, front, files)
	out, err := code(t, &Tool{Src: &db.Source{}, Backend: back, Front: front}, "contract", map[string]any{"endpoint": "POST /api/orders"})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

const (
	react   = `"react":"18"`
	vue     = `"vue":"3"`
	next    = `"next":"15","react":"18"`
	nuxt    = `"nuxt":"3"`
	angular = `"@angular/core":"18"`
)

func TestContractReadsTheCallsOfEveryFront(t *testing.T) {
	const bad = "axios.post('/api/orders', { client: 'a', total: 1 })\n"
	gaps := []string{"sent, not in rules (dropped if the method reads validated()): client", "required, not sent: customer"}
	for _, tc := range []struct{ name, pkg, file, body string }{
		{"react tsx", react, "src/pages/Orders.tsx", "export const save = () => " + bad},
		{"react jsx", react, "src/pages/Orders.jsx", "export const save = () => " + bad},
		{"react js", react, "src/api/orders.js", "export const save = () => " + bad},
		{"react outside its src/modules", react, "src/api/orders.ts", "export const save = () => " + bad},
		{"vue js", vue, "src/api/orders.js", "export const save = () => " + bad},
		{"next tsx", next, "app/orders/page.tsx", "export default function Page() { return " + bad + "}\n"},
		{"nuxt $fetch", nuxt, "pages/orders.vue", "<script setup>\nconst save = () => $fetch('/api/orders', { method: 'POST', body: { client: 'a', total: 1 } })\n</script>\n"},
		{"angular HttpClient", angular, "src/app/orders.service.ts", "export class S {\n  constructor(private client: HttpClient) {}\n  save() { return this.client.post('/api/orders', { client: 'a', total: 1 }); }\n}\n"},
		{"fetch", react, "src/a.jsx", "export const save = () => fetch('/api/orders', {\n  method: 'POST',\n  headers: { 'Content-Type': 'application/json' },\n  body: JSON.stringify({ client: 'a', total: 1 }),\n})\n"},
		{"axios instance", react, "src/a.tsx", "const backend = axios.create({ baseURL: '/api' })\nexport const save = () => backend.post<Order>('/orders', { client: 'a', total: 1 })\n"},
		{"ky", react, "src/a.ts", "export const save = () => ky.post('/api/orders', { json: { client: 'a', total: 1 }, retry: 0 })\n"},
		{"type declared in a tsx", react, "src/a.tsx", "interface Form { client: string; total: number }\nexport const save = (f: Form) => axios.post('/api/orders', f)\n"},
		{"an apostrophe in the JSX before it", react, "src/a.tsx", "export const A = () => <p>Don't // stop</p>\nexport const save = () => " + bad},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{tc.file: tc.body}
			if strings.Contains(tc.name, "src/modules") {
				files["src/modules/users/a.ts"] = "export const a = 1\n"
			}
			out := frontContract(t, tc.pkg, files)
			for _, want := range append(gaps, "front "+tc.file+":") {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q in:\n%s", want, out)
				}
			}
			if strings.Contains(out, "incomplete") {
				t.Errorf("the body can be read whole:\n%s", out)
			}
		})
	}
}

// A healthy or unreadable call must not become a difference.
func TestContractOnOtherFrontsRaisesNoFalseGap(t *testing.T) {
	const ok = "customer: 'a', total: 1"
	for _, tc := range []struct{ name, file, body, want string }{
		{"right fields", "src/a.tsx", "axios.post('/api/orders', { " + ok + " })\n", "sends 2 ("},
		{"right fields by fetch", "src/a.jsx", "fetch('/api/orders', { method: 'POST', body: JSON.stringify({ " + ok + " }) })\n", "sends 2 ("},
		{"ky under the name api", "src/a.ts", "const api = ky.create({})\napi.post('/api/orders', { json: { " + ok + " } })\n", "sends 2 ("},
		{"fetch with FormData", "src/a.jsx", "const fd = new FormData()\nfetch('/api/orders', { method: 'POST', body: fd })\n", "FormData: fields not read"},
		{"fetch with options in a spread", "src/a.jsx", "fetch('/api/orders', { method: 'POST', ...opts })\n", "incomplete: "},
		{"state with no type", "src/a.jsx", "const [form] = useState({})\naxios.post('/api/orders', form)\n", "incomplete: form (no type)"},
		{"a call in a comment", "src/a.tsx", "// axios.post('/api/orders', { client: 1 })\n", "no call to this endpoint"},
		{"a mock in a test", "src/a.test.tsx", "http.post('/api/orders', () => ok())\n", "no call to this endpoint"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := frontContract(t, react, map[string]string{tc.file: tc.body})
			if !strings.Contains(out, tc.want) {
				t.Errorf("missing %q in:\n%s", tc.want, out)
			}
			for _, never := range []string{"sent, not in rules", "required, not sent"} {
				if strings.Contains(out, never) {
					t.Errorf("false gap %q in:\n%s", never, out)
				}
			}
		})
	}
}

func TestContractReadsAFieldNamedJSONThatAxiosSends(t *testing.T) {
	out := frontContract(t, react, map[string]string{"src/a.ts": "axios.post('/api/orders', { json: { customer: 'a', total: 1 } })\n"})
	for _, want := range []string{"sends 1 (", "sent, not in rules (dropped if the method reads validated()): json", "required, not sent: customer, total"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
