package code

import (
	"strings"
	"testing"
)

const envelopeResource = `<?php
namespace App\Modules\Orders\Http\Resources;
class OrderResource {
    public function toArray($request) {
        return ['id' => $this->id, 'name' => $this->name];
    }
}`

// The keys compared are the ones the endpoint returns at the top, not those of a Resource it holds inside.
func TestContractComparesTheReturnedBodyNotTheResourceInsideIt(t *testing.T) {
	const missing = "expected by front, not in response:"
	for name, c := range map[string]struct {
		method, front string // the body of show() and the response type of the call
		want, not     []string
	}{
		"a Resource under a key": {
			`return response(['message' => 'ok', 'order' => OrderResource::make($o)], 200);`, `{ message: string; order: Order }`,
			[]string{"response json", "response matches front"}, []string{missing}},
		"the same with response()->json": {
			`return response()->json(['order' => new OrderResource($o)]);`, `{ order: Order }`,
			[]string{"response matches front"}, []string{missing}},
		"a plain array": {
			`return ['order' => OrderResource::make($o)];`, `{ order: Order }`,
			[]string{"response matches front"}, []string{missing}},
		"a key that is really absent": {
			`return response(['order' => OrderResource::make($o)]);`, `{ order: Order; ghost: string }`,
			[]string{missing + " ghost"}, []string{"response matches front"}},
		"the inner names are not at the top": {
			`return response(['order' => OrderResource::make($o)]);`, `{ id: number; order: Order }`,
			[]string{missing + " id"}, nil},
		"the data envelope of one Resource": {
			`return OrderResource::make($o);`, `{ data: Order }`,
			[]string{"envelope matches front", "not compared"}, []string{missing}},
		"the data and meta envelope of a page": {
			`return OrderResource::collection($o);`, `{ data: Order[]; meta: Meta }`,
			[]string{"envelope matches front", "paginated"}, []string{missing}},
		"additional keys beside data": {
			`return (new OrderResource($o))->additional(['unread' => 3]);`, `{ data: Order; unread: number }`,
			[]string{"envelope matches front"}, []string{missing}},
		"a name no envelope has": {
			`return OrderResource::collection($o);`, `{ data: Order[]; ghost: string }`,
			[]string{missing + " ghost"}, []string{"envelope matches front"}},
		"meta on one Resource": {
			`return OrderResource::make($o);`, `{ data: Order; meta: Meta }`,
			[]string{missing + " meta"}, nil},
		"an error return adds no keys": {
			`if (!$o) { return response(['error' => 'no'], 422); } return response(['order' => OrderResource::make($o)]);`, `{ order: Order; error: string }`,
			[]string{missing + " error"}, nil},
		"two good returns are read together": {
			`if ($x) { return response(['order' => $o]); } return response(['task' => $t]);`, `{ order: Order; task: string }`,
			[]string{"response matches front"}, []string{missing}},
		"a return inside a closure is not the method's": {
			`$rows = $o->map(function ($r) { return ['ghost' => 1]; }); return response(['order' => $rows]);`, `{ order: Order; ghost: string }`,
			[]string{missing + " ghost"}, nil},
		"an optional name that never comes": {
			`return response(['order' => $o]);`, `{ order: Order; credits?: number }`,
			[]string{"response matches front", "optional in front, not in response: credits"}, []string{missing}},
		"a spread": {
			`return response([...$detail, 'order' => OrderResource::make($o)]);`, `{ order: Order; tasks: string }`,
			[]string{"incomplete"}, []string{missing}},
		"an array joined to another": {
			`return response(['order' => $o] + $extra);`, `{ order: Order; tasks: string }`,
			[]string{"incomplete"}, []string{missing}},
		"one return that cannot be read": {
			`if ($x) { return $this->other(); } return response(['order' => $o]);`, `{ order: Order; tasks: string }`,
			[]string{"incomplete"}, []string{missing}},
		"a list type over an array with its own keys": {
			`return response(['message' => 'ok', 'data' => $o]);`, `Order[]`,
			[]string{"incomplete"}, []string{missing, "response matches front"}},
	} {
		t.Run(name, func(t *testing.T) {
			ctl := "<?php\nnamespace App\\Modules\\Orders\\Http\\Controllers;\nuse App\\Modules\\Orders\\Http\\Resources\\OrderResource;\nclass OrderController {\n    public function show($id) {\n        " + c.method + "\n    }\n}"
			front := "export interface Order {\n  id: number\n  name: string\n}\nexport interface Meta {\n  total: number\n}\nexport const getOrder = (id: number) => axios.get<" + c.front + ">('/api/orders/' + id)\n"
			out, err := code(t, responseContractSetup(t, ctl, envelopeResource, front, false), "contract", map[string]any{"endpoint": "GET /api/orders/1"})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("lacks %q:\n%s", w, out)
				}
			}
			for _, w := range c.not {
				if strings.Contains(out, w) {
					t.Errorf("must not say %q:\n%s", w, out)
				}
			}
		})
	}
}
