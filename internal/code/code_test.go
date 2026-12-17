package code

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/partprogramming09/webscope/internal/db"
	"github.com/partprogramming09/webscope/internal/input"
)

// codeSetup is a small Laravel-like tree with traps: a .env that names the column, a vendor folder, a symlinked file and a symlinked folder that
// point outside the root, and a SQLite table. outside holds a file with the column that must never be listed.
func codeSetup(t *testing.T) *Tool {
	t.Helper()
	root, outside := t.TempDir(), t.TempDir()
	write := func(base, rel, body string) {
		p := filepath.Join(base, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(root, "app/Models/Quote.php", "<?php\nclass Quote extends Model {\n    protected $table = 'quotes';\n}\n")
	write(root, "app/Services/QuoteService.php", "<?php\nclass QuoteService {\n  function show(Quote $q) {\n    return $q->estado;\n  }\n  function close($q) {\n\n    $q->update(['estado' => 'BORRADO']);\n\n  }\n}\n")
	write(root, "app/Resources/PlainResource.php", "<?php\nreturn ['state' => $this->estado];\n") // reads the column without naming the table or the model
	write(root, "app/Elsewhere/NotAResource.php", "<?php\n$y = $x->estado;\n")
	write(root, "app/Http/QuoteResource.php", "<?php // resource of a Quote\nreturn ['estado' => $this->estado, 'code' => $this->code];\n") // reads only
	write(root, "app/Other.php", "<?php\n$x = 'estado'; // does not name the table or the model\n")
	write(root, ".env", "DB_PASSWORD=hunter2\nestado='SECRET_IN_ENV'\n")
	write(root, "config/.env.php", "<?php 'estado' // quotes SECRET_IN_DOTENV_PHP\n")
	write(root, "vendor/lib/Quote.php", "<?php // quotes 'estado' SECRET_IN_VENDOR\n")
	write(root, "storage/framework/Quote.php", "<?php // quotes 'estado' SECRET_IN_STORAGE\n")
	write(outside, "leak.php", "<?php // quotes 'estado' SECRET_OUTSIDE\n")
	write(outside, "dir/leak2.php", "<?php // quotes 'estado' SECRET_OUTSIDE_DIR\n")
	if err := os.Symlink(filepath.Join(outside, "leak.php"), filepath.Join(root, "app/link.php")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "dir"), filepath.Join(root, "app/linkdir")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "app.db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, q := range []string{
		"CREATE TABLE quotes (id TEXT, estado TEXT NOT NULL DEFAULT 'X', code TEXT, empty_col TEXT, nota TEXT)",
		"INSERT INTO quotes VALUES ('1', 'A', '007', NULL, 'SECRET_CELL_VALUE')",
		"INSERT INTO quotes VALUES ('2', 'B', '', NULL, NULL)",
		"INSERT INTO quotes VALUES ('3', 'C', NULL, NULL, '')",
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return &Tool{Src: &db.Source{URL: "sqlite://" + path}, Backend: root}
}

func code(t *testing.T, c *Tool, action string, args map[string]any) (string, error) {
	t.Helper()
	return c.run(context.Background(), input.Args{Action: action, Args: args})
}

func TestConsumersListsReadersAndWritersWithFileAndLine(t *testing.T) {
	out, err := code(t, codeSetup(t), "consumers", map[string]any{"table": "quotes", "column": "estado"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"model: Quote", "app/Services/QuoteService.php:4", "READS/WRITES", "app/Http/QuoteResource.php:2", "READS "} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Other.php") {
		t.Errorf("a file that names neither the table nor its model must not be searched:\n%s", out)
	}
	if !strings.Contains(out, "estimate") {
		t.Errorf("the answer must say it is an estimate:\n%s", out)
	}
}

func TestClassifyJudgesTheLineOfTheColumnNotOnlyItsNeighbours(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		lines      []string
		at         int
	}{
		{"assignment", "WRITES", []string{"$quote->ESTADO = 'X';"}, 1},
		{"compound assignment", "WRITES", []string{"$quote->ESTADO .= 'X';"}, 1},
		{"null coalescing assignment", "WRITES", []string{"$quote->ESTADO ??= 'X';"}, 1},
		{"assignment at the end of the line", "WRITES", []string{"$quote->ESTADO ="}, 1},
		{"comparison", "READS", []string{"if ($quote->ESTADO == 'X') {"}, 1},
		{"strict comparison", "READS", []string{"if ($quote->ESTADO === 'X') {"}, 1},
		{"negated comparison", "READS", []string{"if ($quote->ESTADO !== 'X') {"}, 1},
		{"comparison next to an update", "READS", []string{"if ($quote->ESTADO === 'DO_ASIGNADO' && ! empty($quote->do)) {", "  $quote->update(['x' => 1]);"}, 1},
		{"read into an array next to a create", "READS", []string{"Quote::create([", "  'status' => $quote->ESTADO,", "]);"}, 2},
		{"key of a create", "WRITES", []string{"Quote::create([", "  'ESTADO' => $data['status'],", "]);"}, 2},
		{"key of an update", "WRITES", []string{"$q->update([", "  'ESTADO' => 'INACTIVO',", "]);"}, 2},
		{"key with no write call around", "READS", []string{"return ['ESTADO' => $row->x];"}, 1},
		{"filter next to an update of another column", "READS", []string{"Quote::where('ESTADO', 'A')->update(['MONEDA' => 'USD']);"}, 1},
		{"read next to a save", "READS", []string{"$x = $quote->ESTADO;", "$quote->save();"}, 1},
	} {
		if got := classify(tc.lines, tc.at, "ESTADO"); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestConsumersNeverReadsOutsideTheRootNorEnvNorVendor(t *testing.T) {
	c := codeSetup(t)
	for _, args := range []map[string]any{{"table": "quotes", "column": "estado"}, {"column_only": "estado"}} {
		out, err := code(t, c, "consumers", args)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"SECRET_IN_ENV", "hunter2", "SECRET_IN_DOTENV_PHP", "SECRET_IN_VENDOR", "SECRET_IN_STORAGE", "SECRET_OUTSIDE", "link.php", "linkdir", ".env"} {
			if strings.Contains(out, secret) {
				t.Errorf("%v: the answer shows %q:\n%s", args, secret, out)
			}
		}
	}
}

func TestConsumersTreatsTheColumnAsTextNotAsARegularExpression(t *testing.T) {
	c := codeSetup(t)
	out, err := code(t, c, "consumers", map[string]any{"table": "quotes", "column": "est.do"})
	if err != nil || strings.Contains(out, "QuoteService.php") {
		t.Errorf("a dot is a dot: %q, %v", out, err)
	}
	if _, err = code(t, c, "consumers", map[string]any{"table": "quotes", "column": "(["}); err != nil && strings.Contains(err.Error(), "regexp") {
		t.Errorf("a column with regular expression characters must not break: %v", err)
	}
}

func TestConsumersRefusesWhatItCannotSearch(t *testing.T) {
	c := codeSetup(t)
	if _, err := code(t, c, "consumers", map[string]any{"table": "nope", "column": "estado"}); err == nil || !strings.Contains(err.Error(), "no backend file uses the table nope") {
		t.Errorf("a table nobody uses: %v", err)
	}
	if _, err := code(t, c, "consumers", map[string]any{"table": "quotes; DROP", "column": "estado"}); err == nil || !strings.Contains(err.Error(), "not valid") {
		t.Errorf("the table name: %v", err)
	}
	if _, err := code(t, &Tool{Src: c.Src}, "consumers", map[string]any{"table": "quotes", "column": "estado"}); err == nil || !strings.Contains(err.Error(), "WEBSCOPE_BACKEND") {
		t.Errorf("without WEBSCOPE_BACKEND: %v", err)
	}
	if out, err := code(t, c, "consumers", map[string]any{"table": "quotes", "column": "id"}); err != nil || !strings.Contains(out, "short") {
		t.Errorf("a short column is searched with a warning: %q, %v", out, err)
	}
}

func TestFieldsGivesTypeNullCountsAndWhoUsesEachColumnButNeverAValue(t *testing.T) {
	out, err := code(t, codeSetup(t), "fields", map[string]any{"table": "quotes"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"quotes: 3 rows", "model Quote", "estado\tTEXT\tNO\t", "3/3", "code\tTEXT\tYES\t", "1/3", "empty_col", "0/3", "no value in any row", "nota\t", "nobody names it"} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "SECRET_CELL_VALUE") || strings.Contains(out, "007") {
		t.Errorf("fields shows counts, never a stored value:\n%s", out)
	}
	if !strings.Contains(out, "estado\tTEXT\tNO\t'X'\t3/3\t2 / 1") {
		t.Errorf("estado is read by QuoteResource and written (and read) by QuoteService; the writer file is not counted again as reader:\n%s", out)
	}
}

func TestFieldsWorksWithoutTheBackendAndSaysSo(t *testing.T) {
	c := codeSetup(t)
	c.Backend = ""
	out, err := code(t, c, "fields", map[string]any{"table": "quotes"})
	if err != nil || !strings.Contains(out, "WEBSCOPE_BACKEND") || !strings.Contains(out, "estado") {
		t.Errorf("%q, %v", out, err)
	}
	if _, err := code(t, c, "fields", map[string]any{"table": "no_such_table"}); err == nil {
		t.Error("a table that does not exist must fail")
	}
	if _, err := code(t, c, "fields", map[string]any{"table": "quotes) --"}); err == nil || !strings.Contains(err.Error(), "not valid") {
		t.Errorf("the table name: %v", err)
	}
}

func TestCodeRefusesAnUnknownActionAndNamesTheList(t *testing.T) {
	if _, err := code(t, codeSetup(t), "run", nil); err == nil || !strings.Contains(err.Error(), "fields") || !strings.Contains(err.Error(), "consumers") {
		t.Errorf("%v", err)
	}
}

func TestCodeAcceptsTheArgumentsAtTheTopLevelToo(t *testing.T) {
	cases := map[string]string{
		"nested":    `{"action":"consumers","args":{"table":"quotes","column":"estado"}}`,
		"top level": `{"action":"consumers","table":"quotes","column":"estado"}`,
		"args win":  `{"action":"consumers","table":"nope","args":{"table":"quotes","column":"estado"}}`,
		"mixed":     `{"action":"consumers","column":"estado","args":{"table":"quotes"}}`,
	}
	c := codeSetup(t)
	want, err := code(t, c, "consumers", map[string]any{"table": "quotes", "column": "estado"})
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range cases {
		var in input.Args
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, err := c.run(context.Background(), in)
		if err != nil || got != want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	for _, raw := range []string{`{"action":1}`, `{"action":"fields","args":"x"}`} {
		if err := json.Unmarshal([]byte(raw), &input.Args{}); err == nil {
			t.Errorf("%s is accepted", raw)
		}
	}
}

func TestFieldsCutsAnAnswerThatIsTooBigAndSaysSo(t *testing.T) {
	c := codeSetup(t)
	path := strings.TrimPrefix(c.Src.URL, "sqlite://")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	cols := make([]string, 400)
	for i := range cols {
		cols[i] = fmt.Sprintf("column_number_%03d_with_a_long_name TEXT", i)
	}
	if _, err := conn.Exec("CREATE TABLE wide (" + strings.Join(cols, ", ") + ")"); err != nil {
		t.Fatal(err)
	}
	out, err := code(t, c, "fields", map[string]any{"table": "wide"})
	if err != nil || len(out) > input.MaxAnswer-tenantLine || !strings.Contains(out, "columns shown") {
		t.Errorf("%d bytes: %v\n%.300s", len(out), err, out)
	}
}

// writeDB is a writable connection to the SQLite file of c: the tool itself only reads, the test plays the part of "an action on the screen".
func writeDB(t *testing.T, c *Tool) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", strings.TrimPrefix(c.Src.URL, "sqlite://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestSnapSaysNothingChangedWhenNothingDid(t *testing.T) {
	c := codeSetup(t)
	out, err := code(t, c, "snap", map[string]any{"name": "q", "sql": "SELECT id, estado, nota FROM quotes", "key": "id"})
	if err != nil || !strings.Contains(out, "3 rows") {
		t.Fatalf("%q, %v", out, err)
	}
	if out, err = code(t, c, "snap_diff", map[string]any{"name": "q"}); err != nil || !strings.Contains(out, "no changes") {
		t.Errorf("%q, %v", out, err)
	}
}

func TestSnapShowsNewDeletedAndChangedRowsWithBeforeAndAfter(t *testing.T) {
	c := codeSetup(t)
	if _, err := code(t, c, "snap", map[string]any{"name": "q", "sql": "SELECT id, estado, nota, code FROM quotes", "key": "id"}); err != nil {
		t.Fatal(err)
	}
	conn := writeDB(t, c)
	for _, q := range []string{
		"UPDATE quotes SET estado = 'Z' WHERE id = '1'",
		"UPDATE quotes SET nota = '' WHERE id = '2'", // NULL to empty: a change, and it must be visible
		"DELETE FROM quotes WHERE id = '3'",
		"INSERT INTO quotes (id, estado, nota, code) VALUES ('4', 'N', 'ñandú 😀', '9')",
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	out, err := code(t, c, "snap_diff", map[string]any{"name": "q"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"3 rows before, 3 now", "changed 1: estado A → Z", "changed 2: nota \\N → ''", "deleted 3", "new 4:", "ñandú 😀"} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "code 007") || strings.Contains(out, "changed 1: estado A → Z, code") {
		t.Errorf("a column that did not change must not be listed:\n%s", out)
	}
}

func TestSnapOfAMissingColumnListsTheRealColumnsLikeQueryDoes(t *testing.T) {
	res, _, err := codeSetup(t).Handle(context.Background(), nil, input.Args{Action: "snap", Args: map[string]any{"name": "q", "sql": "SELECT id FROM quotes WHERE nombre = 'x'"}})
	if err != nil || !res.IsError {
		t.Fatalf("a missing column is an error result: %v %v", res, err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	for _, want := range []string{"Failed: ", "Columns of the tables in FROM/JOIN: quotes(", "estado", "SHOW COLUMNS FROM table"} {
		if !strings.Contains(text, want) {
			t.Errorf("lacks %q: %s", want, text)
		}
	}
	if strings.Contains(text, "code(help)") {
		t.Errorf("a SQL failure must not send to code(help): %s", text)
	}
}

func TestRowsOfAMissingColumnListsTheRealColumns(t *testing.T) {
	where := map[string]any{"nombre": "x"}
	res, _, err := codeSetup(t).Handle(context.Background(), nil, input.Args{Action: "rows", Args: map[string]any{"table": "quotes", "a": where, "b": where}})
	if err != nil || !res.IsError {
		t.Fatalf("a missing column is an error result: %v %v", res, err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	for _, want := range []string{"Columns of the tables in FROM/JOIN: quotes(", "estado", "SHOW COLUMNS FROM table"} {
		if !strings.Contains(text, want) {
			t.Errorf("lacks %q: %s", want, text)
		}
	}
}

func TestSnapRefusesWhatItCannotCompareNorKeepSafely(t *testing.T) {
	c := codeSetup(t)
	if _, err := code(t, c, "snap", map[string]any{"name": "q", "sql": "DELETE FROM quotes"}); err == nil {
		t.Error("a statement that is not a read must be refused")
	}
	if _, err := code(t, c, "snap", map[string]any{"name": "q", "sql": "SELECT estado FROM quotes", "key": "estado"}); err != nil {
		t.Errorf("distinct values are a valid key: %v", err)
	}
	if _, err := code(t, c, "snap", map[string]any{"name": "dup", "sql": "SELECT id, estado FROM quotes UNION ALL SELECT id, estado FROM quotes"}); err == nil || !strings.Contains(err.Error(), "not unique") {
		t.Errorf("a key that repeats: %v", err)
	}
	if _, err := code(t, c, "snap", map[string]any{"name": "bad name!", "sql": "SELECT id FROM quotes"}); err == nil || !strings.Contains(err.Error(), "not valid") {
		t.Errorf("the name: %v", err)
	}
	if _, err := code(t, c, "snap", map[string]any{"name": "k", "sql": "SELECT id FROM quotes", "key": "nope"}); err == nil || !strings.Contains(err.Error(), "key") {
		t.Errorf("a key that is not a column: %v", err)
	}
	if _, err := code(t, c, "snap_diff", map[string]any{"name": "missing"}); err == nil || !strings.Contains(err.Error(), "q") {
		t.Errorf("an unknown snapshot names the known ones: %v", err)
	}
}

func TestSnapSaysWhichColumnsCouldBeTheKeyWhenOneRepeats(t *testing.T) {
	c := codeSetup(t)
	_, err := code(t, c, "snap", map[string]any{"name": "dup2", "sql": "SELECT estado AS t, id FROM quotes UNION ALL SELECT estado, id FROM quotes", "key": "t"})
	if err == nil || !strings.Contains(err.Error(), "is not unique") {
		t.Fatalf("t repeats: %v", err)
	}
	_, err = code(t, c, "snap", map[string]any{"name": "dup3", "sql": "SELECT id, 'a' AS part FROM quotes UNION ALL SELECT id, 'b' FROM quotes", "key": "id"})
	if err == nil || !strings.Contains(err.Error(), `together these are: key "id,part"`) {
		t.Errorf("no single column is unique: a pair must be named: %v", err)
	}
	_, err = code(t, c, "snap", map[string]any{"name": "dup4", "sql": "SELECT 'a' AS x, 'b' AS y FROM quotes UNION ALL SELECT 'a', 'b' FROM quotes", "key": "x"})
	if err == nil || !strings.Contains(err.Error(), "No column or pair of columns of this result is unique") {
		t.Errorf("when none is unique it says so: %v", err)
	}
}

func TestSnapTakesAKeyOfSeveralColumns(t *testing.T) {
	c := codeSetup(t)
	sel := "SELECT id, 'a' AS part, estado FROM quotes UNION ALL SELECT id, 'b', estado FROM quotes"
	if _, err := code(t, c, "snap", map[string]any{"name": "one", "sql": sel, "key": "id"}); err == nil || !strings.Contains(err.Error(), "not unique") {
		t.Fatalf("id alone repeats: %v", err)
	}
	out, err := code(t, c, "snap", map[string]any{"name": "two", "sql": sel, "key": "id, part"})
	if err != nil || !strings.Contains(out, "key id, part") {
		t.Fatalf("%q, %v", out, err)
	}
	if _, err := writeDB(t, c).Exec("UPDATE quotes SET estado = 'Z' WHERE id = '1'"); err != nil {
		t.Fatal(err)
	}
	out, err = code(t, c, "snap_diff", map[string]any{"name": "two"})
	if err != nil || !strings.Contains(out, "changed 1|a: estado A → Z") || !strings.Contains(out, "changed 1|b: estado A → Z") {
		t.Errorf("%q, %v", out, err)
	}
	if _, err := code(t, c, "snap", map[string]any{"name": "bad", "sql": sel, "key": "id,nope"}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("a column of the key that does not exist is named: %v", err)
	}
}

func TestSnapRefusesAResultTooBigToKeepAndCutsAnAnswerThatIsTooBig(t *testing.T) {
	c := codeSetup(t)
	conn := writeDB(t, c)
	tx, _ := conn.Begin()
	for i := 0; i < maxSnapRows+1; i++ {
		tx.Exec("INSERT INTO quotes (id, estado) VALUES (?, 'B')", fmt.Sprintf("big%05d", i))
	}
	tx.Commit()
	if _, err := code(t, c, "snap", map[string]any{"name": "all", "sql": "SELECT id, estado FROM quotes"}); err == nil || !strings.Contains(err.Error(), "WHERE") {
		t.Errorf("too many rows must say to narrow the query: %v", err)
	}
	if _, err := code(t, c, "snap", map[string]any{"name": "some", "sql": "SELECT id, estado FROM quotes WHERE id LIKE 'big%'", "key": "id"}); err == nil {
		// still too many rows (maxSnapRows+1): the same refusal
		t.Error("the filtered query has more rows than the limit")
	}
	if _, err := code(t, c, "snap", map[string]any{"name": "few", "sql": "SELECT id, estado, nota FROM quotes WHERE id IN ('1','2','3')", "key": "id"}); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec("UPDATE quotes SET nota = ? WHERE id = '1'", strings.Repeat("y", 500)); err != nil {
		t.Fatal(err)
	}
	out, _ := code(t, c, "snap_diff", map[string]any{"name": "few"})
	if strings.Contains(out, strings.Repeat("y", 60)) {
		t.Errorf("a value must be cut at 40 characters:\n%s", out)
	}
}

func TestAModelWithAnOddFileNameDoesNotBreakTheSearch(t *testing.T) {
	c := codeSetup(t)
	for rel, body := range map[string]string{"app/Models/Foo (old.php": "<?php\nclass Foo { protected $table = 'quotes'; }\n", "app/Models/Dq.php": "<?php\nclass Dq { protected $table = \"quotes\"; }\n", "app/Models/.php": "<?php\n$table = 'quotes';\n"} {
		if err := os.WriteFile(filepath.Join(c.Backend, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := code(t, c, "consumers", map[string]any{"table": "quotes", "column": "estado"})
	if err != nil || !strings.Contains(out, "Dq") || strings.Contains(out, "Other.php") {
		t.Errorf("%q, %v", out, err)
	}
	if out, err = code(t, c, "fields", map[string]any{"table": "quotes"}); err != nil || !strings.Contains(out, "Dq") {
		t.Errorf("%q, %v", out, err)
	}
}

func TestSnapSeesAChangeThatIsFarInsideAVeryLongValue(t *testing.T) {
	c := codeSetup(t)
	conn := writeDB(t, c)
	long := strings.Repeat("a", 20000)
	if _, err := conn.Exec("UPDATE quotes SET nota = ? WHERE id = '1'", long+"X"); err != nil {
		t.Fatal(err)
	}
	if _, err := code(t, c, "snap", map[string]any{"name": "L", "sql": "SELECT id, nota FROM quotes WHERE id = '1'", "key": "id"}); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec("UPDATE quotes SET nota = ? WHERE id = '1'", long+"Y"); err != nil {
		t.Fatal(err)
	}
	out, err := code(t, c, "snap_diff", map[string]any{"name": "L"})
	if err != nil || !strings.Contains(out, "changed 1") {
		t.Errorf("only the last character changed and snap kept a cut value: %q, %v", out, err)
	}
	if len(out) > 1000 {
		t.Errorf("the answer is %d bytes", len(out))
	}
}

func TestTheWalkSkipsWhatIsNotARegularFileAndTheNamesInAnyCase(t *testing.T) {
	c := codeSetup(t)
	if err := syscall.Mkfifo(filepath.Join(c.Backend, "app/Models/Pipe.php"), 0o644); err != nil { // reading it would block for ever
		t.Skip("no fifo here:", err)
	}
	done := make(chan string, 1)
	go func() {
		out, _ := code(t, c, "consumers", map[string]any{"table": "quotes", "column": "estado"})
		done <- out
	}()
	select {
	case out := <-done:
		if !strings.Contains(out, "QuoteService.php") {
			t.Errorf("the search did not finish well: %q", out)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a fifo named Pipe.php blocked the search")
	}
}

func TestFileOfRefusesALinkInsideTheRootThatLeadsToASkippedFolder(t *testing.T) {
	root := t.TempDir()
	for rel, body := range map[string]string{"storage/framework/S.php": "<?php // SECRET_STORAGE\n", "vendor/v/V.php": "<?php // SECRET_VENDOR\n", "app/Models/Ok.php": "<?php\n"} {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	os.Symlink(filepath.Join(root, "storage/framework"), filepath.Join(root, "app/Store"))
	os.Symlink(filepath.Join(root, "vendor"), filepath.Join(root, "app/Lib"))
	os.WriteFile(filepath.Join(root, "app/Models/.ENV.php"), []byte("<?php\n"), 0o644)
	real, _ := filepath.EvalSymlinks(root)
	for _, cls := range []string{`App\Store\S`, `App\Lib\v\V`, `Vendor\v\V`, `App\Models\.ENV`} {
		if f := fileOf(real, cls); f != "" {
			t.Errorf("%s resolved to %s", cls, f)
		}
	}
	if fileOf(real, `App\Models\Ok`) == "" {
		t.Error("a plain model must resolve")
	}
}

func TestConsumersByTableSaysWhichFilesItSearchedAndHowToSearchAll(t *testing.T) {
	out, err := code(t, codeSetup(t), "consumers", map[string]any{"table": "quotes", "column": "estado"})
	if err != nil || !strings.Contains(out, "column_only") || !strings.Contains(out, "NOTE: only the files that name") {
		t.Errorf("a file that reads $this->column without naming the table is not searched, and the answer must say so: %q, %v", out, err)
	}
	out, err = code(t, codeSetup(t), "consumers", map[string]any{"column_only": "estado"})
	if err != nil || strings.Contains(out, "NOTE: only the files") {
		t.Errorf("column_only searches everything, so it has no such note: %q, %v", out, err)
	}
}

func TestConsumersByTableAlsoSearchesTheResourcesOfTheModelsModule(t *testing.T) {
	out, err := code(t, codeSetup(t), "consumers", map[string]any{"table": "quotes", "column": "estado"})
	if err != nil || !strings.Contains(out, "app/Resources/PlainResource.php:2") {
		t.Errorf("a Resource that reads $this->estado without naming the table or the model must be searched: %q, %v", out, err)
	}
	if strings.Contains(out, "NotAResource.php") || strings.Contains(out, "Other.php") {
		t.Errorf("only the Resources of the module are added, not every file:\n%s", out)
	}
}

func TestACellKeepsTheTimeZoneAndTheFractionOfATime(t *testing.T) {
	got := rawCell(time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC))
	if !strings.Contains(got, ".123456789") || !strings.Contains(got, "Z") {
		t.Errorf("%q: a change of a fraction of a second or of the zone must be visible to snap", got)
	}
}
