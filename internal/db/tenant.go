package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ValidName is what a table or column name may be.
var ValidName = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

var tenantName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)

// ValidTenant is what the name of a tenant's database may be: it ends up in a connection, so it must not carry anything else. A hyphen is allowed (stancl ids
// are often UUIDs) but not first, and at most 64 bytes. Hyn Tenancy's names (hex) pass too.
func ValidTenant(name string) bool { return len(name) <= 64 && tenantName.MatchString(name) }

// Tenancy forms webscope tells apart.
const (
	TenancyHyn      = "hyn"
	TenancyStancl   = "stancl"
	TenancyTemplate = "template"
	TenancyCustom   = "custom query"
	TenancyNone     = "none"
)

// templateMark in WEBSCOPE_DB_URL means one database per customer and no central one: the tenant of the call replaces it.
const templateMark = "{tenant}"

var errNoTenantForTemplate = errors.New("WEBSCOPE_DB_URL is a template ({tenant}) and the call named no tenant")

// Template reports whether the URL is a template with {tenant}.
func (s *Source) Template() bool { return strings.Contains(s.URL, templateMark) }

// stanclTenantQuery finds the database of a tenant of stancl/tenancy: tenants.data["tenancy_db_name"], else the factory name "tenant"+id. nil for SQL Server.
func stanclTenantQuery(driver string) string {
	from := ` FROM domains d JOIN tenants t ON t.id = d.tenant_id WHERE d.domain = ?`
	switch driver {
	case "mysql":
		return `SELECT COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(t.data, '$.tenancy_db_name')), 'null'), CONCAT('tenant', t.id))` + from
	case "postgres":
		return `SELECT COALESCE((t.data::jsonb)->>'tenancy_db_name', 'tenant' || t.id::text)` + from
	case "sqlite":
		return `SELECT COALESCE(json_extract(t.data, '$.tenancy_db_name'), 'tenant' || t.id)` + from
	}
	return ""
}

// Tenancy is the form of multi-tenancy of the central database, found once: a TenantQuery of its own is custom; otherwise hostnames+websites mean Hyn and
// domains+tenants mean stancl; the template URL has no central database to look at.
func (s *Source) Tenancy(ctx context.Context) string {
	switch {
	case s.Template():
		return TenancyTemplate
	case s.TenantQuery == HynTenantQuery:
		return TenancyHyn
	case s.TenantQuery != "":
		return TenancyCustom
	}
	s.fmu.Lock()
	defer s.fmu.Unlock()
	if s.form != "" {
		return s.form
	}
	conn, driver, err := s.conn("")
	if err != nil {
		return TenancyNone
	}
	has := func(tables ...string) (bool, bool) { // found, conclusive
		for _, t := range tables {
			cctx, cancel := context.WithTimeout(ctx, QueryTimeout)
			rows, err := conn.QueryContext(cctx, "SELECT 1 FROM "+For(driver).Quote(t)+" WHERE 1 = 0")
			if err == nil {
				rows.Close()
			}
			cancel()
			if err != nil {
				return false, isMissingTable(err.Error())
			}
		}
		return true, true
	}
	form := TenancyNone
	hyn, c1 := has("hostnames", "websites")
	stancl, c2 := false, true
	if !hyn && driver != "sqlserver" {
		stancl, c2 = has("domains", "tenants")
	}
	switch {
	case hyn:
		form = TenancyHyn
	case stancl:
		form = TenancyStancl
	}
	if form != TenancyNone || (c1 && c2) {
		s.form = form
	}
	return form
}

func isMissingTable(msg string) bool {
	return strings.Contains(msg, "Error 1146") || strings.Contains(msg, "no such table") || strings.Contains(msg, "SQLSTATE 42P01") || strings.Contains(msg, "Invalid object name")
}

// lookupQuery is the query that finds the database of a tenant, by the form of tenancy.
func (s *Source) lookupQuery(ctx context.Context, driver string) (string, error) {
	switch s.Tenancy(ctx) {
	case TenancyHyn:
		return HynTenantQuery, nil
	case TenancyStancl:
		return stanclTenantQuery(driver), nil
	case TenancyCustom:
		return s.TenantQuery, nil
	}
	return "", errors.New("the central database has no tenant tables (hostnames and websites, or domains and tenants)")
}

// tenantDatabase asks the central database for the database of tenant. lookup has one ? (the tenant) and returns the database name in its
// first column; if a second column has a value the tenant is managed some other way, which this version does not support.
// No row, more than one row and an invalid name are errors: nothing is chosen for the caller.
func tenantDatabase(ctx context.Context, db *sql.DB, driver, lookup, tenant string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: For(driver).ReadOnly()})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, For(driver).Params(lookup), tenant)
	if err != nil {
		return "", fmt.Errorf("tenant lookup failed: %w", err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return "", err
	}
	var names []string
	var managed sql.NullString
	for rows.Next() && len(names) < 2 {
		cells := make([]sql.NullString, len(cols))
		ptrs := make([]any, len(cols))
		for i := range cells {
			ptrs[i] = &cells[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return "", err
		}
		names = append(names, cells[0].String)
		if len(cols) > 1 && cells[1].Valid && cells[1].String != "" {
			managed = cells[1]
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	switch {
	case len(names) == 0:
		return "", fmt.Errorf("tenant %q not found in the central database", tenant)
	case len(names) > 1:
		return "", fmt.Errorf("tenant %q is ambiguous: more than one database matches", tenant)
	case managed.Valid:
		return "", fmt.Errorf("tenant %q uses managed_by_database_connection (%s): not supported", tenant, managed.String)
	case !ValidTenant(names[0]):
		return "", fmt.Errorf("the database name of tenant %q is not valid", tenant)
	}
	return names[0], nil
}
