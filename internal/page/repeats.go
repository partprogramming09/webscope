package page

import (
	"cmp"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const (
	burstMs   = 1000 // requests that start this close together come from one action or one drawing of the screen, not from a timer
	minSame   = 3    // equal reads in a burst; two are common (a list and its counter ask for the same thing)
	minRows   = 5    // reads that differ only in an id
	slowMs    = 2000
	maxListed = 3 // lines of each kind
)

var (
	idPart   = regexp.MustCompile(`^(?:\d+|[0-9a-fA-F]{8}-[0-9a-fA-F-]{27})$`)
	kindOnly = regexp.MustCompile(`^\[\w+\]$`) // a body page.js could not read, such as [FormData]: two of them may differ
)

// timing says which captured requests were repeated within a second and which were slow, or "" when none was. It states what was seen: whether it is a
// fault (one request per row, a double send) is for the reader. A request with no start time, from an older helper, is left out of the repeats.
func timing(caps []Capture) string {
	type group struct {
		what  string
		start []int64
		ids   map[string]bool
	}
	same, rows := map[string]*group{}, map[string]*group{}
	add := func(m map[string]*group, key, what, id string, at int64) {
		g := m[key]
		if g == nil {
			g = &group{what: what, ids: map[string]bool{}}
			m[key] = g
		}
		g.start = append(g.start, at)
		g.ids[id] = true
	}
	var slow []Capture
	for _, c := range caps {
		if c.D >= slowMs {
			slow = append(slow, c)
		}
		if c.A <= 0 || kindOnly.MatchString(c.Req) || strings.Contains(c.Req, "…(+") {
			continue
		}
		path := pathOf(c.U)
		add(same, c.M+" "+c.U+"\n"+c.Req, c.M+" "+path, "", c.A)
		if c.M == "GET" {
			parts, ids := strings.Split(path, "/"), []string{}
			for i, s := range parts {
				if idPart.MatchString(s) {
					parts[i] = "{}"
					ids = append(ids, s)
				}
			}
			if len(ids) > 0 {
				shape := "GET " + strings.Join(parts, "/")
				add(rows, shape, shape, strings.Join(ids, "/"), c.A)
			}
		}
	}
	list := func(title string, m map[string]*group, fits func(*group, int) bool) string {
		var hits []string
		for _, k := range sortedKeys(m) {
			g := m[k]
			if n := burst(g.start); fits(g, n) {
				hits = append(hits, fmt.Sprintf("%s ×%d", clip(oneLine(g.what), 120), n))
			}
		}
		return listed(title, hits)
	}
	var out []string
	for _, s := range []string{
		list("Repeated within 1 s, same address and body", same, func(g *group, n int) bool {
			return n >= minSame || n >= 2 && !strings.HasPrefix(g.what, "GET ") && !strings.HasPrefix(g.what, "HEAD ") && !strings.HasPrefix(g.what, "OPTIONS ")
		}),
		list("Same address with another id within 1 s (one request per row?)", rows, func(g *group, n int) bool { return n >= minRows && len(g.ids) >= minRows }),
	} {
		if s != "" {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(slow, func(a, b Capture) int { return cmp.Compare(b.D, a.D) })
	var hits []string
	for _, c := range slow {
		hits = append(hits, clip(oneLine(c.M+" "+pathOf(c.U)), 120)+took(c))
	}
	if s := listed(fmt.Sprintf("Slow (%d s or more)", slowMs/1000), hits); s != "" {
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

func listed(title string, hits []string) string {
	if len(hits) == 0 {
		return ""
	}
	more := ""
	if len(hits) > maxListed {
		more = fmt.Sprintf(" | … %d more", len(hits)-maxListed)
		hits = hits[:maxListed]
	}
	return title + ": " + strings.Join(hits, " | ") + more
}

// burst is the most starts that fall within burstMs of one of them.
func burst(at []int64) int {
	at = slices.Sorted(slices.Values(at))
	best, from := 0, 0
	for i := range at {
		for at[i]-at[from] > burstMs {
			from++
		}
		best = max(best, i-from+1)
	}
	return best
}

// pathOf is the path of an address: its query can hold a token.
func pathOf(u string) string {
	if p, err := url.Parse(u); err == nil && p.Path != "" {
		return p.Path
	}
	path, _, _ := strings.Cut(u, "?")
	return path
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
