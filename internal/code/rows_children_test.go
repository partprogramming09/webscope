package code

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/partprogramming09/webscope/internal/input"
)

// Children compared column by column look equal when two rows swapped a value between them, and counted up to a limit when both sides pass it.
func TestRowsComparesWholeChildRowsAndCountsThemAll(t *testing.T) {
	c := codeSetup(t)
	conn := writeDB(t, c)
	exec := func(q string) {
		t.Helper()
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TABLE par (id TEXT, name TEXT)")
	exec("INSERT INTO par VALUES ('1','x'),('2','x'),('3','x'),('4','x'),('5','x')")
	exec("CREATE TABLE tax (id TEXT, par_id TEXT, code TEXT, amount TEXT)")
	exec("INSERT INTO tax VALUES ('a','1','IVA','10'),('b','1','RET','1'),('c','2','IVA','1'),('d','2','RET','10'),('e','3','RET','1'),('f','3','IVA','10')")
	many := func(par string, n int) {
		var v []string
		for i := range n {
			v = append(v, fmt.Sprintf("('%s-%d','%s','C','1')", par, i, par))
		}
		exec("INSERT INTO tax VALUES " + strings.Join(v, ","))
	}
	many("4", 201)
	many("5", 350)
	ask := func(a, b string) string {
		t.Helper()
		out, err := code(t, c, "rows", map[string]any{"table": "par", "a": a, "b": b, "children": map[string]any{"tax": "par_id"}})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := ask("1", "2"); !strings.Contains(out, "tax: a 2, b 2; every column has the same values, but paired in other rows: 2 of 2 rows of a have no equal in b") {
		t.Errorf("a crossed amount is a difference:\n%s", out)
	}
	if out := ask("1", "3"); !strings.Contains(out, "tax: a 2, b 2; the same values in every column") {
		t.Errorf("the same rows in another order are equal:\n%s", out)
	}
	if out := ask("4", "5"); !strings.Contains(out, "tax: a 201, b 350 ≠") {
		t.Errorf("every child row is counted:\n%s", out)
	}
	if out := ask("4", "4"); !strings.Contains(out, "tax: a 201, b 201; values not compared (more than 200 rows)") {
		t.Errorf("what was not compared is said:\n%s", out)
	}
}

func TestFieldsOfAMissingTableNamesTheNearestAndDoesNotSendToHelp(t *testing.T) {
	c := codeSetup(t)
	if _, err := writeDB(t, c).Exec("CREATE TABLE app_services (id TEXT)"); err != nil {
		t.Fatal(err)
	}
	res, _, _ := c.Handle(context.Background(), nil, input.Args{Action: "fields", Args: map[string]any{"table": "app_service"}})
	out := res.Content[0].(*mcp.TextContent).Text
	for _, w := range []string{"Failed: ", "Did you mean «app_services»?", "Next: that table does not exist"} {
		if !strings.Contains(out, w) {
			t.Errorf("lacks %q: %s", w, out)
		}
	}
	if strings.Contains(out, "code(help)") || strings.Contains(out, "tenant") {
		t.Errorf("this database has no tenants, and the actions are not the problem: %s", out)
	}
}
