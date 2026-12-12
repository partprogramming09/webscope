package db

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

// stancl writes a central SQLite file with stancl/tenancy's tables and one file per tenant database; no TenantQuery: the form is found by the tables.
func stancl(t *testing.T) (*Source, string) {
	t.Helper()
	dir := t.TempDir()
	write := func(name string, stmts ...string) {
		db, err := sql.Open("sqlite", filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		for _, q := range stmts {
			if _, err := db.Exec(q); err != nil {
				t.Fatalf("%s: %q: %v", name, q, err)
			}
		}
	}
	const uuid = "3f2b8c1e-0000-4a4a-9b9b-123456789abc"
	write("central.db",
		"CREATE TABLE items (id INTEGER, name TEXT)", "INSERT INTO items VALUES (1, 'from-central')",
		"CREATE TABLE tenants (id TEXT PRIMARY KEY, data TEXT)",
		"CREATE TABLE domains (id INTEGER PRIMARY KEY, domain TEXT, tenant_id TEXT)",
		"INSERT INTO tenants VALUES ('acme', '{\"tenancy_db_name\":\"acme-db\"}'), ('"+uuid+"', NULL), ('nulljson', '{\"tenancy_db_name\":null}'), ('evil', '{\"tenancy_db_name\":\"a;b\"}'), ('long', '{\"tenancy_db_name\":\""+strings.Repeat("a", 65)+"\"}')",
		"INSERT INTO domains VALUES (1, 'acme.test', 'acme'), (2, 'uuid.test', '"+uuid+"'), (3, 'nulljson.test', 'nulljson'), (4, 'evil.test', 'evil'), (5, 'long.test', 'long'), (6, 'fifth.test', 'acme')")
	for db, who := range map[string]string{"acme-db": "from-acme", "tenant" + uuid: "from-uuid", "tenantnulljson": "from-nulljson"} {
		write(db+".db", "CREATE TABLE items (id INTEGER, name TEXT)", "INSERT INTO items VALUES (1, '"+who+"')")
	}
	return &Source{URL: "sqlite://" + filepath.Join(dir, "central.db")}, dir
}

func TestStanclFindsTheDatabaseOfATenantByItsDomain(t *testing.T) {
	s, _ := stancl(t)
	for tenant, want := range map[string]string{"": "from-central", "acme.test": "from-acme", "uuid.test": "from-uuid", "nulljson.test": "from-nulljson"} {
		out, err := askTenant(t, s, tenant, "SELECT name FROM items WHERE id = 1")
		if err != nil || out != "name\n"+want+"\n(1 rows)" {
			t.Errorf("tenant %q: %q, %v; want %s", tenant, out, err, want)
		}
	}
	if got := s.Tenancy(t.Context()); got != TenancyStancl {
		t.Errorf("Tenancy = %q", got)
	}
}

func TestStanclTenantsThatDoNotResolveAreErrors(t *testing.T) {
	s, _ := stancl(t)
	for tenant, want := range map[string]string{"nope.test": "not found", "x' OR '1'='1": "not found", "evil.test": "not valid", "long.test": "not valid"} {
		if out, err := askTenant(t, s, tenant, "SELECT 1"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("tenant %q: %q, %v; want %q", tenant, out, err, want)
		}
	}
}

func TestStanclHostNamesComeFromDomains(t *testing.T) {
	s, _ := stancl(t)
	if got := strings.Join(s.TenantNames(t.Context()), ","); got != "acme.test,uuid.test,nulljson.test,evil.test" {
		t.Errorf("TenantNames = %q", got)
	}
	if s.OnlyTenant(t.Context()) != "" {
		t.Error("several domains: no only tenant")
	}
	_, err := askTenant(t, s, "", "SELECT * FROM only_in_tenant")
	if err == nil || !strings.Contains(err.Error(), "host names: acme.test") {
		t.Errorf("hint: %v", err)
	}
}

func TestACentralWithHynTablesAndNoTenantQueryIsHyn(t *testing.T) {
	s, _ := tenants(t)
	s.TenantQuery = ""
	if got := s.Tenancy(t.Context()); got != TenancyHyn {
		t.Fatalf("Tenancy = %q", got)
	}
	if out, err := askTenant(t, s, "one.test", "SELECT name FROM items WHERE id = 1"); err != nil || out != "name\nfrom-aaa\n(1 rows)" {
		t.Errorf("%q, %v", out, err)
	}
}

func TestACentralWithNoTenantTablesSaysSo(t *testing.T) {
	s, dir := stancl(t)
	s.URL = "sqlite://" + filepath.Join(dir, "acme-db.db")
	if got := s.Tenancy(t.Context()); got != TenancyNone {
		t.Fatalf("Tenancy = %q", got)
	}
	_, err := askTenant(t, s, "acme.test", "SELECT 1")
	if err == nil || !strings.Contains(Failure(err, "acme.test"), "Next: this database is not a central one") {
		t.Errorf("%v", err)
	}
}

func TestTenantNameValidation(t *testing.T) {
	for name, ok := range map[string]bool{"a": true, "tenant3f2b-0": true, "a_b-c": true, strings.Repeat("a", 64): true, strings.Repeat("a", 65): false,
		"": false, "-x": false, "a b": false, "a;b": false, "a/b": false, "../x": false, "%7B": false} {
		if ValidTenant(name) != ok {
			t.Errorf("ValidTenant(%q) = %v", name, !ok)
		}
	}
}
