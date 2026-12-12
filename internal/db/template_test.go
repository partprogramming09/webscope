package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func templateSource(t *testing.T) (*Source, string) {
	t.Helper()
	dir := t.TempDir()
	for tenant, who := range map[string]string{"acme": "from-acme", "b-2": "from-b2"} {
		db, err := sql.Open("sqlite", filepath.Join(dir, tenant+".db"))
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{"CREATE TABLE items (id INTEGER, name TEXT)", "INSERT INTO items VALUES (1, '" + who + "')"} {
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		db.Close()
	}
	return &Source{URL: "sqlite://" + dir + "/{tenant}.db"}, dir
}

func TestATemplateURLReadsTheDatabaseOfTheTenantWithNoCentralOne(t *testing.T) {
	s, _ := templateSource(t)
	for tenant, want := range map[string]string{"acme": "from-acme", "b-2": "from-b2"} {
		out, err := askTenant(t, s, tenant, "SELECT name FROM items")
		if err != nil || out != "name\n"+want+"\n(1 rows)" {
			t.Errorf("%s: %q, %v", tenant, out, err)
		}
	}
	if s.Tenancy(t.Context()) != TenancyTemplate || s.TenantNames(t.Context()) != nil || s.OnlyTenant(t.Context()) != "" {
		t.Error("a template has no central database to list tenants from")
	}
	if err := s.Ping(t.Context()); err == nil {
		t.Error("Ping must not open the literal template")
	}
}

func TestATemplateWithNoTenantSaysWhatToPass(t *testing.T) {
	s, dir := templateSource(t)
	_, err := askTenant(t, s, "", "SELECT 1")
	want := "Failed: WEBSCOPE_DB_URL is a template ({tenant}) and the call named no tenant. Next: pass tenant (the name that replaces {tenant})."
	if err == nil || Failure(err, "") != want {
		t.Errorf("%v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("a file appeared in %s", dir)
	}
}

func TestAHostileTenantNameOpensNoConnection(t *testing.T) {
	s, dir := templateSource(t)
	for _, name := range []string{"../x", "a/b", "a;b", "%7B", "a b", "-x", "", strings.Repeat("a", 65), "x.db?mode=rwc", "a\x00b", `a\b`} {
		if _, err := askTenant(t, s, name, "SELECT 1"); err == nil {
			t.Errorf("%q: no error", name)
		}
		if name != "" && !strings.Contains(Failure(mustErr(askTenant(t, s, name, "SELECT 1")), name), "not a valid tenant name") {
			t.Errorf("%q: the error does not say the name is invalid", name)
		}
	}
	if len(s.dbs) != 0 {
		t.Errorf("%d connections were cached", len(s.dbs))
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("a file appeared in %s: %v", dir, entries)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "x.db")); err == nil {
		t.Error("../x reached outside the folder")
	}
}

func mustErr(_ string, err error) error { return err }

func TestATemplateNeverShowsThePassword(t *testing.T) {
	for _, raw := range []string{"postgres://u:s3cret@127.0.0.1:1/{tenant}", "postgres://u:s3cret@{tenant}.invalid:1/db", "mysql://u:s3cret@127.0.0.1:1/{tenant}", "sqlserver://u:s3cret@127.0.0.1:1?database={tenant}"} {
		if Password(raw) != "s3cret" {
			t.Errorf("Password(%q) = %q", raw, Password(raw))
		}
		for _, tenant := range []string{"acme", "a;b", ""} {
			_, err := (&Source{URL: raw}).Answer(t.Context(), QueryArgs{SQL: "SELECT 1", Tenant: tenant})
			if err == nil || strings.Contains(err.Error(), "s3cret") {
				t.Errorf("%s / %q: %v", raw, tenant, err)
			}
		}
	}
}

func TestTenantConnectionsHaveACap(t *testing.T) {
	s, dir := templateSource(t)
	for i := 0; i < 20; i++ {
		name := "t" + string(rune('a'+i))
		db, err := sql.Open("sqlite", filepath.Join(dir, name+".db"))
		if err != nil {
			t.Fatal(err)
		}
		db.Exec("CREATE TABLE items (id INTEGER, name TEXT)")
		db.Exec("INSERT INTO items VALUES (1, '" + name + "')")
		db.Close()
		if out, err := askTenant(t, s, name, "SELECT name FROM items"); err != nil || out != "name\n"+name+"\n(1 rows)" {
			t.Fatalf("%s: %q, %v", name, out, err)
		}
	}
	if len(s.dbs) > maxTenantConns+1 {
		t.Errorf("%d connections cached, cap %d", len(s.dbs), maxTenantConns)
	}
}

func TestATemplateWithTheMarkInTheUserOrPasswordIsRefused(t *testing.T) {
	for raw, bad := range map[string]bool{
		"mysql://{tenant}:pw@127.0.0.1:1/db":          true,
		"mysql://u:p{tenant}w@127.0.0.1:1/db":         true,
		"mysql://u:s3cret@127.0.0.1:1/{tenant}":       false,
		"mysql://u:s3cret@{tenant}.example:1/db":      false,
		"mysql://u:s3cret@127.0.0.1:1/db?x={tenant}@": false,
	} {
		s := &Source{URL: raw}
		_, err := askTenant(t, s, "acme", "SELECT 1")
		got := err != nil && strings.Contains(err.Error(), "has {tenant} in the user or password")
		if got != bad || s.TemplateInUserinfo() != bad {
			t.Errorf("%s: refused=%v (%v), want %v", raw, got, err, bad)
		}
		if bad && !strings.Contains(Failure(err, "acme"), "Next: put {tenant} in the database name or the host of WEBSCOPE_DB_URL.") {
			t.Errorf("%s: %s", raw, Failure(err, "acme"))
		}
	}
}
