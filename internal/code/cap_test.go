package code

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/partprogramming09/webscope/internal/db"
	"github.com/partprogramming09/webscope/internal/input"
)

func put(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// bigLegacy is a legacy folder of 200 called endpoints, each with a table of its own; the new backend names the first ones.
func bigLegacy(t *testing.T, named int) *Tool {
	t.Helper()
	c := legacySetup(t)
	var calls, names strings.Builder
	for i := range 200 {
		table := fmt.Sprintf("app_legacy_table_with_a_name_as_long_as_the_engine_allows_%03d", i)
		put(t, filepath.Join(c.Legacy, fmt.Sprintf("big/server/endpoint_%03d.php", i)), "<?php\n$db->query('select * from "+table+"');\n")
		fmt.Fprintf(&calls, "$.get('big/server/endpoint_%03d.php');\n", i)
		if i < named {
			fmt.Fprintf(&names, "$x = '%s';\n", table)
		}
	}
	put(t, filepath.Join(c.Legacy, "js/big.js"), calls.String())
	put(t, filepath.Join(c.Backend, "app/Modules/Shared/Named.php"), "<?php\n"+names.String())
	return c
}

// TestNoAnswerGoesOverTheCapAndACutSaysSo: the line that tells of a cut counts too, so what the client receives never passes input.MaxAnswer.
func TestNoAnswerGoesOverTheCapAndACutSaysSo(t *testing.T) {
	run := func(t *testing.T, conn *sql.DB, q string) {
		t.Helper()
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	wide := func(name string) string {
		cols := make([]string, 400)
		for i := range cols {
			cols[i] = fmt.Sprintf("column_number_%03d_with_a_long_name TEXT", i)
		}
		return "CREATE TABLE " + name + " (" + strings.Join(cols, ", ") + ")"
	}
	cases := []struct {
		name, action string
		args         map[string]any
		setup        func(t *testing.T) *Tool
		want         string // how the answer tells of the cut, or what the cut must leave
		failed       bool
	}{
		{"fields of a wide table", "fields", map[string]any{"table": "wide"}, func(t *testing.T) *Tool {
			c := codeSetup(t)
			run(t, writeDB(t, c), wide("wide"))
			return c
		}, "of 400 columns shown", false},
		{"rows of a wide table in the only tenant", "rows", map[string]any{"table": "wide", "a": map[string]any{"column_number_000_with_a_long_name": "a"}, "b": map[string]any{"column_number_000_with_a_long_name": "b"}}, func(t *testing.T) *Tool {
			dir := t.TempDir()
			open := func(name string) *sql.DB {
				conn, err := sql.Open("sqlite", filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { conn.Close() })
				return conn
			}
			central := open("central.db")
			run(t, central, "CREATE TABLE websites (id INTEGER PRIMARY KEY, uuid TEXT, managed_by_database_connection TEXT, deleted_at TEXT)")
			run(t, central, "CREATE TABLE hostnames (id INTEGER PRIMARY KEY, fqdn TEXT, website_id INTEGER, deleted_at TEXT)")
			run(t, central, "INSERT INTO websites VALUES (1, 'aaa111', NULL, NULL)")
			run(t, central, "INSERT INTO hostnames VALUES (1, 'one.test', 1, NULL)")
			tenant := open("aaa111.db")
			run(t, tenant, wide("wide"))
			run(t, tenant, "INSERT INTO wide VALUES ('a'"+strings.Repeat(", 'x'", 399)+"), ('b'"+strings.Repeat(", NULL", 399)+")")
			c := codeSetup(t)
			c.Src = &db.Source{URL: "sqlite://" + filepath.Join(dir, "central.db"), TenantQuery: db.HynTenantQuery}
			return c
		}, "cut at 8000 bytes", false},
		{"snap_diff of many new rows", "snap_diff", map[string]any{"name": "s"}, func(t *testing.T) *Tool {
			c := codeSetup(t)
			conn := writeDB(t, c)
			run(t, conn, "CREATE TABLE many (id INTEGER PRIMARY KEY, note TEXT)")
			if _, err := code(t, c, "snap", map[string]any{"name": "s", "sql": "SELECT id, note FROM many"}); err != nil {
				t.Fatal(err)
			}
			run(t, conn, "WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 1500) INSERT INTO many SELECT i, 'note' || i FROM n")
			return c
		}, "cut at 8000 bytes", false},
		{"map of a module with many calls", "map", map[string]any{"module": "crm/quotes"}, func(t *testing.T) *Tool {
			c := mapSetup(t)
			var b strings.Builder
			for i := range 400 {
				fmt.Fprintf(&b, "export const f%03d = () => axios.get('/api/quotes/extra-endpoint-number-%03d')\n", i, i)
			}
			put(t, filepath.Join(c.Front, "src/modules/crm/quotes/services/many.ts"), b.String())
			return c
		}, "cut at 8000 bytes", false},
		{"map_back of a module with many endpoints", "map_back", map[string]any{"query": "quotes"}, func(t *testing.T) *Tool { return manyEndpoints(t, "get") }, "more endpoints not shown", false},
		{"flows of a module with many endpoints", "flows", map[string]any{"module": "crm/quotes"}, func(t *testing.T) *Tool { return manyEndpoints(t, "get") }, "lines of endpoints not shown", false},
		{"cases of a module with many endpoints", "cases", map[string]any{"module": "crm/quotes"}, func(t *testing.T) *Tool { return manyEndpoints(t, "post") }, "shown: ask for a narrower module", false},
		{"legacy with many tables that the backend names", "legacy", map[string]any{"path": "big", "module": "crm/quotes"}, func(t *testing.T) *Tool { return bigLegacy(t, 200) }, "lines of endpoints not shown", false},
		{"legacy whose comparison alone fills the answer", "legacy", map[string]any{"path": "big", "module": "crm/quotes"}, func(t *testing.T) *Tool { return bigLegacy(t, 70) }, "\nserver/endpoint_000.php <- ", false},
		{"legacy whose comparison fits and leaves little room", "legacy", map[string]any{"path": "big", "module": "crm/quotes"}, func(t *testing.T) *Tool { return bigLegacy(t, 45) }, "\nboth: ", false},
		{"error that lists the columns of a wide table", "rows", map[string]any{"table": "quotes", "a": map[string]any{"id": 1}, "b": map[string]any{"id": 2}, "children": map[string]any{"wide": "nope"}}, func(t *testing.T) *Tool {
			c := codeSetup(t)
			run(t, writeDB(t, c), wide("wide"))
			return c
		}, ". Next: ", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, _, err := tc.setup(t).Handle(context.Background(), nil, input.Args{Action: tc.action, Args: tc.args})
			if err != nil {
				t.Fatal(err)
			}
			out := res.Content[0].(*mcp.TextContent).Text
			if len(out) > input.MaxAnswer || len(out) < input.MaxAnswer/2 || res.IsError != tc.failed || !strings.Contains(out, tc.want) {
				t.Errorf("%d bytes (want %d to %d), error %v, want %q in it:\n%.200s\n…%s", len(out), input.MaxAnswer/2, input.MaxAnswer, res.IsError, tc.want, out, out[max(0, len(out)-300):])
			}
		})
	}
}
