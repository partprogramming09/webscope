package code

import (
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/partprogramming09/webscope/internal/db"
)

// TestPostgresFieldsPairsTheColumnsOfAForeignKey needs WEBSCOPE_TEST_PG, like the tests of internal/db.
func TestPostgresFieldsPairsTheColumnsOfAForeignKey(t *testing.T) {
	raw := os.Getenv("WEBSCOPE_TEST_PG")
	if raw == "" {
		t.Skip("WEBSCOPE_TEST_PG is not set: no PostgreSQL to test against (set it to a postgres:// URL of a scratch database)")
	}
	admin, err := sql.Open("pgx", raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	drop := func() {
		admin.Exec(`DROP SCHEMA IF EXISTS zz_fk CASCADE`)
		admin.Exec(`DROP SCHEMA IF EXISTS zz_fk_other CASCADE`)
		admin.Exec(`DROP ROLE IF EXISTS zz_fk_reader`)
	}
	drop()
	t.Cleanup(drop)
	for _, q := range []string{
		`CREATE SCHEMA zz_fk`, `CREATE SCHEMA zz_fk_other`,
		`CREATE TABLE zz_fk.orders (company int, number int, PRIMARY KEY (company, number))`,
		`CREATE TABLE zz_fk.people (id int PRIMARY KEY)`,
		`CREATE TABLE zz_fk_other.countries (code text PRIMARY KEY)`,
		// the columns are named in another order than the key, and two keys go to the same table
		`CREATE TABLE zz_fk.lines (id int PRIMARY KEY, order_no int, firm int, seller int, buyer int, country text,
			CONSTRAINT to_order FOREIGN KEY (order_no, firm) REFERENCES zz_fk.orders (number, company),
			CONSTRAINT to_seller FOREIGN KEY (seller) REFERENCES zz_fk.people (id),
			CONSTRAINT to_buyer FOREIGN KEY (buyer) REFERENCES zz_fk.people (id),
			CONSTRAINT to_country FOREIGN KEY (country) REFERENCES zz_fk_other.countries (code))`,
		// PostgreSQL lets two tables use the same constraint name
		`CREATE TABLE zz_fk.notes (id int PRIMARY KEY, person int, CONSTRAINT to_order FOREIGN KEY (person) REFERENCES zz_fk.people (id))`,
		`CREATE TABLE zz_fk.logs (day int, firm int, number int, CONSTRAINT logs_order FOREIGN KEY (firm, number) REFERENCES zz_fk.orders (company, number)) PARTITION BY RANGE (day)`,
		`CREATE TABLE zz_fk.logs_1 PARTITION OF zz_fk.logs FOR VALUES FROM (1) TO (10)`,
		`CREATE UNIQUE INDEX zz_a ON zz_fk.lines (buyer) WHERE seller IS NULL`, `CREATE INDEX zz_b ON zz_fk.lines (firm, lower(country)) INCLUDE (seller)`,
		// two keys that share a column, as with a tenant
		`CREATE TABLE zz_fk.moves (tenant int, a int, b int, CONSTRAINT m1 FOREIGN KEY (tenant, a) REFERENCES zz_fk.orders (company, number),
			CONSTRAINT m2 FOREIGN KEY (tenant, b) REFERENCES zz_fk.orders (company, number))`,
		`CREATE TABLE zz_fk.parts (id int PRIMARY KEY) PARTITION BY RANGE (id)`, `CREATE TABLE zz_fk.parts_1 PARTITION OF zz_fk.parts FOR VALUES FROM (1) TO (10)`,
		`CREATE TABLE zz_fk.uses (day int, part int REFERENCES zz_fk.parts (id)) PARTITION BY RANGE (day)`, `CREATE TABLE zz_fk.uses_1 PARTITION OF zz_fk.uses FOR VALUES FROM (1) TO (10)`,
		`CREATE ROLE zz_fk_reader LOGIN PASSWORD 'zz_reader'`,
		`GRANT USAGE ON SCHEMA zz_fk TO zz_fk_reader`, `GRANT SELECT ON ALL TABLES IN SCHEMA zz_fk TO zz_fk_reader`,
	} {
		if _, err := admin.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	v := u.Query()
	v.Set("search_path", "zz_fk")
	u.RawQuery = v.Encode()
	reader := *u
	reader.User = url.UserPassword("zz_fk_reader", "zz_reader")
	for name, address := range map[string]string{"owner": u.String(), "a user with SELECT only": reader.String()} {
		t.Run(name, func(t *testing.T) {
			c := &Tool{Src: &db.Source{URL: address}}
			for table, want := range map[string][]string{
				"lines": {"fks: buyer -> people.id, country -> zz_fk_other.countries.code, order_no -> orders.number, firm -> orders.company, seller -> people.id",
					"keys: PK(id) · UNIQUE(buyer) partial · INDEX(firm, lower(country))"},
				"notes":  {"fks: person -> people.id"},
				"orders": {"referenced by: lines.order_no -> number, lines.firm -> company, logs.firm -> company, logs.number -> number, moves.tenant -> company, moves.a -> number, moves.tenant -> company, moves.b -> number", "keys: PK(company, number)"},
				"people": {"referenced by: lines.buyer -> id, lines.seller -> id, notes.person -> id"},
				"moves":  {"fks: tenant -> orders.company, a -> orders.number, tenant -> orders.company, b -> orders.number"},
				"parts":  {"referenced by: uses.part -> id"},
				"uses":   {"fks: part -> parts.id"},
				"uses_1": {"fks: part -> parts.id"},
				"logs_1": {"fks: firm -> orders.company, number -> orders.number"},
			} {
				out, err := code(t, c, "fields", map[string]any{"table": table})
				if err != nil {
					t.Fatal(err)
				}
				for _, w := range want {
					if !strings.Contains(out+"\n", w+"\n") {
						t.Errorf("%s lacks %q:\n%s", table, w, out)
					}
				}
			}
		})
	}
}
