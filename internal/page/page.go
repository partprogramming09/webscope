// Package page is the page tool: snippets for testing a screen in Chrome, and the local listener that keeps the requests the page sends.
package page

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/partprogramming09/webscope/internal/input"
)

//go:embed page.js
var pageJS string

//go:embed save-cases.md
var saveCases string

// pageVer identifies the embedded helper: the first 8 hex digits of its hash.
var pageVer = fmt.Sprintf("%x", sha256.Sum256([]byte(pageJS)))[:8]

const (
	maxCaptureBody = 256 << 10 // a capture bigger than this is refused (413)
	maxCaptures    = 50        // requests kept; the oldest go first
	staleAfter     = 30        // seconds without a capture after which payloads says how to reload the helper
	storeClip      = 16 << 10  // bytes of each body kept (check compares them whole; a list answer of Acme passed 2000)
	showClip       = 600       // bytes of each body shown by payloads
	maxSimDelay    = 10000     // milliseconds a simulated answer may take
	detailClip     = 8000      // bytes of each body shown by payloads for one request picked by index
	defaultShown   = 10        // requests shown by payloads unless limit says otherwise
)

// snippetActions are the actions answered with a JavaScript snippet for javascript_tool. Anything else is answered here.
var snippetActions = []string{"state", "find", "read", "fill", "click", "press", "simulate", "open", "options", "audit", "health", "frame", "shape", "batch", "upload", "paste"}

// stepActions are the snippet actions that a batch can run, one after the other, in the same snippet. An upload step is prepared in Go first (prepareBatchUploads).
var stepActions = slices.DeleteFunc(slices.Clone(snippetActions), func(a string) bool { return a == "batch" })

// checkBatch refuses the steps of a batch that no snippet can run: none, a step that is not an object, an action the server answers by itself, or a nested batch.
func checkBatch(args map[string]any) error {
	steps, _ := args["steps"].([]any)
	if len(steps) == 0 {
		return errors.New("batch needs steps: [{action, args?}, …]")
	}
	for i, s := range steps {
		step, _ := s.(map[string]any)
		name, _ := step["action"].(string)
		if !slices.Contains(stepActions, name) {
			return fmt.Errorf("batch step %d: %q cannot run in a snippet (%s)", i+1, name, strings.Join(stepActions, ", "))
		}
	}
	return nil
}

// The help is an index, and each topic holds the lines of its actions: a session that calls help many times pays for the index, not for every action.
const helpIndex = `page(action, args?) tests a screen in your browser by returning short JavaScript snippets (run via Claude in Chrome's javascript_tool, or another browser JS runner with await:false).
Needs a tab of the app (WEBSCOPE_APP_URL) with the session already started (e.g. tabs_create_mcp in Chrome); if it shows login, stop and ask the user (never type credentials).
load: one line of JavaScript; run it after /mcp (the port changes); other actions auto-load the helper (WEBSCOPE_APP_URL must be set).
Actions by topic (help {topic} gives the arguments of each):
  screen: state, find, read, fill, click, press, options, open, batch, upload, paste, result. help {topic: "screen"}
  network: payloads, simulate. help {topic: "network"}
  audit: audit, health, frame, shape, parity. help {topic: "audit"}
  proof: download, verify. help {topic: "proof"}
Testing a form that saves: help {topic: "save"} lists the cases to try, before you start.
Writes only with the user's approval, and rows prefixed ZZ_.`

var helpTopics = map[string]string{
	"screen": `state|find|read|fill|click|press|simulate|open|options|audit|frame|shape|batch: return a snippet; run it with javascript_tool, its value is the answer. await:false (in args, any of them) leaves out the leading await, for a browser tool that says «await is not defined» and waits for a promise by itself.
  batch {steps:[{action, args?}, …], keepGoing?}: several of those actions in ONE snippet (one call instead of two per action); the answers come back numbered, a failed step stops the rest unless keepGoing, and no step starts after 38 s (javascript_tool gives about 45 s). payloads, parity, download and verify are answered by the server: call them apart.
  options {field, match?, max?, fresh?}: the choices of a select or of a Vuetify, select2 or chosen menu, without choosing one: all of a native select, and of a menu the rows seen while it scrolls (an autocomplete is searched with match); only those that contain match, up to max (30). A menu read to its end is remembered 2 minutes (the answer says how old it is): fresh:true reads it again.
  open {path}: goes to a router path from code map (/pricing/sales-tariffs) through the app's own router, which adds the tenant prefix; a path that no route owns is refused with the similar ones, and a redirect (login) is told. It waits for the screen to draw (the requests it sent answered and its text still), so the next step finds the data. Never type the URL of a screen by hand.
  state {max?}: max is characters (3000 by default), not lines. URL, title, console, headings, fields, buttons (dialog first, side menu last, disabled ones marked), alerts, errors, dialog (the one on top first, then those behind or beside it), tables.
  find {text|regex, max?}: only the fields, buttons and texts that match, each with a ref (f3 a field, b5 a button, by place on the screen as it is now) and the card or dialog it is in; when none match, the plain text of the screen that does (a cell, a paragraph). fill takes a ref as the name ({f3:"x"}) and click as {ref:"b5"}: for fields that share a name and have no id.
  read {selector?, max?}: max is characters. Text of the first match, or of the page.
  fill {fields:{label:value}} or {label:value}: by label, name, placeholder or id (a name that fits several fields fills the first, a dialog's before the page's, and the answer warns and lists the others: use an id, or the name with #2 for the second, #3…; a ref from find such as f3; or "css:" and a selector, such as "css:[data-variacion=3]", for fields with no label or id); true/false for checkboxes; select by option text; Vuetify, select2 (remote data too: it searches in the menu) and chosen menus too, named as their select; a rich-text editor (contenteditable) by its aria-label or id, or as "editor" when it has neither.
  click {text}, {selector} or {ref} (a text that belongs to no button is found as a plain element), times:2 for a double click (says whether the second click reached the button and which request was sent twice; to try it without saving, simulate {match, status:500, times:2, delay:800} first); press {key, selector?}: both then say what happened (requests with status, new alerts, errors and console errors, URL change, or "No effect seen"; click also says when another element covers the control, which a script's click ignores and a person's does not; with WEBSCOPE_LOG set, a status 0 or 5xx adds the last error lines of the backend log).
  paste {field|ref?, html?, as?}: pastes html (a sample e-mail layout by default) over the whole content of a rich-text editor and says what the editor dropped (tables, images, links, {{variables}}, backgrounds, spacing, borders, colors): what check cannot see, because the page sends it already without them. as:"code" pastes the source as plain text, as a person who copied the code does. It does not save.
upload {path, field|ref|css?}: attaches a file to an <input type=file> and fires its input and change events (a file under the temp folder or WEBSCOPE_UPLOADS, 5 MB at most, never a hidden or .env file); field names the input by its label, name or id, ref by f<N> from find, css by a selector; with only one file input on the page none is needed. It does not press the save button.
result {offset?}: javascript_tool shows only 1000 characters of what a snippet returns and blocks a text that has an = together with a ; or an & (a=1&b=2, a=1;b=2, id=a1 y; z). When an answer is longer, or has them, the snippet returns a short one that ends «page(result) gives all» (query values hidden, ; and & changed) and the helper keeps the whole answer: result gives it, in parts (answered here, no snippet).`,
	"network": `  simulate {match, status, times?, method?, body?, delay?}: the next requests whose URL contains match answer HTTP status 400-599 without reaching the app, with body (a text or an object, 2000 characters at most) or a short default message, after delay milliseconds (10000 at most; none by default); {clear:true} cancels.
payloads {limit?, match?, body?, index?, after?}: the requests the page sent and their answers, each numbered #N with the milliseconds it took (answered here, no snippet); match is a regex over "METHOD address", body a regex over what was sent and got, and both together keep the requests that fit (limit applies to those); index N gives that one request with its sent and got up to 8000 bytes. Before the list it names the requests repeated within a second (same address and body, or one per id) and those that took 2 s or more. The first line is "mark N", N the number of the last request; after N shows only the later ones and, with WEBSCOPE_LOG, the error lines the log wrote since that mark, so a click made with the browser's own tool can be read: payloads, click, payloads {after: N}.`,
	"audit": `  audit {selector?, wcag?}: what the page shows about itself, no reference screen: unrendered text ({{x}}, undefined, null, NaN, [object Object]), controls covered by another element, controls cut off by a container with overflow hidden/clip (clipped), boxes that hold more than they show and pages wider than the window (overflow), broken images, empty SVGs, visible loaders/skeletons with no pending requests (stuck loader), unreadable text contrast (<2:1; wcag:true adds the text under the WCAG AA minimum, one line for each pair of colors), overlapping text blocks, fields with no label, repeated labels, buttons with no name. «not measured» names what it could not judge, such as text over an image. A hint to look at, not a verdict; selector limits it to a part of the screen.
  health {selector?}: one-call triage combining console errors, failed (4xx/5xx/status 0), repeated or slow requests, backend log error lines (WEBSCOPE_LOG), and audit findings. Answers "Healthy: …" when nothing is wrong.
  frame {width, run?, selector?, keep?}: the current address in a frame of the same origin at width px (200-2000), and state or audit (run, audit by default) inside it, so the layout answers for that width as a phone would: the page cannot resize the real window. The frame goes away after the run (keep:true leaves it, {close:true} removes it). An app that refuses to be framed (X-Frame-Options, frame-ancestors) fails with a Next: resize the window by hand.
  shape {name, selector?}: saves what the screen, or only the part a CSS selector names, offers under a name (field labels and kinds, buttons, table columns, tabs, headings; no values) for parity.
parity {a, b, kinds?}: compares two saved shapes (say the old and the new screen) and shows only what one has and the other lacks (a repeated name once, with ×N), and fields whose kind changed (answered here, no snippet); kinds "field,column" limits it, e.g. to leave out the step buttons of a wizard. parity {req_a, req_b, map?} compares instead the latest captured request that matches each ("POST save.php": the method, then a part of the address): status and the field names sent and received, never values; map {name in a: name in b} renames a's names first.`,
	"proof": `download {arm:true} before a real click, then {wait:true, seconds?} after it, and {report:true} lists the files the session saw appear so the user can delete them (answered here, no snippet): waits for a new file in the downloads folder (WEBSCOPE_DOWNLOADS, else ~/Downloads) and gives its name, size, type by its first bytes and time, and for an xlsx, an HTML table or a text with tabs, semicolons or commas (what a legacy .xls often is) its header names and row count, never a value. No file in time is a failure: an export counts as downloaded only if this finds the file.
verify {claim, evidence?}: adds a claim of the final report to a table and answers its state, which the server decides: OBSERVADO (evidence «capture METHOD address» of a request that was captured, «check METHOD address» of a check with no differences, or «download» of a file that download wait found), INFERIDO (that capture was seen after an interceptor was put on the page) or NO VERIFICADO (no evidence, or none the server can find). verify {report:true} prints the table, {clear:true} empties it; build the report from it (answered here, no snippet).`,
	"save": saveCases,
}

// helpTopicNames are the topics in the order the index lists them.
var helpTopicNames = []string{"screen", "network", "audit", "proof", "save"}

// Capture is one request the page sent, as reported by page.js.
type Capture struct {
	M   string `json:"m"`
	U   string `json:"u"`
	S   int    `json:"s"`
	O   bool   `json:"o,omitempty"` // an opaque answer (a no-cors request to another origin): its status is 0 but it did answer
	Req string `json:"req"`
	Res string `json:"res"`
	A   int64  `json:"a,omitempty"` // when it was sent, milliseconds since 1970 by the page's clock; 0 from a helper that does not say it
	D   int    `json:"d,omitempty"` // milliseconds from the send to the end of the answer; 0 when the page did not measure it
}

// Tool hands out snippets and runs the local listener that serves page.js and keeps what the page captures. Life ends the listener.
type Tool struct {
	appURL string
	token  string
	Life   context.Context

	mu      sync.Mutex
	base    string
	caps    []Capture
	seq     int              // captures received since the server started: the number (#N) of the last one; dropping old ones does not lower it
	lastCap time.Time        // when the last capture came
	now     func() time.Time // the clock; a test sets it
	shapes  map[string]Shape
	Trace   io.Writer          // where the helper's notes about an action go, one line each; nil writes nothing
	uploads map[string]*upload // files prepared for the helper to fetch, by random id

	tampered []string // page functions replaced after the helper loaded, as the helper last said

	logFrom      int64                // where the backend log ended when the last click or key began
	logMarked    bool                 // logFrom was set
	logAt        map[int]int64        // the size of the backend log when payloads first answered mark N, by N
	LogPath      string               // the backend log; empty means WEBSCOPE_LOG
	DownloadDir  string               // where Chrome saves files; empty means WEBSCOPE_DOWNLOADS, then ~/Downloads
	dlSeen       map[string]fileMark  // the files of that folder when download was armed; nil if not armed
	checks       map[string]checkNote // what check found, by the request it compared
	claims       []claim              // the claims of the report, with the state the server gave each
	tamperedEver bool                 // an interceptor was seen since the last page(load)

	dlFiles []string // the files that download wait reported this session, with their size
	dlLast  string   // the name of the file the last download wait reported, empty if none

	refused bool // a request that held the token came from another origin than the app's

	SinkChars int    // chars of an answer that javascript_tool may show (it cuts at 1000); a longer one is kept in result and cut. 0 turns it off
	kept      string // the whole answer the helper last kept
}

func New(appURL string) *Tool {
	b := make([]byte, 16)
	rand.Read(b)
	return &Tool{appURL: appURL, token: hex.EncodeToString(b), Life: context.Background(), now: time.Now, SinkChars: 900}
}

// wildcardOrigins are the only port wildcards WEBSCOPE_APP_URL accepts, written as is by the human: any port of the local machine, for an app
// that starts on whatever port is free (a branch next to the main one). A wildcard for any other host is ignored: it would let any site in.
var wildcardOrigins = []string{"http://localhost:*", "http://127.0.0.1:*"}

// origins are the scheme://host of each address in WEBSCOPE_APP_URL (several are separated by commas), and the port wildcards above as written:
// the only origins the listener answers.
func (p *Tool) origins() []string {
	var out []string
	for _, a := range strings.Split(p.appURL, ",") {
		a = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(a)), "/")
		if strings.HasSuffix(a, ":*") {
			if slices.Contains(wildcardOrigins, a) && !slices.Contains(out, a) {
				out = append(out, a)
			}
			continue
		}
		if o := originOf(a); o != "" && !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return out
}

// allows says whether origin, as the browser writes the Origin header, is one of origins(): equal, or the wildcard's host with a port of 1 to 5 digits (or none).
func (p *Tool) allows(origin string) bool {
	for _, o := range p.origins() {
		if o == origin {
			return true
		}
		if host, ok := strings.CutSuffix(o, ":*"); ok {
			if origin == host {
				return true
			}
			if port, ok := strings.CutPrefix(origin, host+":"); ok && validPort(port) {
				return true
			}
		}
	}
	return false
}

func validPort(s string) bool {
	if s == "" || len(s) > 5 {
		return false
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
		n = n*10 + int(c-'0')
	}
	return n >= 1 && n <= 65535
}

// originOf is the origin of one address, as the browser writes it, or "" if it is not an address.
func originOf(appURL string) string {
	u, err := url.Parse(appURL)
	if err != nil || u.Host == "" {
		return ""
	}
	// As the browser writes the Origin header: lowercase, and without the port that is the default of the scheme.
	scheme, host, port := strings.ToLower(u.Scheme), strings.ToLower(u.Hostname()), u.Port()
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port == "" || (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		return scheme + "://" + host
	}
	return scheme + "://" + host + ":" + port
}

// snippet is the JavaScript for action, for a page that already holds the helper.
func snippet(action string, args map[string]any) (string, error) {
	return snippetBoot(action, args, "")
}

// What a page that cannot load the helper answers, by cause. Neither says page(load) for a policy: it loads the same script and fails the same way.
const (
	bootNoListener = "Failed: the helper script did not arrive and no page policy blocked it, so the webscope listener did not answer: the server may have restarted (the port changes) or the tab's address is not in WEBSCOPE_APP_URL. Next: run page(load) and run its line with javascript_tool for the new address; if it repeats, call code(doctor)."
	bootPolicyA    = "Failed: the page's security policy (CSP, "
	bootPolicyB    = ") blocked the helper script from the webscope listener. Next: do not repeat page(load); drive this screen with the Claude in Chrome tools (read_page, find, form_input, computer), or ask the app's team for a development policy that allows 127.0.0.1 in script-src and connect-src."
)

// snippetBoot is the JavaScript for action. The arguments enter as JSON (json.Marshal escapes <, > and line separators), never as text.
// With boot (the address of the helper script) a page that lost the helper, after a reload or a navigation, loads it first and then runs the action.
func snippetBoot(action string, args map[string]any, boot string) (string, error) {
	if !slices.Contains(snippetActions, action) {
		return "", fmt.Errorf("unknown action %q (load, state, read, fill, click, press, upload, payloads, result, simulate, audit, frame, shape, open, options, batch, parity, download, verify or help)", action)
	}
	if args == nil {
		args = map[string]any{}
	}
	if action == "batch" {
		if err := checkBatch(args); err != nil {
			return "", err
		}
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return "", err
	}
	if boot != "" {
		// The helper is loaded as a script tag. A policy that blocks it fires securitypolicyviolation (before or just after the tag's error; a violation of another kind, such as an image, does not count, and a short wait covers the late event), so the two causes read differently:
		// a policy (page(load) would fail the same way) or no answer from the listener (the server restarted, so the port changed: page(load) gives the new address).
		return fmt.Sprintf(`await((async()=>{if(window.__ws)return window.__ws;var v="",h=e=>{var d=e.effectiveDirective||e.violatedDirective||"";if(/^script-src/.test(d))v=d};document.addEventListener("securitypolicyviolation",h);await new Promise(r=>{var s=document.createElement("script");s.src=%q;s.onload=s.onerror=r;document.head.appendChild(s)});if(!window.__ws&&!v)await new Promise(r=>setTimeout(r,60));document.removeEventListener("securitypolicyviolation",h);return window.__ws||v||"none"})().then(w=>typeof w==="object"?w.%s(%s):w==="none"?%q:%q+w+%q))`, boot, action, raw, bootNoListener, bootPolicyA, bootPolicyB), nil
	}
	return fmt.Sprintf(`await (window.__ws?window.__ws.%s(%s):"Failed: webscope is not loaded in this page. Next: page(load) and run it.")`, action, raw), nil // await: fill waits for menus
}

func (p *Tool) answer(in input.Args) (string, error) {
	switch in.Action {
	case "help":
		topic := input.Str(in.Args, "topic")
		if topic == "" {
			return helpIndex, nil
		}
		if text, ok := helpTopics[topic]; ok {
			return text, nil
		}
		return "", fmt.Errorf("no topic %q: the topics are %s. Next: page(help) lists them", input.Show(topic), strings.Join(helpTopicNames, ", "))
	case "payloads":
		return p.payloads(in.Args), nil
	case "download":
		return p.download(in.Args)
	case "verify":
		return p.verify(in.Args)
	case "parity":
		return p.parity(in.Args)
	case "load":
		if len(p.origins()) == 0 {
			return "", errors.New("WEBSCOPE_APP_URL is not set, set it to the app's address, e.g. http://localhost:5173 (several, separated by commas, when the old and the new app are on different ports)")
		}
		if _, err := p.start(); err != nil {
			return "", err
		}
		p.mu.Lock()
		p.tamperedEver = false
		p.mu.Unlock()
		return fmt.Sprintf(`(()=>{if(window.__ws&&window.__wsVer!==%q)return "Failed: an older helper is in this page: reload the page, then page(load)";var s=document.createElement("script");s.src=%q;document.head.appendChild(s);return "loading the webscope helper; next: page(state)"})()`, pageVer, p.bootURL()), nil
	case "result":
		return p.result(in.Args), nil
	}
	args := in.Args
	if in.Action == "batch" {
		var err error
		if args, err = p.prepareBatchUploads(args); err != nil {
			return "", err
		}
	}
	if in.Action == "upload" {
		var err error
		if args, err = p.prepareUpload(args); err != nil {
			return "", err
		}
	}
	bare := false
	if v, ok := args["await"].(bool); ok { // an option of the snippet, not of the action
		bare = !v
		args = maps.Clone(args)
		delete(args, "await")
	}
	js, err := snippetBoot(in.Action, args, p.bootURL())
	if bare {
		js = strings.TrimSpace(strings.TrimPrefix(js, "await"))
	}
	return js, err
}

// bootURL is the address of the helper script for a page that lost it, or "" when WEBSCOPE_APP_URL is not set or the listener cannot start.
func (p *Tool) bootURL() string {
	if len(p.origins()) == 0 {
		return ""
	}
	base, err := p.start()
	if err != nil {
		return ""
	}
	return base + "/page.js?t=" + p.token + "&v=" + pageVer + "&o=" + url.QueryEscape(strings.Join(p.origins(), ",")) + "&k=" + strconv.Itoa(p.SinkChars)
}

// result gives the answer that the helper kept because javascript_tool would have cut it or blocked it, in parts of about MaxAnswer bytes (offset says where to go on).
func (p *Tool) result(args map[string]any) string {
	p.mu.Lock()
	s := p.kept
	p.mu.Unlock()
	if s == "" {
		return "no answer is kept: the helper keeps one when an answer of a snippet is longer than what javascript_tool shows (1000 characters) or has query values. Run the action again."
	}
	off := 0
	if f, ok := args["offset"].(float64); ok && f > 0 {
		off = min(int(f), len(s))
	}
	if off >= len(s) {
		return fmt.Sprintf("offset %d is past the end of the answer (%d bytes)", off, len(s))
	}
	end := min(off+input.MaxAnswer-80, len(s))
	for end < len(s) && !utf8.RuneStart(s[end]) {
		end--
	}
	if end >= len(s) {
		return s[off:]
	}
	return s[off:end] + fmt.Sprintf("\n(… %d more bytes: result {offset: %d})", len(s)-end, end)
}

// keep stores the whole answer that the helper posts, for result.
func (p *Tool) keep(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCaptureBody))
	if err != nil {
		http.Error(w, "too large", http.StatusRequestEntityTooLarge)
		return
	}
	p.mu.Lock()
	p.kept = string(body)
	p.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// Handle answers a page call: text on success, and on failure a text that starts with "Failed:" and names the next step, marked as an error.
func (p *Tool) Handle(_ context.Context, _ *mcp.CallToolRequest, in input.Args) (*mcp.CallToolResult, any, error) {
	text, err := p.answer(in)
	if err != nil {
		text = "Failed: " + strings.TrimRight(err.Error(), ". ") + ". Next: page(help) lists the actions and their arguments."
		if msg := err.Error(); strings.Contains(msg, ". Next: ") { // the error already says what to do: do not add a second Next
			text = "Failed: " + msg
		}
	}
	return &mcp.CallToolResult{IsError: err != nil, Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}

// start opens the listener on 127.0.0.1 the first time it is needed and returns its address.
func (p *Tool) start() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.base != "" {
		return p.base, nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	srv := &http.Server{Handler: p.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second}
	go srv.Serve(ln)
	go func() { <-p.Life.Done(); srv.Close() }()
	p.base = "http://" + ln.Addr().String()
	return p.base, nil
}

// guard lets a request through only with the token and, if it names an origin, the app's. It answers the CORS headers and the preflight.
func (p *Tool) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(p.token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			if !p.allows(o) {
				p.mu.Lock()
				p.refused = true
				p.mu.Unlock()
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", o)
			h.Set("Vary", "Origin")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
			h.Set("Access-Control-Allow-Headers", "Content-Type")
			h.Set("Access-Control-Allow-Private-Network", "true")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}

// healthRoute answers a short summary of failed/repeated/slow requests and backend log errors; empty when all is clean.
func (p *Tool) healthRoute(w http.ResponseWriter, _ *http.Request) {
	p.mu.Lock()
	caps := slices.Clone(p.caps)
	seq := p.seq
	p.mu.Unlock()
	first := seq - len(caps) + 1
	var bad []string
	serverFailed := false
	for i, c := range caps {
		if (c.S == 0 && !c.O) || c.S >= 400 {
			bad = append(bad, fmt.Sprintf("#%d %s %s -> %d", first+i, oneLine(c.M), clip(oneLine(hideSecrets(c.U)), 80), c.S))
		}
		if (c.S == 0 && !c.O) || c.S >= 500 {
			serverFailed = true
		}
	}
	var out []string
	if len(bad) > 0 {
		shown := bad
		if len(shown) > 5 {
			shown = shown[len(shown)-5:]
		}
		out = append(out, fmt.Sprintf("Failed requests (%d): %s", len(bad), strings.Join(shown, " | ")))
	}
	for _, s := range []string{problems(caps), timing(caps)} {
		if s != "" {
			out = append(out, s)
		}
	}
	if serverFailed {
		if lines := p.logLines(); lines != "" {
			out = append(out, "Backend log:\n"+lines)
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	io.WriteString(w, strings.Join(out, "\n"))
}

func (p *Tool) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/page.js", p.guard(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, pageJS)
	}))
	mux.HandleFunc("/capture", p.guard(p.capture))
	mux.HandleFunc("/result", p.guard(p.keep))
	mux.HandleFunc("/shape", p.guard(p.shape))
	mux.HandleFunc("/upload", p.guard(p.serveUpload))
	mux.HandleFunc("/event", p.guard(p.event))
	mux.HandleFunc("/tamper", p.guard(p.tamper))
	mux.HandleFunc("/ping", p.guard(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	mux.HandleFunc("/log", p.guard(p.logRoute))
	mux.HandleFunc("/logmark", p.guard(p.logMark))
	mux.HandleFunc("/health", p.guard(p.healthRoute))
	mux.HandleFunc("/sim", p.guard(func(w http.ResponseWriter, r *http.Request) {
		status, err := strconv.Atoi(r.URL.Query().Get("status"))
		if err != nil || status < 400 || status > 599 {
			http.Error(w, "status must be 400-599", http.StatusBadRequest)
			return
		}
		if ms, _ := strconv.Atoi(r.URL.Query().Get("delay")); ms > 0 {
			select {
			case <-time.After(time.Duration(min(ms, maxSimDelay)) * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if b := r.URL.Query().Get("body"); b != "" && len(b) <= 2000 {
			io.WriteString(w, b)
			return
		}
		io.WriteString(w, `{"message":"simulated by webscope"}`)
	}))
	return mux
}

func (p *Tool) capture(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCaptureBody))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		http.Error(w, "too large", http.StatusRequestEntityTooLarge)
		return
	}
	var c Capture
	if err != nil || json.Unmarshal(body, &c) != nil || c.U == "" {
		http.Error(w, "bad capture", http.StatusBadRequest)
		return
	}
	c.Req, c.Res = clip(c.Req, storeClip), clip(c.Res, storeClip)
	p.mu.Lock()
	p.caps = append(p.caps, c)
	p.seq++
	p.lastCap = p.now()
	if len(p.caps) > maxCaptures {
		p.caps = p.caps[len(p.caps)-maxCaptures:]
	}
	p.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// tamper records which page functions the helper saw replaced after it loaded; only the three names it watches are kept.
func (p *Tool) tamper(w http.ResponseWriter, r *http.Request) {
	var l []string
	for _, n := range strings.Split(r.URL.Query().Get("n"), ",") {
		if n == "fetch" || n == "fetch~" || n == "send" || n == "anchor click" {
			l = append(l, n)
		}
	}
	p.mu.Lock()
	p.tampered = l
	p.tamperedEver = p.tamperedEver || len(l) > 0 && !(len(l) == 1 && l[0] == "fetch~")
	p.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (p *Tool) payloads(args map[string]any) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := defaultShown
	if f, ok := args["limit"].(float64); ok && f >= 1 && f <= maxCaptures {
		n = int(f)
	}
	first := p.seq - len(p.caps) + 1 // the number of p.caps[0]
	if f, ok := args["index"].(float64); ok {
		if k := int(f) - first; f != float64(int(f)) || k < 0 || k >= len(p.caps) {
			kept := "none is kept"
			if len(p.caps) > 0 {
				kept = fmt.Sprintf("those kept are #%d to #%d", first, p.seq)
			}
			return fmt.Sprintf("Failed: no request #%v (%s). Next: page(payloads) lists them with their numbers.", f, kept)
		}
		c := p.caps[int(f)-first]
		return fmt.Sprintf("#%d %s %s %d%s\nsent: %s\ngot: %s", int(f), oneLine(c.M), oneLine(hideSecrets(c.U)), c.S, took(c), clip(hideSecrets(c.Req), detailClip), clip(hideSecrets(c.Res), detailClip))
	}
	after := -1
	if v, ok := args["after"]; ok && v != nil {
		f, isNum := v.(float64)
		if !isNum || f < 0 || f != float64(int(f)) {
			return "Failed: after must be a whole number 0 or more. Next: give the N of a mark N line an earlier page(payloads) answered."
		}
		after = int(f)
	}
	var addr, body *regexp.Regexp
	for _, f := range []struct {
		key string
		to  **regexp.Regexp
	}{{"match", &addr}, {"body", &body}} {
		if s, _ := args[f.key].(string); s != "" {
			re, err := regexp.Compile("(?i)" + s)
			if err != nil {
				return fmt.Sprintf("Failed: %s is not a regular expression (%v). Next: write it again.", f.key, err)
			}
			*f.to = re
		}
	}
	nums := make([]int, 0, len(p.caps))
	for i, c := range p.caps {
		if first+i > after && (addr == nil || addr.MatchString(c.M+" "+c.U)) && (body == nil || body.MatchString(c.Req+"\n"+c.Res)) {
			nums = append(nums, i)
		}
	}
	nums = nums[max(0, len(nums)-n):]
	list := make([]Capture, len(nums))
	for i, k := range nums {
		list[i] = p.caps[k]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "mark %d\n", p.seq)
	p.noteMark()
	if hard := slices.DeleteFunc(slices.Clone(p.tampered), func(n string) bool { return n == "fetch~" }); len(hard) > 0 {
		fmt.Fprintf(&b, "Interceptor: %s replaced after the helper loaded. These requests are what the page did with that patch, not what a real click did: do not report them as a check of the real flow.\n", strings.Join(hard, ", "))
	}
	if slices.Contains(p.tampered, "fetch~") {
		b.WriteString("Note: fetch was wrapped by another script after the helper loaded. The wrapper calls the helper (checked), so these requests are the ones the app sent; whether it changes the answers the app receives is not checked.\n")
	}
	kept := p.caps // the captures this answer is about: those after the mark when there is one
	if after >= 0 {
		kept = p.caps[min(len(p.caps), max(0, after-first+1)):]
	}
	switch {
	case addr != nil || body != nil:
		fmt.Fprintf(&b, "%d requests captured, %d match (showing last %d)", len(p.caps), len(nums), len(list))
	case after >= 0:
		fmt.Fprintf(&b, "%d requests captured, %d after #%d (showing last %d)", len(p.caps), len(kept), after, len(list))
	default:
		fmt.Fprintf(&b, "%d requests captured (showing last %d)", len(p.caps), len(list))
	}
	if len(p.caps) > 0 {
		age := int(p.now().Sub(p.lastCap).Seconds())
		fmt.Fprintf(&b, "; last one %d s ago", age)
		if age >= staleAfter {
			b.WriteString(". If the page was reloaded since, the helper is gone and nothing new is captured: run page(load) again")
		}
	}
	b.WriteString("\n")
	if after >= p.seq {
		fmt.Fprintf(&b, "no requests after #%d (last is #%d)\n", after, p.seq)
	}
	if after >= 0 && after < first-1 {
		fmt.Fprintf(&b, "requests #%d to #%d were dropped (only the last %d are kept)\n", after+1, first-1, maxCaptures)
	}
	for _, s := range []string{problems(kept), timing(kept)} {
		if s != "" {
			b.WriteString(s + "\n")
		}
	}
	if p.refused { // the origin itself is not repeated: it comes from the browser, and page(state) says "This tab is X" when it differs
		fmt.Fprintf(&b, "(requests from another origin were refused: the tab's address must be one of those in WEBSCOPE_APP_URL, %s; restart the server after changing it. Only the tab's origin counts: the address of the API the app calls need not be listed. page(state) says which address the tab has)\n", strings.Join(p.origins(), ", "))
	} else if len(p.caps) == 0 {
		b.WriteString("Next: run page(load) in the app tab, interact with the screen, or check WEBSCOPE_APP_URL with code(doctor).\n")
	}
	failed := false
	for _, c := range list {
		failed = failed || (c.S == 0 && !c.O) || c.S >= 500
	}
	tail := p.logTail(after, failed)
	for i, c := range list {
		// The method and the URL come from the page under test: one line each, and short.
		status := strconv.Itoa(c.S)
		if c.O {
			status = "opaque (no-cors: its status cannot be read)"
		}
		e := fmt.Sprintf("#%d %s %s %s%s\n", first+nums[i], clip(oneLine(c.M), 10), clip(oneLine(hideSecrets(c.U)), 300), status, took(c))
		if c.Req != "" {
			e += fmt.Sprintf("  sent: %s\n", oneLine(clip(hideSecrets(c.Req), showClip)))
		}
		if c.Res != "" {
			e += fmt.Sprintf("  got: %s\n", oneLine(clip(hideSecrets(c.Res), showClip)))
		}
		if b.Len()+len(e)+len(tail) > input.MaxAnswer {
			fmt.Fprintf(&b, "(… %d more requests not shown: ask for fewer with limit)\n", len(list)-i)
			break
		}
		b.WriteString(e)
	}
	b.WriteString(tail)
	return strings.TrimRight(b.String(), "\n")
}

// logTail is the part of a payloads answer about the backend log: with a mark (after >= 0), the error lines written since that mark was first
// given; without one, the lines since the last click or key, and only when a shown request failed. Empty without a log. The caller holds p.mu.
func (p *Tool) logTail(after int, failed bool) string {
	path := p.logPath()
	if path == "" {
		return ""
	}
	if after >= 0 {
		from, ok := p.logAt[after]
		if !ok {
			return fmt.Sprintf("\nno log mark %d: log lines not read", after)
		}
		if i, err := os.Stat(path); err == nil && i.Size() < from {
			return fmt.Sprintf("\nthe log is shorter than at mark %d (rotated or cut): log lines not read", after)
		}
		if l := p.logLinesFrom(from); l != "" {
			return fmt.Sprintf("\nBackend log since mark %d (its error lines, as the log wrote them):\n%s", after, l)
		}
		return ""
	}
	from := int64(-1)
	if p.logMarked {
		from = p.logFrom
	}
	if l := p.logLinesFrom(from); failed && l != "" {
		return "\nBackend log (the last error lines of WEBSCOPE_LOG, as the log wrote them):\n" + l
	}
	return ""
}

// took is the time a request took as " 340 ms", or "" when it was not measured.
func took(c Capture) string {
	if c.D <= 0 {
		return ""
	}
	return fmt.Sprintf(" %d ms", c.D)
}

// problems summarises the captured requests that failed (4xx, 5xx, no answer) over all of them, or "" when none did.
func problems(caps []Capture) string {
	var c4, c5, c0 int
	for _, c := range caps {
		switch {
		case c.O:
		case c.S == 0:
			c0++
		case c.S >= 500:
			c5++
		case c.S >= 400:
			c4++
		}
	}
	var parts []string
	for _, x := range []struct {
		n    int
		what string
	}{{c4, "4xx"}, {c5, "5xx"}, {c0, "no answer (status 0)"}} {
		if x.n > 0 {
			parts = append(parts, fmt.Sprintf("%d with %s", x.n, x.what))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return fmt.Sprintf("Problems: %s of %d captured", strings.Join(parts, ", "), len(caps))
}

func oneLine(s string) string { return strings.NewReplacer("\r", "", "\n", `\n`).Replace(s) }

// clip cuts s to n bytes at a character boundary and says how much was left out.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…(+" + strconv.Itoa(len(s)-n) + " bytes)"
}

// Captures is a copy of the requests the page sent, oldest first.
func (p *Tool) Captures() []Capture {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.caps)
}

// eventActions and eventNotes are the only words an /event line may carry: the helper names an action and what kind of answer it gave, never a value of the page.
var (
	eventActions = []string{"state", "find", "read", "fill", "click", "press", "upload", "paste", "simulate", "open", "options", "audit", "frame", "shape", "batch"}
	eventNotes   = []string{"ok", "failed", "no_effect", "nothing_to_click", "not_found", "click_on_disabled", "repeated_confirmation", "form_disabled", "interceptor", "fetch_wrapper", "still_pending", "new_alerts", "new_errors", "cut"}
)

// event writes one line to Trace for an action the helper ran, when both words are in the lists above.
func (p *Tool) event(w http.ResponseWriter, r *http.Request) {
	a, n := r.URL.Query().Get("a"), r.URL.Query().Get("n")
	if p.Trace != nil && slices.Contains(eventActions, a) {
		for _, note := range strings.Split(n, ",") {
			if slices.Contains(eventNotes, note) {
				fmt.Fprintf(p.Trace, "webscope: event page %s %s\n", a, note)
			}
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
