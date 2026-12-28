package code

import (
	"path/filepath"
	"strings"
	"testing"
)

func responseContractSetup(t *testing.T, ctlBody, resBody, frontTS string, snake bool) *Tool {
	t.Helper()
	back := t.TempDir()
	front := t.TempDir()

	put(t, filepath.Join(back, "app/Modules/Orders/Routes/api.php"), `<?php
use App\Modules\Orders\Http\Controllers\OrderController;
Route::get('/orders', [OrderController::class, 'index']);
Route::get('/orders/{id}', [OrderController::class, 'show']);
Route::post('/orders', [OrderController::class, 'store']);
`)
	put(t, filepath.Join(back, "app/Modules/Orders/Http/Controllers/OrderController.php"), ctlBody)
	if resBody != "" {
		put(t, filepath.Join(back, "app/Modules/Orders/Http/Resources/OrderResource.php"), resBody)
	}
	if snake {
		put(t, filepath.Join(front, "package.json"), `{"dependencies":{"axios":"^1","axios-case-converter":"^1"}}`)
	}
	put(t, filepath.Join(front, "src/modules/orders/api/orders.ts"), frontTS)
	return &Tool{Backend: back, Front: front}
}

func TestContractChecksResponseFieldsAgainstResourceAndFlagsMismatches(t *testing.T) {
	ctl := `<?php
namespace App\Modules\Orders\Http\Controllers;
use App\Modules\Orders\Http\Resources\OrderResource;
class OrderController {
    public function show($id) {
        return new OrderResource($order);
    }
    public function index() {
        return OrderResource::collection($orders);
    }
}`
	res := `<?php
namespace App\Modules\Orders\Http\Resources;
class OrderResource {
    public function toArray($request) {
        return [
            'id' => $this->id,
            'customer_name' => $this->customer_name,
            'total_amount' => $this->total_amount,
        ];
    }
}`
	front := `
export interface OrderView {
  id: number
  customerName: string
  totalAmount: number
  customerNam: string
  ghostField: string
}
export interface OrderItem {
  id: number
  customerName: string
  totalAmount: number
}
export const getOrder = (id: number) => axios.get<OrderView>('/api/orders/' + id)
export const listOrders = () => axios.get<OrderItem[]>('/api/orders')
`
	c := responseContractSetup(t, ctl, res, front, true)

	// Mismatch case on GET /api/orders/1
	out, err := code(t, c, "contract", map[string]any{"endpoint": "GET /api/orders/1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"response OrderResource",
		"3 keys",
		"expected by front, not in response:",
		"customer_nam",
		"ghost_field",
		"near names:",
		"customer_nam",
		"customer_name",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("GET mismatch contract lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "not in response: id") || strings.Contains(out, "total_amount") {
		t.Errorf("matching fields must not be flagged as missing:\n%s", out)
	}

	// Clean match case on GET /api/orders (collection + OrderItem[])
	outOK, err := code(t, c, "contract", map[string]any{"endpoint": "GET /api/orders"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(outOK, "response matches front") {
		t.Errorf("clean collection match must say 'response matches front':\n%s", outOK)
	}
	if strings.Contains(outOK, "expected by front, not in response:") {
		t.Errorf("clean collection match must not flag missing fields:\n%s", outOK)
	}
}

func TestContractChecksDirectJsonResponseOnPost(t *testing.T) {
	ctl := `<?php
namespace App\Modules\Orders\Http\Controllers;
class OrderController {
    public function store(Request $request) {
        $request->validate(['name' => 'required|string']);
        return response()->json([
            'ok' => true,
            'order_id' => 12,
        ]);
    }
}`
	front := `
export interface SaveResp {
  ok: boolean
  orderId: number
  missingKey: string
}
export const saveOrder = (name: string) => axios.post<SaveResp>('/api/orders', { name })
`
	c := responseContractSetup(t, ctl, "", front, true)
	out, err := code(t, c, "contract", map[string]any{"endpoint": "POST /api/orders"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"response json", "2 keys", "expected by front, not in response:", "missing_key"} {
		if !strings.Contains(out, want) {
			t.Errorf("POST json response contract lacks %q:\n%s", want, out)
		}
	}
}

func TestContractMarksDynamicResponseAndAnyFrontTypeAsIncompleteWithoutFalsePositives(t *testing.T) {
	ctl := `<?php
namespace App\Modules\Orders\Http\Controllers;
use App\Modules\Orders\Http\Resources\OrderResource;
class OrderController {
    public function show($id) {
        return response()->json($order);
    }
    public function index() {
        return OrderResource::collection($orders);
    }
}`
	res := `<?php
namespace App\Modules\Orders\Http\Resources;
class OrderResource {
    public function toArray($request) {
        return array_merge(parent::toArray($request), [
            'extra' => 1,
        ]);
    }
}`
	front := `
export interface OrderView {
  id: number
  ghostField: string
}
export const getOrder = (id: number) => axios.get<OrderView>('/api/orders/' + id)
export const listOrders = () => axios.get<OrderView[]>('/api/orders')
`
	c := responseContractSetup(t, ctl, res, front, false)

	outDyn, err := code(t, c, "contract", map[string]any{"endpoint": "GET /api/orders/1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(outDyn, "incomplete") || strings.Contains(outDyn, "expected by front, not in response:") {
		t.Errorf("dynamic json($order) must be marked incomplete and not flag missing fields:\n%s", outDyn)
	}

	outMerge, err := code(t, c, "contract", map[string]any{"endpoint": "GET /api/orders"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(outMerge, "incomplete") || strings.Contains(outMerge, "expected by front, not in response:") {
		t.Errorf("non-literal Resource (array_merge/parent::toArray) must be incomplete and not flag missing fields:\n%s", outMerge)
	}

	// Dynamic front type <any> against a literal Resource must also be marked incomplete without flagging missing fields.
	litRes := `<?php
namespace App\Modules\Orders\Http\Resources;
class OrderResource {
    public function toArray($request) {
        return ['id' => $this->id];
    }
}`
	cAny := responseContractSetup(t, ctl, litRes, `export const listOrders = () => axios.get<any>('/api/orders')`, false)
	outAny, err := code(t, cAny, "contract", map[string]any{"endpoint": "GET /api/orders"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(outAny, "incomplete") || strings.Contains(outAny, "expected by front, not in response:") {
		t.Errorf("front response <any> must be marked incomplete without flagging missing fields:\n%s", outAny)
	}
}
