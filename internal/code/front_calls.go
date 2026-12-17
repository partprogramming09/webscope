package code

import (
	"regexp"
	"slices"
	"strings"
)

// call is one HTTP call read from the source text: its verb, its URL and the byte where the call starts.
type call struct {
	verb, url string
	at        int
}

var (
	genericFetch     = regexp.MustCompile("\\b(?:\\$fetch|useFetch|fetch)\\(\\s*(?:`([^`]+)`|'([^']+)'|\"([^\"]+)\")")
	fetchMethod      = regexp.MustCompile(`method\s*:\s*['"](\w+)['"]`)
	axiosInstance    = regexp.MustCompile(`(\w+)\s*=\s*axios\.create\(`)
	kyInstance       = regexp.MustCompile(`(\w+)\s*=\s*ky\.(?:create|extend)\(`)
	httpClientParam  = regexp.MustCompile(`\b(\w+)\s*:\s*HttpClient\b`)
	httpClientInject = regexp.MustCompile(`\b(\w+)\s*=\s*inject\(\s*HttpClient\s*\)`)
	axiosCreate      = regexp.MustCompile(`(\w+)\s*=\s*axios\.create\(\s*\{`)
	kyCreate         = regexp.MustCompile(`(\w+)\s*=\s*ky\.(?:create|extend)\(\s*\{`)
	instanceBase     = regexp.MustCompile(`(?:baseURL|prefixUrl)\s*:\s*['"]([^'"]+)['"]`)
	urlHead          = regexp.MustCompile(`^(?:\$\{[^}]*\}|https?://[^/]+)`)
)

// scanCalls learns the HTTP clients of a front project from its texts and returns a reader for one file: fetch, $fetch, axios, http, ky and the
// instances made with axios.create, ky.create and ky.extend. A literal baseURL or prefixUrl is put in front of the URL of its instance; a
// variable or env one leaves the URL as written.
func scanCalls(texts map[string]string) func(text string) []call {
	clients := []string{"axios", "http", "httpClient", "api", "ky"}
	base := map[string]string{}
	for _, text := range texts {
		for _, re := range []*regexp.Regexp{axiosInstance, kyInstance, httpClientParam, httpClientInject} {
			for _, m := range re.FindAllStringSubmatch(text, -1) {
				if q := regexp.QuoteMeta(m[1]); !slices.Contains(clients, q) {
					clients = append(clients, q)
				}
			}
		}
		for _, re := range []*regexp.Regexp{axiosCreate, kyCreate} {
			for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
				if b := instanceBase.FindStringSubmatch(braced(text, m[1]-1)); b != nil {
					base[text[m[2]:m[3]]] = strings.TrimRight(b[1], "/")
				}
			}
		}
	}
	verbCall := regexp.MustCompile("\\b(" + strings.Join(clients, "|") + ")\\.(get|post|put|patch|delete)(?:<[^>]*>)?\\(\\s*(?:`([^`]+)`|'([^']+)'|\"([^\"]+)\")")
	return func(text string) []call {
		var out []call
		add := func(verb, url, prefix string, at int) {
			bare := "/" + strings.TrimLeft(url, "/")
			if prefix != "" && bare != prefix && !strings.HasPrefix(bare, prefix+"/") && !strings.Contains(url, "://") && !strings.HasPrefix(url, "${") {
				url = prefix + "/" + strings.TrimLeft(url, "/")
			}
			out = append(out, call{verb: verb, url: urlHead.ReplaceAllString(url, ""), at: at})
		}
		for _, h := range verbCall.FindAllStringSubmatchIndex(text, -1) {
			client := text[h[2]:h[3]]
			verb := strings.ToUpper(text[h[4]:h[5]])
			for g := 6; g <= 10; g += 2 {
				if h[g] >= 0 {
					add(verb, urlTail(text[h[g]:h[g+1]], text[h[1]:]), base[client], h[0])
				}
			}
		}
		for _, h := range genericFetch.FindAllStringSubmatchIndex(text, -1) {
			verb := "GET"
			if v := fetchMethod.FindStringSubmatch(text[h[1]:min(len(text), h[1]+200)]); v != nil {
				verb = strings.ToUpper(v[1])
			}
			for g := 2; g <= 6; g += 2 {
				if h[g] >= 0 {
					add(verb, text[h[g]:h[g+1]], "", h[0])
				}
			}
		}
		slices.SortFunc(out, func(a, b call) int { return a.at - b.at })
		return out
	}
}

// braced is the object literal that opens at text[open], to its matching brace or at most 2000 bytes: nested headers and params stay inside it.
func braced(text string, open int) string {
	depth := 0
	for i := open; i < len(text) && i < open+2000; i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return text[open : i+1]
			}
		}
	}
	return text[open:min(len(text), open+2000)]
}
