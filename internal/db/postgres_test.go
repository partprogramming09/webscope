package db

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// pgSource needs WEBSCOPE_TEST_PG (a postgres:// URL of a scratch database whose user may create schemas); without it the test is skipped.
func pgSource(t *testing.T) (*Source, *sql.DB) {
	t.Helper()
	raw := os.Getenv("WEBSCOPE_TEST_PG")
	if raw == "" {
		t.Skip("WEBSCOPE_TEST_PG is not set: no PostgreSQL to test against (set it to a postgres:// URL of a scratch database)")
	}
	admin, err := sql.Open("pgx", raw) // a separate connection, not read-only: it only builds the fixture
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	for _, q := range []string{
		`DROP SCHEMA IF EXISTS zz_ten CASCADE`, `DROP TABLE IF EXISTS zz_items`,
		`CREATE TABLE zz_items (id int, name text)`, `INSERT INTO zz_items VALUES (1, 'ZZ_a')`,
		`CREATE SCHEMA zz_ten`, `CREATE TABLE zz_ten.zz_items (id int, name text)`, `INSERT INTO zz_ten.zz_items VALUES (2, 'ZZ_tenant')`,
		`DROP TABLE IF EXISTS zz_hosts`, `CREATE TABLE zz_hosts (fqdn text, schema_name text)`, `INSERT INTO zz_hosts VALUES ('a.test', 'zz_ten')`,
	} {
		if _, err := admin.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	t.Cleanup(func() {
		admin.Exec(`DROP SCHEMA IF EXISTS zz_ten CASCADE`)
		admin.Exec(`DROP TABLE IF EXISTS zz_items, zz_hosts`)
	})
	return &Source{URL: raw, TenantQuery: "SELECT schema_name FROM zz_hosts WHERE fqdn = ?"}, admin
}

func TestPostgresQueryReadsTSV(t *testing.T) {
	src, _ := pgSource(t)
	got, err := src.Answer(context.Background(), QueryArgs{SQL: "SELECT id, name FROM zz_items"})
	if err != nil || got != "id\tname\n1\tZZ_a\n(1 rows)" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestPostgresSessionRefusesAWriteWithoutTheGuard(t *testing.T) {
	src, _ := pgSource(t)
	conn, _, err := src.Open(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	for name, q := range map[string]string{"insert": "INSERT INTO zz_items VALUES (9, 'x')", "ddl": "CREATE TABLE zz_nope (a int)"} {
		if _, err := conn.Exec(q); err == nil || !strings.Contains(err.Error(), "read-only") {
			t.Errorf("%s on the read-only session: err = %v", name, err)
		}
	}
}

func TestPostgresTenantIsASchemaSetByTheServer(t *testing.T) {
	src, _ := pgSource(t)
	got, err := src.Answer(context.Background(), QueryArgs{SQL: "SELECT name FROM zz_items", Tenant: "a.test"})
	if err != nil || got != "name\nZZ_tenant\n(1 rows)" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := src.Answer(context.Background(), QueryArgs{SQL: "SELECT 1", Tenant: "nobody.test"}); err == nil {
		t.Error("an unknown tenant must be an error")
	}
}

func TestPostgresUnreachableOrBadURLNeverShowsThePassword(t *testing.T) {
	for _, raw := range []string{"postgres://u:s3cret@127.0.0.1:1/db", "postgresql://u:s3cret@127.0.0.1:1/db?sslmode=bogus", "postgres://u:s3cret@host:notaport/db"} {
		_, err := (&Source{URL: raw}).Answer(context.Background(), QueryArgs{SQL: "SELECT 1"})
		if err == nil || strings.Contains(err.Error(), "s3cret") || strings.Contains(url.QueryEscape(err.Error()), "s3cret") {
			t.Errorf("%s: err = %v", raw, err)
		}
		if msg := Failure(err, ""); !strings.HasPrefix(msg, "Failed: ") || !strings.Contains(msg, ". Next: ") {
			t.Errorf("%s: %q", raw, msg)
		}
	}
}

// TestPostgresStanclTenantIsASchema: stancl's tables in the central schema, tenants.data as json, a tenant per schema (PostgreSQLSchemaManager).
func TestPostgresStanclTenantIsASchema(t *testing.T) {
	src, admin := pgSource(t)
	for _, q := range []string{
		`DROP TABLE IF EXISTS zz_hosts`, `DROP TABLE IF EXISTS domains, tenants`,
		`CREATE TABLE tenants (id varchar PRIMARY KEY, data json)`, `CREATE TABLE domains (id serial PRIMARY KEY, domain varchar, tenant_id varchar)`,
		`INSERT INTO tenants VALUES ('zz_named', '{"tenancy_db_name":"zz_ten"}'), ('zz_plain', NULL)`,
		`INSERT INTO domains (domain, tenant_id) VALUES ('named.test', 'zz_named'), ('plain.test', 'zz_plain')`,
		`DROP SCHEMA IF EXISTS tenantzz_plain CASCADE`, `CREATE SCHEMA tenantzz_plain`, `CREATE TABLE tenantzz_plain.zz_items (id int, name text)`, `INSERT INTO tenantzz_plain.zz_items VALUES (3, 'ZZ_plain')`,
	} {
		if _, err := admin.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	t.Cleanup(func() {
		admin.Exec(`DROP TABLE IF EXISTS domains, tenants`)
		admin.Exec(`DROP SCHEMA IF EXISTS tenantzz_plain CASCADE`)
	})
	src.TenantQuery = ""
	for tenant, want := range map[string]string{"named.test": "ZZ_tenant", "plain.test": "ZZ_plain"} {
		got, err := src.Answer(context.Background(), QueryArgs{SQL: "SELECT name FROM zz_items", Tenant: tenant})
		if err != nil || got != "name\n"+want+"\n(1 rows)" {
			t.Errorf("%s: %q, %v", tenant, got, err)
		}
	}
	if src.Tenancy(context.Background()) != TenancyStancl {
		t.Errorf("Tenancy = %q", src.Tenancy(context.Background()))
	}
}
