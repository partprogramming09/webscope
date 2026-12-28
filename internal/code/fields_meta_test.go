package code

import (
	"strings"
	"testing"

	"github.com/partprogramming09/webscope/internal/db"
)

func TestFieldsReportsPrimaryKeyUniqueIndexAndForeignKeysWithoutRowValues(t *testing.T) {
	c := codeSetup(t)
	conn := writeDB(t, c)
	for _, q := range []string{
		`CREATE TABLE customers (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
		`CREATE TABLE orders (
			id INTEGER PRIMARY KEY,
			code TEXT NOT NULL UNIQUE,
			customer_id INTEGER NOT NULL REFERENCES customers(id),
			status TEXT NOT NULL
		)`,
		`CREATE INDEX idx_orders_status ON orders(status)`,
		`CREATE TABLE order_items (
			id INTEGER PRIMARY KEY,
			order_id INTEGER NOT NULL REFERENCES orders(id),
			sku TEXT NOT NULL
		)`,
		`INSERT INTO customers VALUES (1, 'SECRET_CUSTOMER_NAME')`,
		`INSERT INTO orders VALUES (10, 'SECRET_ORDER_CODE', 1, 'OPEN')`,
		`INSERT INTO order_items VALUES (100, 10, 'SECRET_SKU')`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}

	out, err := code(t, c, "fields", map[string]any{"table": "orders"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"keys:",
		"PK(id)",
		"UNIQUE(code)",
		"INDEX(status)",
		"fks:",
		"customer_id -> customers.id",
		"referenced by:",
		"order_items.order_id -> id",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("fields output lacks %q:\n%s", want, out)
		}
	}
	for _, secret := range []string{"SECRET_CUSTOMER_NAME", "SECRET_ORDER_CODE", "SECRET_SKU"} {
		if strings.Contains(out, secret) {
			t.Errorf("fields must never expose row values (%q):\n%s", secret, out)
		}
	}
}

func TestDialectFieldsIncludesLengthForPostgresAndSQLServer(t *testing.T) {
	pg := strings.ToLower(db.For("postgres").Fields("orders"))
	if !strings.Contains(pg, "character_maximum_length") {
		t.Errorf("postgres Fields query must include character_maximum_length: %s", pg)
	}
	ms := strings.ToLower(db.For("sqlserver").Fields("orders"))
	if !strings.Contains(ms, "character_maximum_length") {
		t.Errorf("sqlserver Fields query must include character_maximum_length: %s", ms)
	}
}

func TestLimitsSupportsMySQLPostgresAndSQLServer(t *testing.T) {
	for _, d := range []string{"mysql", "postgres", "sqlserver"} {
		if !supportsLimits(d) {
			t.Errorf("supportsLimits(%q) = false, want true", d)
		}
	}
	if supportsLimits("sqlite") {
		t.Error("supportsLimits(sqlite) = true, want false")
	}

	rules := []rule{
		{name: "code", str: true, max: 60},
		{name: "notes", str: true},
	}
	pgGaps := limitGaps("postgres", rules, map[string]string{"code": "character varying(50)", "notes": "text"}, nil)
	if len(pgGaps) != 1 || !strings.Contains(pgGaps[0], "character varying(50) holds 50") {
		t.Errorf("postgres limitGaps = %v", pgGaps)
	}
	msGaps := limitGaps("sqlserver", rules, map[string]string{"code": "nvarchar(50)", "notes": "nvarchar(max)"}, nil)
	if len(msGaps) != 1 || !strings.Contains(msGaps[0], "nvarchar(50) holds 50") {
		t.Errorf("sqlserver limitGaps = %v", msGaps)
	}
}
