package code

import (
	"reflect"
	"slices"
	"testing"
)

func TestFieldColumnsReadsTheFilesTheControllerReaches(t *testing.T) {
	const m = "app/Modules/Crm/Quotes/"
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"artisan":                             "",
		m + "Routes/api.php":                  "<?php\nuse App\\Modules\\Crm\\Quotes\\Controllers\\QuoteController;\nRoute::apiResource('quotes', QuoteController::class);\n",
		m + "Controllers/QuoteController.php": "<?php\nuse App\\Modules\\Crm\\Quotes\\Services\\QuoteService;\nuse App\\Modules\\Crm\\Quotes\\Resources\\QuoteResource;\nclass QuoteController { function store() {} }\n",
		m + "Resources/QuoteResource.php":     "<?php\nreturn ['kind' => $this->SUBTIPO,\n 'notes' => $this->OBS,\n];\n",
		m + "Services/QuoteService.php": `<?php
$q->create([
  'OFICINA' => $data['office'] ?? null,
  'NOTAS' => $request->input('notes'),
  'TOTAL' => (float) $request->total,
  'CREADO' => $now->format('Y'),
  'YO' => $this->mine,
  // 'VIEJA' => $data['old'],
]);
$row->MONEDA = $data['currency'];
`,
		m + "Services/Unrelated.php": "<?php\n$x = ['AJENA' => $data['office']];\n",
	})
	c := &Tool{Backend: dir}
	got := c.FieldColumns("PUT", "/demo/api/quotes/059")
	for _, v := range got {
		slices.Sort(v)
	}
	want := map[string][]string{"kind": {"SUBTIPO"}, "notes": {"NOTAS", "OBS"}, "office": {"OFICINA"}, "total": {"TOTAL"}, "currency": {"MONEDA"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	if got := c.FieldColumns("POST", "/api/nothing"); got != nil {
		t.Errorf("an address with no route gave %v", got)
	}
	if got := (&Tool{}).FieldColumns("POST", "/api/quotes"); got != nil {
		t.Errorf("no backend gave %v", got)
	}
}
