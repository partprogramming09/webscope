package code

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/partprogramming09/webscope/internal/db"
)

func sqliteFile(t *testing.T, stmts ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "central.db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, q := range stmts {
		if _, err := conn.Exec(q); err != nil {
			t.Fatalf("%q: %v", q, err)
		}
	}
	return path
}

func TestDoctorSaysWhichTenancyItSees(t *testing.T) {
	doctorEnv(t)
	hyn := sqliteFile(t, "CREATE TABLE hostnames (id INTEGER, fqdn TEXT, website_id INTEGER, deleted_at TEXT)", "CREATE TABLE websites (id INTEGER)", "INSERT INTO hostnames VALUES (1, 'a.test', 1, NULL)")
	stancl := sqliteFile(t, "CREATE TABLE tenants (id TEXT, data TEXT)", "CREATE TABLE domains (id INTEGER, domain TEXT, tenant_id TEXT)", "INSERT INTO tenants VALUES ('x', NULL)", "INSERT INTO domains VALUES (1, 'b.test', 'x'), (2, 'c.test', 'x')")
	plain := sqliteFile(t, "CREATE TABLE items (id INTEGER)")
	for name, c := range map[string]struct {
		src  *db.Source
		want []string
		not  []string
	}{
		"hyn":      {&db.Source{URL: "sqlite://" + hyn}, []string{"tenancy: hyn", "tenants: a.test"}, nil},
		"stancl":   {&db.Source{URL: "sqlite://" + stancl}, []string{"tenancy: stancl", "tenants: b.test, c.test"}, nil},
		"custom":   {&db.Source{URL: "sqlite://" + hyn, TenantQuery: "SELECT 1 WHERE 0 = ?"}, []string{"tenancy: custom query"}, []string{"tenants:"}},
		"none":     {&db.Source{URL: "sqlite://" + plain}, []string{"tenancy: none"}, []string{"tenants:"}},
		"userinfo": {&db.Source{URL: "mysql://u:p{tenant}@127.0.0.1:1/db"}, []string{"WEBSCOPE_DB_URL: FAIL", "{tenant} in the user or password"}, []string{"no ping:", "SELECT 1 answered"}},
		"template": {&db.Source{URL: "sqlite://" + filepath.Dir(plain) + "/{tenant}.db"}, []string{"WEBSCOPE_DB_URL: template", "no ping", "tenancy: template"}, []string{"FAIL", "SELECT 1 answered"}},
	} {
		out := runDoctor(t, &Tool{Src: c.src})
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("%s: no %q in\n%s", name, w, out)
			}
		}
		for _, w := range c.not {
			if strings.Contains(out, w) {
				t.Errorf("%s: unexpected %q in\n%s", name, w, out)
			}
		}
	}
}

func TestAnOrphanDomainIsNotATenant(t *testing.T) {
	stancl := sqliteFile(t, "CREATE TABLE tenants (id TEXT, data TEXT)", "CREATE TABLE domains (id INTEGER, domain TEXT, tenant_id TEXT)",
		"INSERT INTO tenants VALUES ('live', NULL)", "INSERT INTO domains VALUES (1, 'gone.test', 'deleted'), (2, 'live.test', 'live')")
	s := &db.Source{URL: "sqlite://" + stancl}
	if got := s.OnlyTenant(t.Context()); got != "live.test" {
		t.Errorf("OnlyTenant = %q", got)
	}
	if got := strings.Join(s.TenantNames(t.Context()), ","); got != "live.test" {
		t.Errorf("TenantNames = %q", got)
	}
}
