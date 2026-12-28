package code

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A long array puts most of its keys far from the call that writes them.
func TestConsumersFollowsALongArrayToTheCallThatHoldsIt(t *testing.T) {
	far := strings.Repeat("            'other' => 1,\n", 6)
	for _, tc := range []struct{ name, want, body string }{
		{"create", "WRITES", "Item::create([\n" + far + "'price' => $d['p'],\n" + far + "]);"},
		{"update", "WRITES", "$item->update([\n" + far + "'price' => (string) ($d['p'] ?? ''),\n" + far + "]);"},
		{"second array of updateOrCreate", "WRITES", "Item::updateOrCreate(['id' => 1], [\n" + far + "'price' => 1,\n" + far + "]);"},
		{"list of rows", "WRITES", "DB::table('items')->insert([[\n" + far + "'price' => 1,\n" + far + "]]);"},
		{"brackets in texts and comments", "WRITES", "Item::create([\n'a' => 'x ] ) }', // ]);\n" + far + "'price' => 1,\n" + far + "]);"},
		{"array_filter", "WRITES", "Item::create(array_filter([\n" + far + "'price' => 1,\n" + far + "]));"},
		{"arrow function", "WRITES", "Item::insert($rows->map(fn ($r) => [\n" + far + "'price' => $r->p,\n" + far + "])->all());"},
		{"variable", "WRITES", "$data = [\n" + far + "'price' => 1,\n" + far + "];\nItem::create($data);"},
		{"rows gathered in a loop", "WRITES", "foreach ($x as $y) {\n$rows[] = [\n" + far + "'price' => 1,\n" + far + "];\n}\nItem::insert($rows);"},

		{"model called Service", "WRITES", "Service::create([\n" + far + "'price' => 1,\n" + far + "]);"},
		{"model held in $service", "WRITES", "$service->update([\n" + far + "'price' => 1,\n" + far + "]);"},
		{"relation", "WRITES", "$this->items()->create([\n" + far + "'price' => 1,\n" + far + "]);"},

		{"fields given to a new service", "READS", "(new ItemService)->create([\n" + far + "'price' => 1,\n" + far + "]);"},
		{"fields given to an injected service", "READS", "$this->itemService->update($item, [\n" + far + "'price' => 1,\n" + far + "]);"},
		{"fields given to a service in a variable", "READS", "$itemService->update($id, [\n" + far + "'price' => 1,\n" + far + "]);"},
		{"fields given to its own create", "READS", "$this->create([\n" + far + "'price' => 1,\n" + far + "]);"},
		{"method that only starts like a write", "READS", "$x->createItemLine($id, [\n" + far + "'price' => 1,\n" + far + "]);"},
		{"returned array", "READS", "$item->update(['a' => 1]);\n" + far + "return [\n" + far + "'price' => 1,\n];"},
		{"nested under another column", "READS", "Item::create([\n" + far + "'meta' => [\n" + far + "'price' => 1,\n" + far + "],\n]);"},
		{"nested in a condition", "READS", "Item::create([\n" + far + "'meta' => $x ? [] : [\n" + far + "'price' => 1,\n" + far + "],\n]);"},
		{"argument of another call", "READS", "Item::create([\n" + far + "'total' => $this->sum([\n" + far + "'price' => 1,\n" + far + "]),\n]);"},
		{"filter before an update", "READS", "Item::where([\n" + far + "'price' => 1,\n" + far + "])->update(['a' => 1]);"},
		{"variable stored under another column", "READS", "$data = [\n" + far + "'price' => 1,\n" + far + "];\nItem::create(['meta' => $data]);"},
		{"variable replaced before the write", "READS", "$data = [\n" + far + "'price' => 1,\n" + far + "];\n$data = [];\n" + far + "Item::create($data);"},
		{"variable of another method", "READS", "$data = [\n" + far + "'price' => 1,\n" + far + "];\n}\nfunction other($data) {\nItem::create($data);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			src := "<?php\nclass S\n{\n    public function run($d)\n    {\n" + tc.body + "\n    }\n}\n"
			if err := os.WriteFile(filepath.Join(root, "S.php"), []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := code(t, &Tool{Backend: root}, "consumers", map[string]any{"column_only": "price"})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, "  "+tc.want+" ") {
				t.Errorf("want %s:\n%s", tc.want, out)
			}
		})
	}
}

func TestResourceAliasesReadAColumnWithADefault(t *testing.T) {
	got := resourceAliases(`return [
            'notes' => $this->NOTAS ?? '',
            'qty' => $this->CANT ?? 0,
            'tax' => $this->IVA ?? null,
            'last' => $this->FIN ?? 'x'
            , 'either' => $this->A ?? $this->B,
            'joined' => $this->A ?? '' . $this->B,
        ];`)
	want := map[string]string{"notes": "NOTAS", "qty": "CANT", "tax": "IVA", "last": "FIN"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s -> %q, want %q", k, got[k], v)
		}
	}
}
