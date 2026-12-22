package code

import (
	"strings"
	"testing"

	"github.com/partprogramming09/webscope/internal/db"
)

func TestColumnLimitFollowsWhatEachEngineEnforces(t *testing.T) {
	for _, tc := range []struct {
		driver, kind string
		want         int
	}{
		{"mysql", "varchar(45)", 45},
		{"mysql", "VARCHAR(150)", 150},
		{"mysql", "char(3)", 3},
		{"mysql", "tinytext", 255},
		{"mysql", "text", 65535},
		{"mysql", "mediumtext", 16777215},
		{"mysql", "longtext", 0},
		{"mysql", "int unsigned", 0},
		{"mysql", "json", 0},
		{"mysql", "enum('ACT','INA')", 0},
		{"postgres", "character varying(30)", 30},
		{"postgres", "text", 0},
		{"sqlite", "VARCHAR(45)", 0},
		{"sqlserver", "nvarchar(20)", 20},
		{"sqlserver", "nvarchar(max)", 0},
	} {
		if got := columnLimit(tc.driver, tc.kind); got != tc.want {
			t.Errorf("columnLimit(%s, %s) = %d, want %d", tc.driver, tc.kind, got, tc.want)
		}
	}
}

func TestKeysOfReadsMaxStringAndClosedLists(t *testing.T) {
	text := `[
        'code' => ['required', 'string', 'max:45', Rule::unique('warehouses', 'code')->ignore($id)],
        'name' => 'required|string|max:150',
        'status' => ['required', 'string', 'in:ACT,INA'],
        'unit' => ['nullable', Rule::in(['cm', 'm'])],
        'notes' => ['nullable', 'string'],
        'qty' => ['required', 'integer', 'max:999999'],
    ]`
	got := map[string]rule{}
	for _, r := range keysOf(text, 0, len(text)-1) {
		got[r.name] = r
	}
	for _, tc := range []struct {
		name        string
		max         int
		str, listed bool
	}{
		{"code", 45, true, false},
		{"name", 150, true, false},
		{"status", 0, true, true},
		{"unit", 0, false, true},
		{"notes", 0, true, false},
		{"qty", 999999, false, false},
	} {
		r := got[tc.name]
		if r.max != tc.max || r.str != tc.str || r.listed != tc.listed {
			t.Errorf("%s: max %d string %v listed %v, want %d %v %v", tc.name, r.max, r.str, r.listed, tc.max, tc.str, tc.listed)
		}
	}
	if tbl := uniqueTable(text); tbl != "warehouses" {
		t.Errorf("uniqueTable = %q, want warehouses", tbl)
	}
	if tbl := uniqueTable(`['code' => 'required|unique:routes,code']`); tbl != "routes" {
		t.Errorf("uniqueTable of a pipe rule = %q, want routes", tbl)
	}
}

func TestLimitGapsFlagsOnlyRulesThatLetThroughMoreThanTheColumnHolds(t *testing.T) {
	rules := []rule{
		{name: "code", str: true, max: 45},        // fits exactly
		{name: "name", str: true, max: 200},       // column holds 150
		{name: "notes", str: true},                // no max, column text
		{name: "memo", str: true},                 // no max, column longtext: fine
		{name: "status", str: true, listed: true}, // a closed list is bounded
		{name: "qty", max: 999999},                // a number, not text
		{name: "ghost", str: true, max: 10},       // not a column
		{name: "address", str: true, max: 100},    // shorter than the column
	}
	cols := map[string]string{"code": "varchar(45)", "name": "varchar(150)", "notes": "text", "memo": "longtext", "status": "varchar(3)", "qty": "int", "address": "varchar(255)"}
	got := limitGaps("mysql", rules, cols, nil)
	want := []string{
		"name: max:200, column varchar(150) holds 150 -> a value of 151..200 passes validation and fails in the database (500)",
		"notes: no max, column text holds 65535 -> a longer value passes validation and fails in the database (500)",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("limitGaps:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if g := limitGaps("sqlite", rules, map[string]string{"name": "VARCHAR(150)", "notes": "TEXT"}, nil); len(g) != 0 {
		t.Errorf("sqlite enforces no length, nothing to flag: %v", g)
	}
}

const limitRules = "            'code' => ['required', 'string', 'max:10', Rule::unique('orders', 'code')],\n            'name' => 'required|string|max:60',\n            'notes' => ['nullable', 'string'],"

func TestContractComparesRuleLimitsWithTheColumnsOfTheTable(t *testing.T) {
	c := contractSetup(t, limitRules, "  code: string;\n  name: string;\n  notes?: string | null;", true)
	c.Src = codeSetup(t).Src
	conn := writeDB(t, c)
	if _, err := conn.Exec("CREATE TABLE orders (id INTEGER PRIMARY KEY, code VARCHAR(10), name VARCHAR(40), notes TEXT)"); err != nil {
		t.Fatal(err)
	}
	out, err := code(t, c, "contract", map[string]any{"endpoint": "POST /api/orders"})
	if err != nil {
		t.Fatal(err)
	}
	// SQLite does not enforce lengths: the tool says so and flags nothing.
	if !strings.Contains(out, "limits orders: sqlite does not enforce column lengths") {
		t.Errorf("missing the sqlite limits line in:\n%s", out)
	}
	if strings.Contains(out, "fails in the database") {
		t.Errorf("nothing to flag on sqlite:\n%s", out)
	}
}

func TestContractSaysHowToGetLimitsWhenItFindsNoTable(t *testing.T) {
	c := contractSetup(t, orderRules, "  name: string;", true)
	out, err := code(t, c, "contract", map[string]any{"endpoint": "POST /api/orders"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "limits: no table in the rules (no unique:); pass table to compare max: with the columns") {
		t.Errorf("missing the no-table hint in:\n%s", out)
	}
}

func TestContractRefusesATableNameThatIsNotAName(t *testing.T) {
	c := contractSetup(t, limitRules, "  name: string;", true)
	if _, err := code(t, c, "contract", map[string]any{"endpoint": "POST /api/orders", "table": "orders; DROP TABLE x"}); err == nil {
		t.Error("a table name with spaces and ; must be refused")
	}
}

func TestRulesOfRequestReadsAnArrayReturnedThroughAVariable(t *testing.T) {
	text := "<?php\nclass RouteRequest extends FormRequest\n{\n    public function rules(): array\n    {\n        $rules = [\n            'city' => ['required', 'string', 'max:191'],\n            'zone_code' => ['nullable', 'string', 'size:3'],\n        ];\n\n        foreach ($x as $f) {\n            $rules[$f] = ['nullable'];\n        }\n\n        return $rules;\n    }\n}\n"
	rs := rulesOfRequest(text)
	if len(rs.rules) != 2 || rs.literal {
		t.Fatalf("want 2 keys read and literal false (the variable may change before return), got %d keys literal %v", len(rs.rules), rs.literal)
	}
	if rs.rules[1].max != 3 {
		t.Errorf("size:3 is a length limit too: max = %d", rs.rules[1].max)
	}
}

func TestLimitSummarySaysWhatWasComparedAndWhatWasNot(t *testing.T) {
	for _, tc := range []struct {
		name  string
		rules []rule
		want  string
	}{
		{"all compared", []rule{{name: "code", str: true, max: 45}}, "limits t: 1 of 1 text rules compared with their column; all fit"},
		{"none is a column", []rule{{name: "host", str: true, max: 255}, {name: "port", max: 5}}, "limits t: none of the 1 text rules is a column of t (pass table, or the values are stored elsewhere); nothing compared"},
		{"some are not columns", []rule{{name: "code", str: true, max: 45}, {name: "ghost", str: true}}, "limits t: 1 of 2 text rules compared with their column; all fit; not columns: ghost"},
		{"no text rules", []rule{{name: "qty", max: 9}}, "limits t: no text rules to compare"},
	} {
		got := limitSummary("t", "mysql", tc.rules, map[string]string{"code": "varchar(45)"}, nil)
		if got[0] != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got[0], tc.want)
		}
	}
}

func TestResourceAliasesReadFieldToColumnPairs(t *testing.T) {
	text := "<?php\nclass RouteResource extends JsonResource\n{\n    public function toArray($request): array\n    {\n        return [\n            'id' => $this->ID,\n            'country' => $this->NATION,\n            'city' => $this->TOWN,\n            'label' => $this->NATION . ' ' . $this->TOWN,\n            'status' => $this->whenLoaded('x'),\n        ];\n    }\n}\n"
	got := resourceAliases(text)
	want := map[string]string{"id": "ID", "country": "NATION", "city": "TOWN"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s -> %q, want %q", k, got[k], v)
		}
	}
}

func TestLimitSummaryFollowsTheAliasAndSaysSo(t *testing.T) {
	rules := []rule{{name: "city", str: true, max: 191}, {name: "country", str: true, max: 50}}
	cols := map[string]string{"TOWN": "varchar(100)", "NATION": "varchar(50)"}
	got := limitSummary("trips", "mysql", rules, cols, map[string]string{"city": "TOWN", "country": "NATION"})
	want := []string{
		"limits trips: 2 of 2 text rules compared with their column (2 through a Resource or map: city->TOWN, country->NATION); 1 let through more than the column holds",
		"  city (column TOWN): max:191, column varchar(100) holds 100 -> a value of 101..191 passes validation and fails in the database (500)",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestUserMapWinsOverTheResourceAndMustBeNames(t *testing.T) {
	got, err := limitAliases(map[string]any{"map": map[string]any{"name": "descrip"}}, map[string]string{"name": "nombre", "code": "codigo"})
	if err != nil || got["name"] != "descrip" || got["code"] != "codigo" {
		t.Errorf("map must override the Resource and keep the rest: %v %v", got, err)
	}
	for _, bad := range []map[string]any{
		{"map": map[string]any{"name": "x; DROP"}},
		{"map": map[string]any{"name": 3}},
		{"map": "name:descrip"},
	} {
		if _, err := limitAliases(bad, nil); err == nil {
			t.Errorf("%v must be refused", bad)
		}
	}
}

func TestContractStillAnswersWhenTheDatabaseDoesNot(t *testing.T) {
	c := contractSetup(t, limitRules, "  code: string;\n  extraField: string;", true)
	c.Src = &db.Source{URL: "mysql://root@127.0.0.1:1/none"}
	out, err := code(t, c, "contract", map[string]any{"endpoint": "POST /api/orders"})
	if err != nil {
		t.Fatalf("contract reads code: a database that is down must cost only the limits line: %v", err)
	}
	for _, want := range []string{"limits orders: not compared: ", "rules StoreOrderRequest", "extra_field"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if _, err := code(t, c, "contract", map[string]any{"endpoint": "POST /api/orders", "map": "name:descrip"}); err == nil || !strings.Contains(err.Error(), "map must be an object") {
		t.Errorf("a wrong map is refused with or without a database, got %v", err)
	}
}

func TestLimitGapsJudgesOnlyALimitItCanRead(t *testing.T) {
	cols := map[string]string{"a": "varchar(50)"}
	for _, tc := range []struct {
		value  string
		gap    bool
		unread bool
	}{
		{`'string|between:1,50'`, false, false},
		{`'string|between:1,60'`, true, false},
		{`['string', 'digits_between:1,5']`, false, false},
		{`['string', 'uuid']`, false, false},
		{`['string', 'max:255', 'exists:t,id']`, false, false},
		{`['string', Rule::exists('t', 'id')]`, false, false},
		{`['string', Rule::enum(State::class)]`, false, false},
		{`['string', new Enum(State::class)]`, false, false},
		{`['string', 'date_format:Y-m-d']`, false, false},
		{`['string', 'max:' . self::MAX]`, false, true},
		{`"string|max:{$n}"`, false, true},
		{`['string', 'regex:/^x{3}$/']`, false, true},
		{`['string', new ShortCode()]`, false, true},
		{`['string', 'max:255', new ShortCode()]`, true, false},
		{`['string', 'email']`, true, false},
		{`['string', Rule::unique('t', 'uuid')->ignore($id)]`, true, false},
	} {
		text := "['a' => " + tc.value + "]"
		rules := keysOf(text, 0, len(text)-1)
		if got := len(limitGaps("mysql", rules, cols, nil)) > 0; got != tc.gap {
			t.Errorf("%s: gap %v, want %v", tc.value, got, tc.gap)
		}
		head := limitSummary("t", "mysql", rules, cols, nil)[0]
		if got := strings.Contains(head, "; limit not readable: a"); got != tc.unread {
			t.Errorf("%s: unreadable %v, want %v in %q", tc.value, got, tc.unread, head)
		}
		if tc.unread && strings.Contains(head, "all fit") {
			t.Errorf("%s: «all fit» hides a limit that was not read: %q", tc.value, head)
		}
	}
}

func TestLimitGapsMatchesColumnsWithoutCaseAsMySQLDoes(t *testing.T) {
	got := limitGaps("mysql", []rule{{name: "code", str: true, max: 45}}, map[string]string{"CODE": "varchar(10)"}, nil)
	if len(got) != 1 {
		t.Errorf("code and CODE are one column in MySQL, got %v", got)
	}
}
