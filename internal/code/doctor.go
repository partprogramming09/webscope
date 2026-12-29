package code

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/partprogramming09/webscope/internal/db"
)

// doctor checks the setup in one answer: each variable (set, and what it points at), the database with SELECT 1, and the tenants it knows.
// It reads only: it creates nothing, writes nothing and never prints a password.
func (c *Tool) doctor(ctx context.Context) string {
	var lines, fixes []string
	add := func(name, status, detail string) {
		l := name + ": " + status
		if detail != "" {
			l += " · " + detail
		}
		lines = append(lines, l)
	}
	fix := func(s string) { fixes = append(fixes, s) }

	switch {
	case c.Src == nil || c.Src.URL == "":
		add("WEBSCOPE_DB_URL", "MISSING", "query, check and code fields need it")
		fix("set WEBSCOPE_DB_URL to the read-only database (mysql://user:password@host:3306/db)")
	case c.Src.TemplateInUserinfo():
		add("WEBSCOPE_DB_URL", "FAIL", "{tenant} in the user or password")
		fix("put {tenant} in the database name or the host of WEBSCOPE_DB_URL")
	case c.Src.Template():
		add("WEBSCOPE_DB_URL", "template", "one database per tenant, so no ping: a call names the tenant that replaces {tenant}")
		add("tenancy", db.TenancyTemplate, "no central database; pass tenant on each call")
	default:
		if err := c.Src.Ping(ctx); err != nil {
			msg := db.Redact(err.Error(), db.Password(c.Src.URL))
			kind := map[string]string{"db_env": "the URL is malformed", "db_conn": "the database is not reachable at that address", "db_perm": "the user or password was refused"}[db.ConnKind(msg)]
			if kind == "" {
				kind = msg
			}
			add("WEBSCOPE_DB_URL", "FAIL", kind)
			fix("fix the connection: " + kind)
		} else {
			if w := sqlServerWrites(ctx, c.Src); w != "" {
				add("WEBSCOPE_DB_URL", "ok", "SELECT 1 answered; the login can write ("+w+")"+tenantNote(ctx, c.Src))
				fix("use a SQL Server login with only db_datareader: there the server cannot refuse a write by itself, the login does")
			} else {
				add("WEBSCOPE_DB_URL", "ok", "SELECT 1 answered"+tenantNote(ctx, c.Src))
			}
			add("tenancy", c.Src.Tenancy(ctx), "")
		}
	}

	appURL, appDown := os.Getenv("WEBSCOPE_APP_URL"), false
	switch {
	case appURL == "":
		add("WEBSCOPE_APP_URL", "MISSING", "page needs the address of the app")
		fix("set WEBSCOPE_APP_URL to the app's address, e.g. http://localhost:5173")
	default:
		if bad := badAddress(appURL); bad != "" {
			add("WEBSCOPE_APP_URL", "FAIL", bad)
			fix("write each address of WEBSCOPE_APP_URL as scheme://host[:port], separated by commas")
		} else {
			switch down, tried := silentAddresses(ctx, appURL); {
			case len(down) == 0:
				add("WEBSCOPE_APP_URL", "ok", appURL)
			case len(down) < tried:
				add("WEBSCOPE_APP_URL", "ok", appURL+"; no answer now: "+strings.Join(down, ", "))
			default:
				add("WEBSCOPE_APP_URL", "no answer", appURL+"; well written, but nothing listens there from where webscope runs")
				appDown = true
			}
		}
	}

	folder := func(name, path, needs string, required bool) {
		switch fi, err := os.Stat(path); {
		case path == "" && required:
			add(name, "not set", needs)
		case path == "":
			add(name, "not set", "optional, "+needs)
		case err != nil || !fi.IsDir():
			add(name, "FAIL", path+" is not a folder")
			fix("point " + name + " at an existing folder")
		default:
			add(name, "ok", path)
		}
	}
	folder("WEBSCOPE_BACKEND", c.Backend, "needs it: code consumers, map_back, contract, legacy columns", true)
	folder("WEBSCOPE_FRONT", c.Front, "needs it: code map, contract, flows", true)
	folder("WEBSCOPE_LEGACY", c.Legacy, "needs it: code legacy", true)
	if c.Backend != "" || c.Front != "" {
		st := c.stack()
		detail := "back by " + st.BackBy + "; front by " + st.FrontBy
		if st.Note != "" {
			detail += "; " + st.Note
		}
		add("Stack", st.Back.Name()+"/"+st.Front.Name(), detail)
	}
	for _, u := range strings.Split(os.Getenv("WEBSCOPE_UPLOADS"), ",") {
		if u = strings.TrimSpace(u); u != "" {
			folder("WEBSCOPE_UPLOADS", u, "", false)
		}
	}
	if d := os.Getenv("WEBSCOPE_DOWNLOADS"); d != "" {
		folder("WEBSCOPE_DOWNLOADS", d, "", false)
	}
	if l := os.Getenv("WEBSCOPE_LOG"); l != "" {
		if fi, err := os.Stat(l); err != nil || fi.IsDir() {
			add("WEBSCOPE_LOG", "FAIL", l+" is not a file")
			fix("point WEBSCOPE_LOG at the backend log file")
		} else {
			add("WEBSCOPE_LOG", "ok", l)
		}
	}

	out := strings.Join(lines, "\n")
	const start = "start the app before using page (query, check and code work without it)"
	if len(fixes) == 0 && appDown {
		return out + "\nNext: " + start + "." // not a setting: the server needs no restart for it
	}
	if appDown {
		fixes = append(fixes, start)
	}
	if len(fixes) == 0 {
		return out + "\nReady: nothing to fix. (A variable marked not set only disables the actions listed next to it.)"
	}
	return out + "\nNext: " + strings.Join(fixes, "; ") + ". Then restart the server and call code(doctor) again."
}

// badAddress says what is wrong with a comma-separated list of app addresses, or "" when each is scheme://host.
func badAddress(list string) string {
	for _, a := range strings.Split(list, ",") {
		a = strings.TrimSpace(a)
		if l := strings.ToLower(strings.TrimSuffix(a, "/")); l == "http://localhost:*" || l == "http://127.0.0.1:*" {
			continue // the two wildcards page accepts
		}
		u, err := url.Parse(a)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Sprintf("%q is not scheme://host (http or https)", a)
		}
	}
	return ""
}

// silentAddresses gives the addresses of the list where nothing listens, and how many it tried. It opens a connection and sends nothing, so a 500, a login or
// a certificate of its own are all an answer. An address with a wildcard port cannot be tried.
func silentAddresses(ctx context.Context, list string) (down []string, tried int) {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	var addrs []string
	for _, a := range strings.Split(list, ",") {
		if a = strings.TrimSuffix(strings.TrimSpace(a), "/"); !strings.HasSuffix(a, ":*") {
			addrs = append(addrs, a)
		}
	}
	silent := make([]bool, len(addrs))
	var wg sync.WaitGroup
	for i, a := range addrs {
		wg.Go(func() { silent[i] = !listens(ctx, a) })
	}
	wg.Wait()
	for i, a := range addrs {
		if silent[i] {
			down = append(down, a)
		}
	}
	return down, len(addrs)
}

// listens says whether a connection to the host and port of an address opens.
func listens(ctx context.Context, address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	hosts := []string{u.Hostname()}
	if h := strings.ToLower(u.Hostname()); h == "localhost" || strings.HasSuffix(h, ".localhost") {
		hosts = []string{"127.0.0.1", "::1"} // a browser takes every name under localhost to this computer; the resolver of the system may not know it
	}
	for _, h := range hosts {
		if conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(h, port)); err == nil {
			conn.Close()
			return true
		}
	}
	return false
}

// tenantNote lists up to 4 host names of the central database (Hyn Tenancy or stancl), or "" when there are none or it cannot tell.
func tenantNote(ctx context.Context, s *db.Source) string {
	if names := s.TenantNames(ctx); len(names) > 0 {
		return "; tenants: " + strings.Join(names, ", ")
	}
	return ""
}

// sqlServerWrites lists the write permissions the login of a SQL Server URL holds on its database ("" for another engine, a login that only reads or
// when it cannot tell). SQL Server has no read-only session, so what the login may do is the layer that keeps the server from writing.
func sqlServerWrites(ctx context.Context, s *db.Source) string {
	conn, driver, err := s.Open(ctx, "")
	if err != nil || driver != "sqlserver" {
		return ""
	}
	perms := []string{"INSERT", "UPDATE", "DELETE", "ALTER", "EXECUTE"}
	cols := make([]string, len(perms))
	for i, p := range perms {
		cols[i] = "HAS_PERMS_BY_NAME(DB_NAME(), 'DATABASE', '" + p + "')"
	}
	has := make([]sql.NullInt64, len(perms))
	ptrs := make([]any, len(perms))
	for i := range has {
		ptrs[i] = &has[i]
	}
	ctx, cancel := context.WithTimeout(ctx, db.QueryTimeout)
	defer cancel()
	if err := conn.QueryRowContext(ctx, "SELECT "+strings.Join(cols, ", ")).Scan(ptrs...); err != nil {
		return ""
	}
	var can []string
	for i, h := range has {
		if h.Valid && h.Int64 == 1 {
			can = append(can, perms[i])
		}
	}
	return strings.Join(can, ", ")
}
