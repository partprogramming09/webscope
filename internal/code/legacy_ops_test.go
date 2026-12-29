package code

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// opsSetup is a legacy screen that adds, edits, deletes and exports one table, and a new module with the given service code and routes.
func opsSetup(t *testing.T, service, routes, view string) *Tool {
	t.Helper()
	c := legacySetup(t)
	put := func(base, rel, body string) {
		p := filepath.Join(base, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(c.Legacy, "conf/seq/server/save.php", "<?php\nswitch ($a) {\ncase 'A': $sql = \"INSERT INTO app_seq (\n TIPO, PRE) VALUES ('$t', '$p')\"; break;\ncase 'M': $sql = \"UPDATE app_seq SET PRE = '$p' WHERE TIPO = '$t'\"; break;\ncase 'E': $sql = \"DELETE FROM app_seq WHERE TIPO = '$t'\"; break;\n}\n")
	put(c.Legacy, "conf/seq/js/grid.js", "$.post('../server/save.php', f);\nvar h = \"<a onclick=\\\"ExportToExcel('tbl','x')\\\">EXCEL</a>\";\n// window.print()\n")
	mod := "app/Modules/Configs/Sequences/"
	put(c.Backend, mod+"Routes/api.php", "<?php\nuse App\\Modules\\Configs\\Sequences\\Controllers\\SequencesController;\n"+routes)
	put(c.Backend, mod+"Controllers/SequencesController.php", "<?php\nnamespace App\\Modules\\Configs\\Sequences\\Controllers;\nuse App\\Modules\\Configs\\Sequences\\Models\\Sequence;\nclass SequencesController {\n    public function index() { return Sequence::all(); }\n    public function update($r, $t) {}\n    public function destroy($t) {}\n    public function store($r) {}\n}\n")
	put(c.Backend, mod+"Models/Sequence.php", "<?php\nnamespace App\\Modules\\Configs\\Sequences\\Models;\nclass Sequence extends Model {\n    protected $table = 'app_seq';\n    protected $fillable = ['TIPO', 'PRE'];\n}\n")
	put(c.Backend, mod+"Services/SequenceService.php", "<?php\nclass SequenceService {\n"+service+"\n}\n")
	put(c.Front, "src/modules/configs/sequences/routes/SequencesRoutes.ts", "export default [{ path: '/configs/sequences', component: () => import('@/modules/configs/sequences/views/SequenceList.vue') }]\n")
	put(c.Front, "src/modules/configs/sequences/views/SequenceList.vue", view)
	return c
}

func opsSection(t *testing.T, c *Tool) string {
	t.Helper()
	out, err := code(t, c, "legacy", map[string]any{"path": "conf/seq", "module": "configs/sequences"})
	if err != nil {
		t.Fatal(err)
	}
	_, sec, ok := strings.Cut(out, "## operations")
	if !ok {
		t.Fatalf("no operations section:\n%s", out)
	}
	return sec
}

const seqRoutes = "Route::get('configs/sequences', [SequencesController::class, 'index']);\nRoute::put('configs/sequences/{t}', [SequencesController::class, 'update']);\n"

func TestLegacySaysWhichOperationsAndOutputsTheNewModuleLacks(t *testing.T) {
	const view = "<template><v-btn @click=\"save\">Save</v-btn></template>\n"
	cases := []struct {
		name, service, routes, view string
		want, not                   []string
	}{
		{"only edits", "// Sequence::create( and ->delete( in a comment\nfunction u($m, $d) { $m->update($d); Cache::delete('k'); Carbon::create(2026); }", seqRoutes, view,
			[]string{"app_seq: legacy insert, update, delete; not seen in new: insert, delete", "excel or csv: legacy js/grid.js:2; not seen in new"}, []string{"pdf or print"}},
		{"all of them", "function c($d) { return Sequence::create($d); }\nfunction u($m, $d) { $m->fill($d)->save(); }\nfunction d($m) { $m->delete(); }", seqRoutes,
			"<template><v-btn @click=\"exportExcel\">Excel</v-btn></template>\n",
			[]string{"kinds of write seen in new, not what they do: app_seq (insert, update, delete)", "excel or csv: legacy js/grid.js:2; seen in new"}, []string{"not seen in new"}},
		{"new Model and save, delete by an endpoint whose service is elsewhere", "function c() { $m = new Sequence(); $m->save(); }",
			seqRoutes + "Route::delete('configs/sequences/{t}', [SequencesController::class, 'destroy']);\n", view,
			[]string{"kinds of write seen in new, not what they do: app_seq (insert, update, delete)"}, nil},
		{"a cache check before the create", "function c($d) { if (Cache::has('k')) { return Sequence::create($d); } }", seqRoutes, view,
			[]string{"not seen in new: delete"}, []string{"insert, delete"}},
		{"another object saved in the same statement", "function c($o) { $x = (new Sequence)->getTable() . $o->save(); }", seqRoutes, view,
			[]string{"not seen in new: insert, delete"}, nil},
		{"save alone is an edit", "function c($m) { $n = (new Sequence)->getConnectionName(); $m->save(); }", seqRoutes, view,
			[]string{"not seen in new: insert, delete"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sec := opsSection(t, opsSetup(t, tc.service, tc.routes, tc.view))
			for _, w := range tc.want {
				if !strings.Contains(sec, w) {
					t.Errorf("lacks %q:\n%s", w, sec)
				}
			}
			for _, n := range tc.not {
				if strings.Contains(sec, n) {
					t.Errorf("must not contain %q:\n%s", n, sec)
				}
			}
		})
	}
}

// A module with every operation of the legacy may still filter, sort or round another way: the answer ends saying that none of it was compared.
func TestLegacyEndsWithWhatItDidNotCompare(t *testing.T) {
	const last = "not compared: filters, what the list opens with, order, rounding, required fields and lengths, error messages. Next: read "
	full := opsSetup(t, "function c($d) { return Sequence::create($d); }\nfunction u($m, $d) { $m->fill($d)->save(); }\nfunction d($m) { $m->delete(); }", seqRoutes, "")
	partial := opsSetup(t, "function u($m, $d) { $m->update($d); }", seqRoutes, "")
	for name, c := range map[string]*Tool{"every operation seen": full, "some missing": partial} {
		out, err := code(t, c, "legacy", map[string]any{"path": "conf/seq", "module": "configs/sequences"})
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(out, "\n")
		got := lines[len(lines)-1]
		if !strings.HasPrefix(got, last) || !strings.Contains(got, "conf/seq") || !strings.Contains(got, "app/Modules/Configs/Sequences/") {
			t.Errorf("%s: the last line is %q", name, got)
		}
		if strings.Contains(out, "all seen in new") {
			t.Errorf("%s: «all seen» reads as «no differences»:\n%s", name, out)
		}
	}
	for name, args := range map[string]map[string]any{
		"no module":         {"path": "conf/seq"},
		"no module matches": {"path": "conf/seq", "module": "zzz"},
	} {
		if out, err := code(t, full, "legacy", args); err != nil || strings.Contains(out, "what the list opens with") {
			t.Errorf("%s: nothing was compared, so there is nothing to add: %v\n%s", name, err, out)
		}
	}
}

// The model may live in a shared folder whose services write other tables: that is said, and is not taken for what the screens can do.
func TestLegacyDoesNotTakeWhatASharedFolderWritesForTheModule(t *testing.T) {
	c := opsSetup(t, "function u($m, $d) { $m->update($d); }", seqRoutes, "")
	shared := filepath.Join(c.Backend, "app/Modules/Shared/Seq")
	for _, d := range []string{"Models", "Services"} {
		if err := os.MkdirAll(filepath.Join(shared, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mod := filepath.Join(c.Backend, "app/Modules/Configs/Sequences")
	for f, body := range map[string]string{
		filepath.Join(shared, "Models/Sequence.php"):              "<?php\nnamespace App\\Modules\\Shared\\Seq\\Models;\nclass Sequence extends Model {\n    protected $table = 'app_seq';\n}\n",
		filepath.Join(shared, "Services/OtherService.php"):        "<?php\nclass OtherService { function d() { Other::first()->delete(); } }\n",
		filepath.Join(mod, "Controllers/SequencesController.php"): "<?php\nnamespace App\\Modules\\Configs\\Sequences\\Controllers;\nuse App\\Modules\\Shared\\Seq\\Models\\Sequence;\nuse App\\Modules\\Configs\\Sequences\\Services\\SequenceService;\nclass SequencesController {\n    public function __construct(private SequenceService $s) {}\n    public function index() { return Sequence::all(); }\n    public function update($r, $t) {}\n}\n",
		filepath.Join(mod, "Services/SequenceService.php"):        "<?php\nnamespace App\\Modules\\Configs\\Sequences\\Services;\nuse App\\Modules\\Shared\\Seq\\Models\\Sequence;\nclass SequenceService { function u($m, $d) { $m->update($d); } }\n",
	} {
		if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(mod, "Models/Sequence.php")); err != nil {
		t.Fatal(err)
	}
	sec := opsSection(t, c)
	if !strings.Contains(sec, "not seen in new: insert, delete (delete seen in app/Modules/Shared/Seq/") {
		t.Errorf("a delete of the shared folder is not one of the module:\n%s", sec)
	}
}

func TestLegacyFindsTheCallerOfARelativeAddressAndTheTableBehindASchema(t *testing.T) {
	c := opsSetup(t, "", seqRoutes, "")
	if err := os.WriteFile(filepath.Join(c.Legacy, "conf/seq/server/log.php"), []byte("<?php\n$db->query(\"INSERT INTO other_db.app_log SET usuario = 1, accion = 'x'\");\n$db->query('INSERT INTO app_log SET maquina = 1'); $not_a_column = 2;\n$db->query('select * from `other_db`.`app_users` u');\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := code(t, c, "legacy", map[string]any{"path": "conf/seq"})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"server/save.php <- conf/seq/js/grid.js:1 ajax", "no caller found: server/log.php"} {
		if !strings.Contains(out, w) {
			t.Errorf("lacks %q:\n%s", w, out)
		}
	}
	w, r := tablesOf(filepath.Join(c.Legacy, "conf/seq/server/log.php"), map[string][]string{})
	if strings.Join(w, ",") != "app_log" || strings.Join(r, ",") != "app_users" {
		t.Errorf("the table is the name after the schema: W %v R %v", w, r)
	}
	if cols := columnsOf(filepath.Join(c.Legacy, "conf/seq/server/log.php"), readLines(t, filepath.Join(c.Legacy, "conf/seq/server/log.php"))); strings.Join(cols["app_log"], ",") != "usuario,accion,maquina" {
		t.Errorf("INSERT ... SET names its columns: %v", cols)
	}
}

func readLines(t *testing.T, f string) map[string][]string {
	t.Helper()
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]string{f: strings.Split(string(b), "\n")}
}

// A column under $guarded is one that mass assignment refuses: naming it there writes nothing.
func TestLegacyDoesNotCountAGuardedColumnAsWritten(t *testing.T) {
	c := opsSetup(t, "", seqRoutes, "")
	p := filepath.Join(c.Backend, "app/Modules/Configs/Sequences/Models/Sequence.php")
	if err := os.WriteFile(p, []byte("<?php\nnamespace App\\Modules\\Configs\\Sequences\\Models;\nclass Sequence extends Model {\n    protected $table = 'app_seq';\n    protected $fillable = ['TIPO'];\n    protected $guarded = ['PRE'];\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := code(t, c, "legacy", map[string]any{"path": "conf/seq", "module": "configs/sequences"})
	if err != nil {
		t.Fatal(err)
	}
	if _, reads, _ := strings.Cut(out, "never assigned or filled"); !strings.Contains(strings.SplitN(reads, "written in the backend", 2)[0], "app_seq: pre") {
		t.Errorf("pre is only guarded:\n%s", out)
	}
}
