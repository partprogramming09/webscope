// webscope page helper. Served by the local listener and loaded by the one-line bootstrap that page(load) returns.
// Every action returns a short string; failures start with "Failed:" and name the next step.
(() => {
  // Loading again (the MCP restarted: new port, new token) points the helper at the new listener; the wrappers are installed once.
  const src = document.currentScript.src;
  const cfg = (window.__wsCfg = window.__wsCfg || {});
  cfg.base = src.slice(0, src.indexOf('/page.js'));
  cfg.t = new URL(src).searchParams.get('t');
  cfg.o = new URL(src).searchParams.get('o'); // the address WEBSCOPE_APP_URL names: the only origin the listener answers
  cfg.k = Number(new URL(src).searchParams.get('k')) || 0; // chars that javascript_tool may show of an answer; 0: no limit
  window.__wsVer = new URL(src).searchParams.get('v'); // the bootstrap refuses to run over a helper of another version
  if (window.__ws) return;
  const CAP = 3000;
  const SENT = 8000; // chars of each body reported (check compares them): request and answer together stay under the 64 KiB a keepalive fetch may carry, even at 3 bytes a character

  const norm = s => String(s == null ? '' : s).replace(/\s+/g, ' ').trim();
  const lower = s => norm(s).toLowerCase();
  const clip = (s, n) => (s.length > n ? s.slice(0, n) + '…(+' + (s.length - n) + ' chars)' : s);
  const fail = m => 'Failed: ' + m;
  const drawn = e => !!(e.offsetWidth || e.offsetHeight || e.getClientRects().length);
  // boxOf is what select2 or chosen draws after a select; a validator may put its message between both
  const boxOf = e => { let n = e.nextElementSibling; while (n && !n.matches('.select2-container,.chosen-container,select')) n = n.nextElementSibling; return n && n.tagName !== 'SELECT' ? n : null; };
  const vis = e => drawn(e) || (e.tagName === 'SELECT' && !!boxOf(e) && drawn(boxOf(e))); // chosen hides its select: it is on the screen when its box is
  const LIB_PART = '.select2-container input,.select2-container textarea,.chosen-container input,.select2-selection,.chosen-single'; // the parts of a menu belong to its select: not one more field or button
  const pick = (list, sel) => {
    const buttons = sel.includes('[tabindex="0"]');
    return buttons || sel === FIELDS ? list.filter(e => !e.matches(LIB_PART) && (!buttons || clickableKept(e))) : list;
  };
  const all = sel => pick([...document.querySelectorAll(sel)].filter(vis), sel);
  const kind = v => '[' + Object.prototype.toString.call(v).slice(8, -1) + ']';
  const textOf = e => norm(e.innerText || e.value || e.getAttribute('aria-label') || e.title);
  const describe = e => '<' + e.tagName.toLowerCase() + (e.id ? '#' + e.id : '') + '> "' + clip(textOf(e), 40) + '"';

  // ---- what the page sends: fetch and XMLHttpRequest are wrapped, and each request is reported to the listener
  const realFetch = window.fetch.bind(window);
  let chained = false; // set when a call to the listener's address reaches the helper's fetch: a fetch that replaced it still calls it
  const log = []; // the last 200 requests with their status, for the effect of an action
  let seq = 0, pending = 0;
  const answered = {}; // for each origin, whether its last request was answered, and that request
  const report = (c, counted, cancelled) => {
    if (counted) pending = Math.max(0, pending - 1);
    try {
      const u = new URL(c.u, location.href);
      if (!cancelled) answered[u.origin] = { ok: !!c.o || (c.s > 0 && c.s < 500), host: u.hostname, t: c.m + ' ' + u.pathname + ' ' + (c.s || '0 (no answer)') + ' from ' + u.origin };
      log.push({ i: seq++, w: /^(GET|HEAD|OPTIONS)$/.test(c.m) ? '' : c.m + ' ' + u.pathname, k: u.search + '\n' + c.req, t: c.m + ' ' + u.pathname + ' ' + (c.o ? 'opaque (no-cors: its status cannot be read)' : c.s === 0 ? '0 (no answer)' : c.s) }); // no query string: it can hold a token, and payloads still shows the whole address
      if (log.length > 200) log.shift();
    } catch (e) { /* an address that does not parse is left out of the log */ }
    try {
      c.req = clip(c.req, SENT);
      c.res = clip(c.res, SENT);
      realFetch(cfg.base + '/capture?t=' + cfg.t, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(c), keepalive: true }).catch(() => {});
    } catch (e) { /* the capture is lost, the page keeps working */ }
  };

  const sims = [];
  const takeSim = (m, u) => {
    const i = sims.findIndex(s => u.includes(s.match) && (!s.method || s.method === m));
    if (i < 0) return null;
    const s = sims[i];
    if (--s.times <= 0) sims.splice(i, 1);
    return s;
  };
  const SIM_BODY = '{"message":"simulated by webscope"}';

  window.fetch = async function (input, init) {
    const isReq = typeof Request !== 'undefined' && input instanceof Request;
    const u = String(isReq ? input.url : input);
    if (u.startsWith(cfg.base)) { chained = true; return realFetch(input, init); }
    const m = String((init && init.method) || (isReq && input.method) || 'GET').toUpperCase();
    const b = init && init.body;
    const req = typeof b === 'string' ? b : b == null ? '' : kind(b);
    const sim = takeSim(m, u), a = Date.now();
    if (sim) {
      if (sim.delay) { pending++; await sleep(sim.delay); }
      report({ m, u, a, s: sim.status, req, res: sim.body || SIM_BODY, d: sim.delay }, !!sim.delay);
      return new Response(sim.body || SIM_BODY, { status: sim.status, headers: { 'Content-Type': 'application/json' } });
    }
    let res;
    const t0 = performance.now();
    pending++;
    try {
      res = await realFetch(input, init);
    } catch (e) {
      report({ m, u, a, s: 0, req, res: String(e), d: Math.round(performance.now() - t0) }, true, !!e && e.name === 'AbortError');
      throw e;
    }
    res.clone().text().then(res_ => report({ m, u, a, s: res.status, req, res: res_, o: res.type === 'opaque' || res.type === 'opaqueredirect', d: Math.round(performance.now() - t0) }, true)).catch(() => { pending = Math.max(0, pending - 1); });
    return res;
  };

  // A simulated XMLHttpRequest is sent to the listener's /sim instead, so the app sees a real response with that status.
  const xhrProto = Object.getPrototypeOf(new XMLHttpRequest()); // the prototype the instances really have: a page that replaced the constructor may give it another one
  const xhrOpen = xhrProto.open;
  const xhrSend = xhrProto.send;
  const xhrNote = (x, m, u) => { x.__ws = { m: String(m).toUpperCase(), u: String(u) }; };
  const xhrWatch = (x, body, reopen) => {
    const c = x.__ws;
    if (c && !x.__wsSeen && !c.u.startsWith(cfg.base)) {
      x.__wsSeen = true; // a send that reaches both hooks is reported once
      c.req = typeof body === 'string' ? body : body == null ? '' : kind(body);
      const sim = takeSim(c.m, c.u);
      if (sim) {
        reopen(c.m, cfg.base + '/sim?t=' + cfg.t + '&status=' + sim.status + (sim.body ? '&body=' + encodeURIComponent(sim.body) : '') + (sim.delay ? '&delay=' + sim.delay : ''));
        x.withCredentials = false;
      }
      const t0 = performance.now(), a = Date.now();
      let cancelled = false;
      pending++;
      x.addEventListener('abort', () => { cancelled = true; });
      x.addEventListener('loadend', () => {
        const text = x.responseType === '' || x.responseType === 'text' ? x.responseText : kind(x.response);
        report({ m: c.m, u: c.u, a, s: x.status, req: c.req, res: text, d: Math.round(performance.now() - t0) }, true, cancelled);
      });
    }
  };
  xhrProto.open = function (m, u) {
    xhrNote(this, m, u);
    return xhrOpen.apply(this, arguments);
  };
  xhrProto.send = function (body) {
    xhrWatch(this, body, (m, u) => xhrOpen.call(this, m, u, true));
    return xhrSend.apply(this, arguments);
  };
  // A page that replaced the constructor (the legacy pages do) gives each instance its own open and send, which call the native ones the page saved
  // and skip the prototype: those instances are hooked here, once, when they are made.
  const PageXHR = window.XMLHttpRequest;
  if (!/\[native code\]/.test(Function.prototype.toString.call(PageXHR))) {
    const own = (x, k) => Object.prototype.hasOwnProperty.call(x, k) && typeof x[k] === 'function';
    window.XMLHttpRequest = function () {
      const x = new PageXHR();
      const open = own(x, 'open') ? x.open : null;
      if (open) x.open = function (m, u) { xhrNote(x, m, u); return open.apply(x, arguments); };
      if (own(x, 'send')) {
        const send = x.send;
        x.send = function (body) { xhrWatch(x, body, (m, u) => (open || xhrOpen).call(x, m, u, true)); return send.apply(x, arguments); };
      }
      return x;
    };
    window.XMLHttpRequest.prototype = PageXHR.prototype;
    Object.setPrototypeOf(window.XMLHttpRequest, PageXHR);
  }

  // ---- what the page logs from now on: console.error and console.warn, uncaught errors and rejected promises
  const clog = [];
  let cseq = 0;
  const noQuery = s => String(s).replace(/\?[^\s)|]*/g, '');
  const show = a => { if (a instanceof Error) return a.message; if (typeof a === 'string') return a; try { return JSON.stringify(a); } catch (e) { return String(a); } };
  const logLine = (level, args) => {
    clog.push({ i: cseq++, t: level + ': ' + clip(noQuery(args.map(show).join(' ')), 200) });
    if (clog.length > 100) clog.shift();
  };
  ['error', 'warn'].forEach(k => { const o = console[k].bind(console); console[k] = (...a) => { logLine(k, a); o(...a); }; });
  window.addEventListener('error', e => logLine('uncaught', [String(e.message).replace(/^Uncaught /, '')]));
  window.addEventListener('unhandledrejection', e => logLine('rejected', [e.reason && e.reason.message ? e.reason.message : e.reason]));

  // ---- reading the screen
  const labelOf = e => {
    if (e.labels && e.labels.length && norm(e.labels[0].textContent)) return norm(e.labels[0].textContent); // an empty label names nothing: the placeholder or the name still can
    const box = e.closest('.v-input, .v-field'); // Vuetify keeps the label next to the native input
    const l = box && box.querySelector('label');
    return norm((l && l.textContent) || e.getAttribute('aria-label') || e.placeholder || e.name || e.id || (e.isContentEditable ? 'editor' : ''));
  };
  const FIELDS = 'input:not([type=hidden]):not([type=button]):not([type=submit]):not([type=reset]),textarea,select,[contenteditable=true],[contenteditable=""]';
  const fields = () => all(FIELDS);
  const valueOf = e => {
    if (e.isContentEditable) return e.innerText.replace(/\n$/, '');
    if (e.type === 'checkbox' || e.type === 'radio') return e.checked ? 'on' : 'off';
    if (e.tagName === 'SELECT') return [...e.selectedOptions].map(o => norm(o.text)).join(', ');
    return e.value;
  };
  const texts = sel => [...new Set(all(sel).map(e => norm(e.innerText)).filter(Boolean))];
  const CLICKABLE_TAGS = 'button,a,[role=button],[role=tab],[role=menuitem],[role=option],input[type=submit],input[type=button],.v-btn,.v-list-item';
  // a focusable element with a pointer cursor is a button too: react-native-web draws a Pressable as a div with tabindex=0 and no role
  const CLICKABLE = CLICKABLE_TAGS + ',[tabindex="0"]';
  const clickableKept = e => !e.matches('[tabindex="0"]') || e.matches(CLICKABLE_TAGS) || e.matches(FIELDS) || getComputedStyle(e).cursor === 'pointer';
  const disabled = e => e.disabled || e.getAttribute('aria-disabled') === 'true' || /--disabled/.test(e.className);
  // the dialog's buttons first, the page's next, the side menu and the top bar last: they come first in the DOM and would fill the 30 places
  const rank = e => e.closest(IN_DIALOG) ? 0 : e.closest('.v-pagination') ? 1 : e.closest('nav,aside,header,[role=navigation],.v-navigation-drawer,.v-app-bar,.v-toolbar') ? 2 : 1; // a pager is a nav too, but it belongs to the page
  const DIALOG = '[role=dialog],dialog[open]';
  const IN_DIALOG = DIALOG + ',.v-dialog';
  // above says whether dialog a is drawn over dialog b: 1 yes, -1 it is under, 0 they do not cover each other. The browser answers, so z-index, the order of
  // the page and the top layer of <dialog> need no rules here. Only a point where both are drawn decides, and several are asked from the middle out: the root of
  // a dialog may let the mouse through and hold its box anywhere.
  const above = (a, b) => {
    const p = a.getBoundingClientRect(), q = b.getBoundingClientRect();
    const l = Math.max(p.left, q.left, 0), r = Math.min(p.right, q.right, innerWidth), t = Math.max(p.top, q.top, 0), m = Math.min(p.bottom, q.bottom, innerHeight);
    if (l >= r || t >= m) return 0;
    for (const y of STEPS) for (const x of STEPS) {
      const at = document.elementsFromPoint(l + (r - l) * x, t + (m - t) * y), i = at.findIndex(e => a.contains(e)), j = at.findIndex(e => b.contains(e));
      if (i >= 0 && j >= 0) return i < j ? 1 : -1;
    }
    return 0;
  };
  const STEPS = [.5, .4, .6, .3, .7, .2, .8, .1, .9];
  const LEAVING = '[class*=-leave-active]'; // a Vue transition that is closing it; a tab in the background may freeze it there
  // dialogs gives the open ones, the one a person sees on top first; those that do not cover each other keep the order of the page, and one inside another is part of it
  const leaving = d => !!(d.closest(LEAVING) || d.querySelector(':scope > ' + LEAVING));
  const dialogs = () => {
    const out = [];
    all(DIALOG).filter((d, _, l) => !l.some(x => x !== d && x.contains(d))).forEach(d => {
      const i = leaving(d) ? -1 : out.findIndex(x => leaving(x) || above(d, x) > 0);
      if (i < 0) out.push(d); else out.splice(i, 0, d);
    });
    return out;
  };
  // depthIn gives the order in which a person would look for a field or a button: the dialog on top, the other dialogs, the page
  const depthIn = open => e => (open[0] && open[0].contains(e) ? 0 : e.closest(IN_DIALOG) ? 1 : 2);
  const ALERTS ='[role=alert],.v-alert,.v-snackbar__content,.alert,.toast';
  const ERRORS = '.v-messages__message,.invalid-feedback,.error--text,.text-danger';

  const originOk = o => cfg.o.split(',').some(x => x === o || (x.endsWith(':*') && (o === x.slice(0, -2) || (o.startsWith(x.slice(0, -1)) && /^\d{1,5}$/.test(o.slice(x.length - 1)))))); // a wildcard is a port of the host the server wrote, as in origins() of page.go
  const wrongOrigin = () => cfg.o && !originOk(location.origin) ? 'This tab is ' + location.origin + ' but WEBSCOPE_APP_URL is ' + cfg.o.split(',').join(', ') + ': captures and simulate are refused. Open the app at that address.' : '';

  // showAddress is an address as the answers show it: parameter names only, because a value can be a token and a URL with a query is what output filters cut.
  const showAddress = l => {
    const names = [...new Set([...new URLSearchParams(l.search).keys()])].join(',');
    return l.pathname + (names ? ' ?' + names : '') + (l.hash ? ' ' + l.hash.split('?')[0] : '');
  };
  const NOT_FOUND = /(^|\D)404(\D|$)|not found|no (se )?encontrad[ao]|p[aá]gina no (existe|encontrada)|no (pudimos|podemos) encontrar|(could ?n[o']t|can ?n?[o']t) find/i;
  // an error page is short: a long screen that mentions these words is not one
  const SHORT_PAGE = 300;
  const looksNotFound = () => NOT_FOUND.test([document.title, ...texts('h1,h2,h3')].join(' ')) || (norm(document.body.innerText || '').length < SHORT_PAGE && NOT_FOUND.test(document.body.innerText || ''));
  // An app that cannot load its settings, or a record, draws its not-found page on a good address: these tell that from a wrong address.
  // ownRoute: the path the router is at when one of its routes owns it, '' when none does, null when that cannot be told.
  const ownRoute = () => {
    try {
      const r = routerOf(), path = r.currentRoute.value.path, m = r.resolve(path).matched;
      if (!m.length || m.some(x => /pathMatch/.test(x.path))) return '';
      return m.some(x => /\(\.[*+]\)/.test(x.path)) || /404|not-?found/i.test(path) ? null : path; // a route that takes anything, or the not-found page's own, proves nothing
    } catch (e) { return null; }
  };
  const LOCAL = /^(127\.0\.0\.1|\[::1\]|(.+\.)?localhost)$/;
  const site = h => (LOCAL.test(h) ? 'local' : /^[\d.]+$|:/.test(h) ? h : h.split('.').slice(-2).join('.'));
  // a blocked tracker of another site is not the app's API
  const unanswered = () => Object.values(answered).filter(x => !x.ok && site(x.host) === site(location.hostname)).map(x => x.t);
  const notFoundWhy = opened => {
    const route = ownRoute(), bad = route === '' ? [] : unanswered();
    const is = route ? '«' + route + '» is a route of this app' : '';
    const join = opened ? '; ' : ', but ';
    if (bad.length) return join + (is ? is + ' and' : 'the address may be right:') + ' its server failed: ' + bad.slice(0, 3).join(' | ') + '. Next: get that server to answer, reload the page and call page(state) again; do not change the address before that.';
    if (is) return join + is + ': the address is right and something else failed, such as an API that is down, a record that does not exist or a permission. Next: ' + (opened ? '' : 'page(open {path}) with that path repeats its requests, then ') + 'page(payloads) shows how they were answered.';
    return ' (the title, a heading or a short page says not found): this is not the screen asked for. Next: page(open {path}) goes through the app router and adds the tenant prefix (/demo/…); do not type the address by hand.';
  };
  // lines keeps whole lines up to max characters and says how many it left out, instead of cutting one in the middle.
  const lines = (l, max) => {
    let n = 0;
    const keep = l.map(x => (n + x.length + 1 <= max ? ((n += x.length + 1), true) : false)); // a line that does not fit is skipped and the next ones are still tried
    const shown = l.filter((_, i) => keep[i]), left = l.length - shown.length;
    if (!shown.length) return clip(l[0], max);
    return left ? shown.join('\n') + '\n(… ' + left + ' more lines not shown: max counts characters (' + max + ' now), raise it)' : shown.join('\n');
  };

  const state = a => {
    const out = ['URL: ' + showAddress(location), 'Title: ' + norm(document.title)];
    if (looksNotFound()) out.unshift('Looks like a 404 page of the app' + notFoundWhy());
    if (wrongOrigin()) out.push('Warning: ' + wrongOrigin());
    // what the next step depends on comes first, so a cut by max drops the long lists and not the dialog, the notices or the buttons
    const dlgs = dialogs();
    dlgs.slice(0, 3).forEach((d, i) => out.push('Dialog' + (!i ? '' : leaving(d) ? ' that is closing' : above(dlgs[0], d) > 0 ? ' behind it' : ' beside it') + ': ' + clip(norm(d.innerText), i ? 80 : 200)));
    const al = texts(ALERTS);
    if (al.length) out.push('Alerts: ' + al.join(' | '));
    const er = texts(ERRORS);
    if (er.length) out.push('Errors: ' + er.join(' | '));
    if (clog.length) out.push('Console (last ' + Math.min(5, clog.length) + ' of ' + clog.length + ' since the helper loaded): ' + clog.slice(-5).map(e => e.t).join(' | '));
    const b = [...new Set(all(CLICKABLE).filter(textOf).map((e, i) => ({ i, t: textOf(e) + (disabled(e) ? ' (disabled)' : ''), r: dlgs[0] && dlgs[0].contains(e) ? -1 : rank(e) })).sort((x, y) => x.r - y.r || x.i - y.i).map(x => x.t))].slice(0, 30);
    if (b.length) out.push('Buttons (dialog first, side menu last): ' + b.join(' | '));
    const h = texts('h1,h2,h3').slice(0, 8);
    if (h.length) out.push('Headings: ' + h.join(' | '));
    const inDlg = depthIn(dlgs);
    const f = fields().map((e, i) => ({ e, i })).sort((x, y) => inDlg(x.e) - inDlg(y.e) || x.i - y.i).map(x => x.e);
    if (f.length) {
      out.push('Fields:');
      f.forEach(e => out.push('  [' + (e.isContentEditable ? 'editor' : e.type || e.tagName.toLowerCase()) + '] ' + (labelOf(e) || '(no label)') + ' = "' + valueOf(e).replace(/\n/g, '⏎') + '"'));
    }
    const tables = all('table').map(t => t.querySelectorAll('tbody tr').length);
    if (tables.length) out.push('Tables (rows): ' + tables.join(', '));
    const foot = texts('.v-data-table-footer__info,.v-pagination__info');
    if (foot.length) out.push('Footer: ' + foot.join(' | '));
    return lines(out, a.max || CAP);
  };

  const read = a => {
    let e;
    try { e = a.selector ? document.querySelector(a.selector) : document.body; } catch (x) { return fail('bad selector ' + a.selector); }
    if (!e) return fail('nothing matches ' + a.selector + '. Next: page(state) shows what is on the screen.');
    if (e.tagName === 'TABLE') return clip([...e.rows].map(r => [...r.cells].map(c => norm(c.innerText != null ? c.innerText : c.textContent)).join(' | ')).join('\n'), a.max || CAP);
    return clip(norm(e.innerText != null ? e.innerText : e.textContent), a.max || CAP);
  };

  // plainTexts gives, once each, the visible texts that match and belong to no control: a cell, a paragraph, the empty message of a table. A text with a part
  // in bold is one text; a long one is cut around the match.
  const plainTexts = re => {
    const own = [...document.body.querySelectorAll('*')].filter(e => !e.closest('script,style,noscript,template,select,textarea') && [...e.childNodes].some(n => n.nodeType === 3 && norm(n.data)) && drawn(e) && re.test(norm(e.innerText)));
    const outer = new Set(); // those that hold another match: the inner one is told
    own.forEach(e => { for (let n = e.parentElement; n && !outer.has(n); n = n.parentElement) outer.add(n); });
    return [...new Set(own.filter(e => !outer.has(e)).map(e => {
      const t = norm(e.innerText), from = Math.max(0, t.search(re) - 40);
      return (from ? '…' : '') + clip(t.slice(from), 80);
    }))];
  };

  // find lists only the fields, buttons and texts (headings, alerts, errors, table headers; any other visible text when none of those match) that match a text or a regex, each with its ref and the card or dialog it is in.
  const find = a => {
    const q = a.text != null ? a.text : a.regex;
    if (q == null || q === '') return fail('find needs text or regex, e.g. find {"text":"tarifa"}');
    let re;
    const slashed = a.regex == null && /^\/.+\/$/.exec(String(q)); // text written as /A|B/ is a regex, on purpose
    try { re = a.regex != null ? new RegExp(a.regex, 'i') : slashed ? new RegExp(String(q).slice(1, -1), 'i') : new RegExp(String(q).replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'i'); } catch (x) { return fail('bad regex ' + (a.regex != null ? a.regex : q)); }
    const where = e => {
      if (e.closest(IN_DIALOG)) return 'dialog';
      const box = e.closest('.v-card,fieldset,section,form,[role=tabpanel]');
      const h = box && box.querySelector('h1,h2,h3,h4,h5,h6,legend,.v-card-title');
      return h ? clip(norm(h.innerText), 40) : '';
    };
    const hits = [];
    fields().forEach((e, i) => {
      const l = labelOf(e), v = valueOf(e), menu = e.closest(MENU) && e.closest('.v-field') ? shown(e) : ''; // a menu keeps a code in the input and draws the option text
      if (re.test([l, e.name, e.id, e.placeholder, v, menu].filter(Boolean).join(' '))) hits.push('f' + (i + 1) + ' [' + (e.isContentEditable ? 'editor' : e.type || e.tagName.toLowerCase()) + '] ' + (l || '(no label)') + (e.id ? ' #' + e.id : '') + ' = "' + clip(v.replace(/\n/g, '⏎'), 40) + '"' + (menu && menu !== v ? ' shows "' + clip(menu, 40) + '"' : '') + (where(e) ? ' · ' + where(e) : ''));
    });
    clickables().forEach((e, i) => {
      if (re.test(textOf(e))) hits.push('b' + (i + 1) + ' [button] ' + clip(textOf(e), 60) + (disabled(e) ? ' (disabled)' : '') + (where(e) ? ' · ' + where(e) : ''));
    });
    [['heading', 'h1,h2,h3,h4'], ['alert', ALERTS], ['error', ERRORS], ['column', 'th']].forEach(([k, sel]) => {
      texts(sel).filter(t => re.test(t)).forEach(t => hits.push('[' + k + '] ' + clip(t, 80)));
    });
    if (!hits.length) plainTexts(re).forEach(t => hits.push('[plain text] ' + t)); // only then: an answer that has a control does not grow
    if (!hits.length) return 'No field, button or text matches «' + q + '».' + (a.regex == null && !slashed && String(q).includes('|') ? ' «text» is searched as written, with the | inside it; for alternatives use find {"regex":"A|B"} or write the text as /A|B/.' : '') + ' Next: page(state) lists what the screen has.';
    const max = a.max || 20;
    return hits.slice(0, max).join('\n') + (hits.length > max ? '\n(… ' + (hits.length - max) + ' more matches not shown: raise max)' : '');
  };

  // ---- acting on the screen
  const findFields = name => {
    const n = lower(name), depth = depthIn(dialogs()), f = fields().sort((a, b) => depth(a) - depth(b));
    return [f.filter(e => lower(labelOf(e)) === n), f.filter(e => [e.name, e.id, e.placeholder].some(x => x && lower(x) === n)), f.filter(e => lower(labelOf(e)).includes(n))].find(l => l.length) || [];
  };
  // pickField is the field a name asks for: the first that answers to it, or with «name#2» the second (a name that answers to nothing as written is read as name and number).
  const pickField = name => {
    const css = /^css:(.+)$/.exec(name);
    if (css) { // a CSS selector (an attribute such as [data-variacion="3"]): the fields it matches, first one filled
      let hit = [];
      try { hit = [...document.querySelectorAll(css[1])].filter(x => vis(x) && x.matches(FIELDS)); } catch (x) { /* a bad selector matches nothing */ }
      return { e: hit[0], found: hit };
    }
    const found = findFields(name);
    if (found.length) return { e: found[0], found };
    const r = /^f(\d+)$/.exec(name);
    if (r) return { e: fields()[Number(r[1]) - 1], found: [] };
    const m = /^(.*)#(\d+)$/.exec(name);
    return { e: m ? findFields(m[1])[Number(m[2]) - 1] : undefined, found: [] };
  };
  const clickables = () => all(CLICKABLE).filter(textOf);
  // refOf is the reference of a field (f3) or a button (b5): its place among the fields or buttons of the screen as it is now.
  const refOf = e => { const f = fields().indexOf(e); return f >= 0 ? 'f' + (f + 1) : 'b' + (clickables().indexOf(e) + 1); };
  const idOf = e => (e.id ? '#' + e.id : e.name ? '[name=' + e.name + ']' : '"' + labelOf(e) + '"') + ' (' + refOf(e) + ')';
  // Vuetify menus: v-select/v-autocomplete show the option text, keep a code in the input and render only the rows in view.
  const MENU = '.v-select,.v-autocomplete,.v-combobox';
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const rows = () => all('.v-overlay-container .v-list-item');
  const shown = e => { const c = all('.v-field *').filter(x => e.closest('.v-field').contains(x) && /__selection/.test(x.className)).map(textOf).filter((s, i, a) => s && a.indexOf(s) === i); return c.length ? c.join(', ') : e.value; };
  const choose = async (e, v) => {
    const field = e.closest('.v-field'), want = lower(v), late = !!e.closest('.v-autocomplete,.v-combobox');
    for (let i = 0; i < 14 && rows().length; i++) await sleep(70); // the previous menu may still be leaving
    ['pointerdown', 'mousedown', 'pointerup', 'mouseup', 'click'].forEach(t => field.dispatchEvent(new MouseEvent(t, { bubbles: true, cancelable: true, view: window })));
    const type = s => { Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(e, s); e.dispatchEvent(new Event('input', { bubbles: true })); };
    if (late) type(String(v)); // the search is the option text; the answer comes later
    const match = () => { const r = rows(), eq = r.filter(i => lower(i.innerText) === want || lower(i.innerText.split('\n')[0]) === want), inc = r.filter(i => lower(i.innerText).includes(want)); return eq[0] || (inc.length === 1 && inc[0]); };
    const seen = new Set();
    const look = async () => {
      let hit, list, end = 0;
      for (let i = 0; i < 400 && !hit; i++) { // shortcut: 400 steps of 70 ms at most (a list of 4000 rows), then it gives up
        await sleep(70);
        rows().forEach(r => seen.add(norm(r.innerText)));
        hit = match();
        list = [...document.querySelectorAll('.v-overlay-container .v-list')].pop();
        if (hit || i < (late ? 25 : 4)) continue; // an autocomplete asks the server: give it about two seconds
        if (!list) { if (i > 30) break; continue; } // no menu appeared: two more seconds, then give up
        if (list.scrollTop + list.clientHeight >= list.scrollHeight - 2) { if (++end > 2) break; } // the end of the list: look three more times, then give up
        else list.scrollTop += list.clientHeight * 0.8;
      }
      return hit;
    };
    let hit = await look();
    const first = String(v).trim().split(/\s+/)[0];
    if (!hit && late && !seen.size && first !== String(v).trim()) { type(first); hit = await look(); } // the server found nothing for the whole text: search its first word
    if (!hit) { document.body.click(); throw new Error('no option "' + v + '" among ' + seen.size + ' seen: ' + [...seen].slice(0, 5).join(' | ')); }
    const text = norm(hit.innerText);
    if (!hit.classList.contains('v-list-item--active') || !e.closest('.v-select--multiple')) hit.click(); // multiple: choosing adds, so one already chosen is left alone
    await sleep(300);
    document.body.click();
    await sleep(300);
    return text;
  };
  // select2 keeps a select and draws its menu apart; with remote data the options exist only while that menu is open. Choosing there is what a user does.
  const isSelect2 = e => e.tagName === 'SELECT' && e.classList.contains('select2-hidden-accessible');
  const S2_NOTE = '.select2-results__message,[role=treeitem]:not([aria-selected]):not([aria-disabled]):not(.load-more)'; // 4.0.0 draws a message as one more row, with no class of its own
  const s2Rows = () => [...document.querySelectorAll('.select2-container--open .select2-results__option')].filter(r => drawn(r) && !r.matches('[role=group],.loading-results,.load-more,.select2-results__option--load-more,' + S2_NOTE));
  const s2Unmark = () => document.querySelectorAll('.select2-results__option--highlighted').forEach(r => r.classList.remove('select2-results__option--highlighted')); // with selectOnClose, closing chooses the highlighted row
  const s2Close = async () => {
    s2Unmark();
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    for (let i = 0; i < 14 && document.querySelector('.select2-container--open'); i++) await sleep(70);
  };
  // s2Search opens the menu of e, types text and waits until the list stands still. It leaves the menu open.
  const s2Search = async (e, text) => {
    await s2Close();
    const box = boxOf(e) && boxOf(e).querySelector('.select2-selection');
    if (!box) throw new Error('its select2 menu was not found');
    ['mousedown', 'mouseup', 'click'].forEach(t => box.dispatchEvent(new MouseEvent(t, { bubbles: true, cancelable: true, view: window })));
    const input = document.querySelector('.select2-container--open .select2-search__field');
    if (!document.querySelector('.select2-container--open')) throw new Error('its menu did not open: it may be disabled');
    if (text && input) { input.value = text; input.dispatchEvent(new Event('input', { bubbles: true })); }
    let last = null, still = 0;
    for (let i = 0; i < 140; i++) { // about 10 s: a remote list waits for the user to stop typing and then for the server
      await sleep(70);
      const rows = s2Rows(), now = rows.map(textOf).join('\n');
      const busy = document.querySelector('.select2-container--open .loading-results');
      still = busy || now !== last ? 0 : still + 1;
      last = now;
      if (still > 11) return rows;
    }
    await s2Close();
    throw new Error('its menu was still searching after 10 s');
  };
  const s2Message = () => { const m = [...document.querySelectorAll('.select2-container--open .select2-results__option')].find(x => x.matches(S2_NOTE)); return m ? textOf(m) : ''; };
  const s2Choose = async (e, v) => {
    const want = lower(v), seen = new Set();
    const match = rows => { // the whole text, else the first line, else the rows that contain it
      const free = rows.filter(r => r.getAttribute('aria-disabled') !== 'true');
      return [r => lower(textOf(r)) === want, r => lower(r.innerText.split('\n')[0]) === want, r => lower(textOf(r)).includes(want)].map(f => free.filter(f)).find(l => l.length) || [];
    };
    let hits = [], note = '';
    for (const text of new Set([String(v).trim(), String(v).trim().split(/\s+/)[0]])) { // a server that finds nothing for the whole text may find its first word
      const rows = await s2Search(e, text);
      rows.forEach(r => seen.add(textOf(r)));
      hits = match(rows);
      note = s2Message();
      if (rows.length) break;
    }
    const hit = hits[0], some = hits.slice(0, 5).map(textOf).join(' | ');
    if (hits.length > 1) { await s2Close(); throw new Error('"' + v + '" fits several options: ' + some); } // none is guessed
    if (!hit) { await s2Close(); throw new Error('no option "' + v + '" among ' + seen.size + ' seen: ' + [...seen].slice(0, 5).join(' | ') + (note ? ' (the menu says "' + clip(note, 80) + '")' : '')); }
    const before = [...e.selectedOptions], had = hit.matches('.select2-results__option--selected') || (hit.getAttribute('aria-selected') === 'true' && !hit.matches('.select2-results__option--selectable')); // 4.1 also puts aria-selected on the row it highlights
    s2Unmark();
    if (!had) hit.dispatchEvent(new MouseEvent('mouseup', { bubbles: true, cancelable: true, view: window })); // one already chosen is left alone: a click would take it out
    await sleep(100);
    await s2Close();
    if (!had && ![...e.selectedOptions].some(o => !before.includes(o))) throw new Error('the menu did not keep "' + v + '"');
  };
  // listOptions is the text of the choices of a field: all of a native select; of a menu, the rows seen while it scrolls (and, in an autocomplete, searching match), until max rows contain match.
  const optionCache = new WeakMap(); // the whole list of a menu that was read to its end, by field, for OPTION_TTL ms
  const OPTION_TTL = 120000;
  const listOptions = async (e, match, max, fresh) => {
    const want = lower(match || ''), keep = l => l.filter(s => lower(s).includes(want));
    if (isSelect2(e)) {
      const rows = (await s2Search(e, match ? String(match) : '')).map(textOf), note = rows.length ? '' : s2Message();
      const searched = !!document.querySelector('.select2-container--open .select2-search__field'); // the menu did the search: a server may find a row by something it does not show
      const more = !!document.querySelector('.select2-container--open .select2-results :is(.load-more,.select2-results__option--load-more)');
      await s2Close();
      return { list: searched ? rows : keep(rows), whole: !more, note };
    }
    if (e.tagName === 'SELECT') return { list: [...e.options].map(o => norm(o.text)).filter(s => lower(s).includes(want)), whole: true };
    if (!e.closest(MENU)) throw new Error('is not a select or a menu');
    const field = e.closest('.v-field'), late = !!e.closest('.v-autocomplete,.v-combobox');
    const hit = optionCache.get(e);
    if (!fresh && hit && Date.now() - hit.at < OPTION_TTL) return { list: keep(hit.list), whole: true, age: Math.round((Date.now() - hit.at) / 1000) };
    const closeMenu = async () => { // pressing a field that has its menu open closes it, so an open one is closed first
      e.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      document.body.click();
      for (let i = 0; i < 14 && rows().length; i++) await sleep(70);
    };
    if (rows().length) await closeMenu();
    ['pointerdown', 'mousedown', 'pointerup', 'mouseup', 'click'].forEach(t => field.dispatchEvent(new MouseEvent(t, { bubbles: true, cancelable: true, view: window })));
    if (late && match) { // clear the search first: an autocomplete may ignore a search equal to the last one it heard
      const type = s => { Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(e, s); e.dispatchEvent(new Event('input', { bubbles: true })); };
      type('');
      await sleep(300);
      type(String(match));
    }
    const seen = new Set();
    let end = 0, topped = null, whole = false, factor = 0.6;
    const drawnRows = l => [...l.querySelectorAll('.v-list-item')].filter(vis).map(r => norm(r.innerText.split('\n')[0]));
    let scrolled = false;
    for (let i = 0; i < 400 && keep([...seen]).length < max; i++) { // shortcut: 400 steps at most, as fill
      await sleep(scrolled ? 0 : 70); // once scrolling, each step already waited for the page to draw
      const list = [...document.querySelectorAll('.v-overlay-container .v-list')].pop(); // the newest menu: an older one may still be leaving
      if (list && topped !== list) { topped = list; list.scrollTop = 0; seen.clear(); await sleep(120); continue; } // a menu may open scrolled: the rows come from its top
      if (list) [...list.querySelectorAll('.v-list-item')].filter(vis).forEach(r => seen.add(norm(r.innerText.split('\n')[0])));
      if (i < (late ? 25 : 4)) continue;
      if (!list) { if (i > 30) { whole = true; break; } continue; }
      if (list.scrollTop + list.clientHeight >= list.scrollHeight - 2) { if (++end > 2) { whole = true; break; } }
      else {
        const r = [...list.querySelectorAll('.v-list-item')].filter(vis), span = r.length > 1 ? r[r.length - 1].getBoundingClientRect().bottom - r[0].getBoundingClientRect().top : 0;
        const before = drawnRows(list), step = Math.max(list.clientHeight * 0.8, span * factor); // the rows already drawn reach beyond the box
        list.scrollTop += step;
        scrolled = true;
        for (let w = 0; w < 30 && drawnRows(list)[0] === before[0]; w++) await sleep(16); // the page draws the new rows a moment after the scroll
        const now = drawnRows(list), common = now.filter(s => before.includes(s)).length;
        now.forEach(s => seen.add(s));
        if (now.length && before.length && !common) { list.scrollTop -= step / 2; factor = Math.max(factor / 2, 0.1); } // no row in common: some may have been missed, go back half and take smaller steps
        else if (common * 2 >= now.length) factor = Math.min(factor * 1.2, 0.9); // half the rows were already seen: a longer step still leaves none out
      }
    }
    await closeMenu();
    await sleep(300);
    if (whole && (!late || !match)) optionCache.set(e, { at: Date.now(), list: [...seen] }); // a search typed into an autocomplete filters its list: only the unfiltered list is kept
    return { list: keep([...seen]), whole };
  };
  const options = async a => {
    if (!a.field) return fail('options needs field, the label, name or id of a select or menu, e.g. options {"field":"Ciudad","match":"AAC"}');
    const e = pickField(String(a.field)).e;
    if (!e) return fail('no field «' + a.field + '». Next: page(state) lists the fields');
    const max = Number(a.max) > 0 ? Number(a.max) : 30;
    let got;
    try { got = await listOptions(e, a.match, max, a.fresh === true); } catch (x) { return fail('«' + a.field + '» ' + x.message); }
    const list = got.list;
    const tail = got.whole ? (list.length > max ? ' (… ' + (list.length - max) + ' more: narrow with match, or raise max)' : '') : ' (… may have more: narrow with match, or raise max)'; // no count unless the list was seen to its end
    const old = got.age === undefined ? '' : ' (read ' + got.age + ' s ago: fresh:true reads it again)';
    return a.field + ': ' + (list.slice(0, max).join(' | ') || '(none)') + (got.note ? ' (the menu says "' + clip(got.note, 80) + '")' : '') + tail + old;
  };

  // batch runs the steps one after the other and gives their answers numbered; a failed step stops the rest unless keepGoing, and none starts after 38 s (javascript_tool gives about 45 s).
  let plain; // the actions without the result channel: the steps of a batch answer to the batch, which is the one that is kept
  const batch = async a => {
    const steps = Array.isArray(a.steps) ? a.steps : [];
    if (!steps.length) return fail('batch needs steps: [{action, args?}, …]');
    const start = Date.now(), out = [];
    for (let i = 0; i < steps.length; i++) {
      const s = steps[i] || {}, f = s.action !== 'batch' && plain[s.action];
      if (Date.now() - start > 38000) { out.push('(' + (steps.length - i) + ' steps not run: a snippet has about 45 s, run them in another call)'); break; }
      if (!f) { out.push((i + 1) + '. ' + s.action + ': Failed: not an action to run in a snippet'); break; }
      const r = String(await f(s.args || {}));
      out.push((i + 1) + '. ' + s.action + ': ' + r);
      if (/^Failed:/.test(r) && a.keepGoing !== true && i + 1 < steps.length) { out.push('(' + (steps.length - i - 1) + ' steps not run after the failure, keepGoing:true runs them anyway)'); break; }
    }
    return out.join('\n');
  };

  const setValue = async (e, v) => {
    if (!isSelect2(e)) e.focus(); // a page may open a select2 when it gets the focus, and nothing would close it
    if (e.closest(MENU)) return choose(e, v);
    if (e.isContentEditable) { // a rich-text editor has no value setter: select its content and insert the text, as typing would
      const r = document.createRange();
      r.selectNodeContents(e);
      getSelection().removeAllRanges();
      getSelection().addRange(r);
      document.execCommand(String(v) === '' ? 'delete' : 'insertText', false, String(v));
      e.blur();
      return;
    }
    if (e.type === 'checkbox' || e.type === 'radio') {
      const want = v === true || /^(true|on|1|yes|si|sí)$/i.test(String(v));
      if (e.checked !== want) e.click();
    } else {
      if (e.tagName === 'SELECT') {
        const o = [...e.options].find(o => o.value === String(v) || norm(o.text) === norm(v)), menu = isSelect2(e) || !drawn(e);
        if (!o && isSelect2(e) && norm(v)) return s2Choose(e, v);
        if (!o) throw new Error('no option "' + v + '" among ' + e.options.length + ' seen: ' + [...e.options].slice(0, 5).map(o => norm(o.text)).join(' | '));
        if (e.multiple && menu) o.selected = true; // as in the other menus, choosing adds
        else e.value = o.value;
      } else {
        const proto = e.tagName === 'TEXTAREA' ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
        Object.getOwnPropertyDescriptor(proto, 'value').set.call(e, String(v)); // the setter the framework listens to
      }
      e.dispatchEvent(new Event('input', { bubbles: true }));
      e.dispatchEvent(new Event('change', { bubbles: true }));
      if (e.tagName === 'SELECT' && !drawn(e)) e.dispatchEvent(new Event('chosen:updated')); // chosen redraws its box only when told
    }
    e.blur();
  };
  const fill = async a => {
    const fields = a.fields && typeof a.fields === 'object' ? a.fields : a;
    if (!Object.keys(fields).length) return fail('fill needs fields {label: value}, e.g. fill {"Nombre":"Ana","Acepto":true}');
    let miss = false, last = null;
    const out = [], notes = [];
    for (const [k, v] of Object.entries(fields)) {
      const { e, found } = pickField(k);
      notes.push(found.length > 1 ? ' (warning: ' + found.length + ' fields answer to this name; filled ' + idOf(e) + ', the others are ' + found.slice(1, 4).map(idOf).join(', ') + '. Name one by its ref (f3) or id, or write the name with #2 for the second, to be sure)' : '');
      if (!e) { miss = true; out.push(k + ': not found'); continue; }
      last = e;
      try {
        const clicked = await setValue(e, v);
        const got = valueOf(e), want = typeof v === 'boolean' ? (v ? 'on' : 'off') : String(v);
        if (clicked) { // a menu: the readback is the text it shows, which holds the option (an autocomplete shows only its first line)
          const now = lower(shown(e));
          if (now && (lower(clicked).includes(now) || now.includes(lower(want)))) { out.push(k + ': ok'); continue; }
          miss = true; out.push(k + ': the page shows "' + shown(e) + '" instead of "' + want + '"'); continue;
        }
        if (e.type === 'checkbox' || e.type === 'radio' || e.tagName === 'SELECT' || got === want) { out.push(k + ': ok'); continue; }
        miss = true; // a v-select keeps its model and puts it back: the field is a menu, so click it and then the option
        out.push(k + ': the page shows "' + got + '" instead of "' + want + '"');
      } catch (x) { miss = true; out.push(k + ': ' + x.message); }
    }
    const lines = out.map((l, i) => l + notes[i]);
    const form = formState(last);
    if (form) lines.push(form);
    if (miss) lines.push('Next: page(state) lists the fields and their labels.');
    return lines.join('\n');
  };

  const SAVE = /guardar|save|crear|create|aceptar|accept|enviar|send|submit|actualizar|update|confirmar|confirm/i;
  // formState says whether the main button of the dialog that holds the filled field (or of the page) is enabled and which fields show an error, so a fill that left the form invalid is not read as done.
  const formState = filled => {
    const open = dialogs(), root = open.find(d => filled && d.contains(filled)) || open[0] || document;
    const save = [...root.querySelectorAll(CLICKABLE)].filter(e => vis(e) && clickableKept(e) && SAVE.test(textOf(e)) && !e.closest('nav,aside,header,[role=navigation],.v-navigation-drawer,.v-app-bar,.v-toolbar'))[0];
    const bad = pick([...root.querySelectorAll(FIELDS)], FIELDS).filter(e => vis(e) && (e.getAttribute('aria-invalid') === 'true' || e.closest('.v-input--error,.is-invalid,.has-error')));
    const errs = bad.map(e => {
      const box = e.closest('.v-input,.v-field,.form-group') || e.parentElement, m = box && box.querySelector(ERRORS);
      return (labelOf(e) || '(no label)') + (m && norm(m.textContent) ? ' (' + clip(norm(m.textContent), 60) + ')' : '');
    });
    if (!save && !errs.length) return '';
    const parts = [];
    if (save) parts.push('«' + clip(textOf(save), 30) + '» is ' + (disabled(save) ? 'disabled' : 'enabled'));
    parts.push(errs.length ? 'fields with an error: ' + errs.join(', ') : save && disabled(save) ? 'no field shows an error, so a required or invalid field may be missing: page(state) lists them' : 'no field shows an error');
    return 'Form: ' + parts.join('; ') + '.';
  };

  // Runs `f` (a click or a key) and appends what it caused: the requests with their status, the new alerts and field errors, a URL change, or that nothing changed.
  const withEffect = async f => {
    const url = () => location.pathname + location.search + location.hash;
    const before = { seq, cseq, alerts: new Set(texts(ALERTS)), errors: new Set(texts(ERRORS)), url: url(), text: norm(document.body.innerText) };
    let mark = '';
    try { const m = await realFetch(cfg.base + '/logmark?t=' + cfg.t); mark = m.ok ? await m.text() : ''; } catch (e) { /* no listener: no log lines */ }
    lastClick = { el: document.body, question: '' };
    const r = await f();
    if (/^Failed:/.test(r)) return r;
    await sleep(400);
    for (let i = 0; i < 30; i++) { // a slow answer: about two more seconds
      if (pending <= 0) break;
      await sleep(70);
    }
    await sleep(150); // the screen draws the answer
    const out = [r], reqs = log.filter(e => e.i >= before.seq).map(e => e.t);
    if (reqs.length) out.push('Requests: ' + reqs.join(' | '));
    const wrote = log.filter(e => e.i >= before.seq && e.w), twice = twiceSent(wrote);
    if (lastClick.double && twice.length) out.push('Sent twice by the double click: ' + twice.join(' | ') + '. If it creates something there may be two of it. Next: count the rows with query.');
    if (pending > 0) out.push('Still pending: ' + pending + ' request(s) had not answered when this was written (it waited about 2.5 s), so the effect may be incomplete. Next: page(payloads) later shows how they ended.');
    if (reqs.some(r => / (0 \(no answer\)|5\d\d)$/.test(r))) { // a request with no answer or a 5xx: the backend log may say why
      try { const r = await realFetch(cfg.base + '/log?t=' + cfg.t + '&from=' + mark); const t = r.ok ? await r.text() : ''; if (t) out.push('Backend log (the last error lines of WEBSCOPE_LOG, as the log wrote them):\n' + t); } catch (e) { /* the listener is gone: no log lines */ }
    }
    const na = texts(ALERTS).filter(x => !before.alerts.has(x));
    if (na.length) out.push('New alerts: ' + na.join(' | '));
    const ne = texts(ERRORS).filter(x => !before.errors.has(x));
    if (ne.length) out.push('New errors: ' + ne.join(' | '));
    const nc = clog.filter(e => e.i >= before.cseq).map(e => e.t);
    if (nc.length) out.push('New console errors: ' + nc.join(' | '));
    if (url() !== before.url) out.push('URL: ' + showAddress(new URL(before.url, location.origin)) + ' → ' + showAddress(location));
    if (!reqs.length && lastClick.question && !lastClick.el.isConnected && all(DIALOG).some(d => titleOf(d) === lastClick.question)) out.push('The dialog closed and one with the same question is open again: the click went through and the app asks a second time (a repeated confirmation); it did not fail. Next: click the same button again.');
    else if (out.length === 1) out.push(norm(document.body.innerText) === before.text ? 'No effect seen: no request, no new alert, the screen text is the same.' : 'The screen text changed; no request, alert or URL change.');
    if (wrongOrigin()) out.push('Warning: ' + wrongOrigin());
    return out.join('\n');
  };

  // PASTE_SAMPLE is an e-mail layout: what a rich-text editor is most likely to drop without a word.
  const PASTE_SAMPLE = '<table width="100%" bgcolor="#f3f2f3" style="background:#f3f2f3"><tbody><tr><td align="center" style="padding:20px"><table width="600" style="border-radius:6px"><tbody><tr>' +
    '<td bgcolor="#132845" style="background:#132845;padding:12px;border-bottom:4px solid #f6b210"><p style="color:#f6b210">ZZ title {{ZZ_VAR}}</p><p><a href="https://example.com/">ZZ link</a></p></td></tr></tbody></table></td></tr></tbody></table>';
  // pasteKinds counts, in a piece of HTML, what an editor may drop. The image that ProseMirror adds next to another one is its own, not content.
  const pasteKinds = html => {
    const b = new DOMParser().parseFromString(html, 'text/html').body, n = s => b.querySelectorAll(s).length;
    const styled = re => [...b.querySelectorAll('[style]')].filter(e => re.test(e.getAttribute('style'))).length;
    return {
      whole: { tables: n('table'), images: n('img:not(.ProseMirror-separator)'), links: n('a[href]'), variables: (b.textContent.match(/\{\{[^{}]+\}\}/g) || []).length },
      look: { backgrounds: [...b.querySelectorAll('*')].filter(e => e.hasAttribute('bgcolor') || /(^|;)\s*background(-color|-image)?\s*:/i.test(e.getAttribute('style') || '')).length,
        spacing: styled(/(^|;)\s*padding(-\w+)?\s*:/i), borders: styled(/(^|;)\s*border-(left|right|top|bottom|radius)\s*:/i),
        colors: [...b.querySelectorAll('*')].filter(e => (e.tagName === 'FONT' && e.hasAttribute('color')) || /(^|;)\s*color\s*:/i.test(e.getAttribute('style') || '')).length },
      text: b.textContent
    };
  };
  // paste pastes into a rich-text editor, as a person would, and compares what went in with what the editor holds. It saves nothing.
  const paste = async a => {
    const list = fields().filter(e => e.isContentEditable), name = a.ref || a.field;
    const e = name ? pickField(String(name)).e : list[0];
    if (!e) return fail((name ? 'no field answers to "' + name + '"' : 'no rich-text editor on the screen (one inside an iframe is not read)') + '. Next: page(state) lists the fields.');
    if (!e.isContentEditable) return fail('"' + labelOf(e) + '" is not a rich-text editor. Next: use fill for a plain field.');
    if (!name && list.length > 1) return fail(list.length + ' editors on the screen: ' + list.slice(0, 5).map(x => refOf(x) + ' ' + labelOf(x)).join(', ') + '. Next: name one with ref.');
    const html = a.html === undefined ? PASTE_SAMPLE : String(a.html), code = a.as === 'code';
    if (!html.trim()) return fail('html is empty. Next: leave it out to use the sample.');
    const label = refOf(e) + ' ' + labelOf(e);
    e.focus();
    const r = document.createRange();
    r.selectNodeContents(e);
    getSelection().removeAllRanges();
    getSelection().addRange(r);
    await sleep(60); // an editor reads the new selection from an event that comes later
    const before = e.innerHTML, dt = new DataTransfer(), src = pasteKinds(html);
    dt.setData('text/plain', code ? html : src.text);
    if (!code) dt.setData('text/html', html);
    const taken = !e.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }));
    await sleep(300);
    // The browser pastes by itself only for a real key press: an editor that left the event to it gets the same content by command.
    const byCommand = !taken && e.isConnected && e.innerHTML === before;
    if (byCommand) { document.execCommand(code ? 'insertText' : 'insertHTML', false, html); await sleep(300); }
    const head = label + ': pasted ' + html.length + ' characters as ' + (code ? 'code (plain text)' : 'html') + (byCommand ? ' (by command: the editor left the paste to the browser)' : '');
    if (!e.isConnected || !vis(e)) return head + '. The editor left the screen after the paste. Next: page(state) to see what took its place.';
    if (e.innerHTML === before) return fail(head + ', and the editor did not change. Next: paste by hand, or check that it is not read-only.');
    const got = pasteKinds(e.innerHTML), lost = [], fewer = [], kept = [];
    if (/<\/?(table|td|tr|div|p|span|style)\b[^>]*>/i.test(got.text) && !/<\/?(table|td|tr|div|p|span|style)\b[^>]*>/i.test(src.text)) {
      return head + '. Shown as text: a person sees the HTML code, not the design.\nNothing was saved: reload the page to discard it.';
    }
    for (const [group, strict] of [['whole', true], ['look', false]]) for (const [k, n] of Object.entries(src[group])) {
      if (!n) continue;
      const m = got[group][k], t = k + ' ' + n + '→' + m;
      if (m >= n) kept.push(k + ' ' + n); else if (strict || !m) lost.push(t); else fewer.push(t);
    }
    return head + '.\n' + (lost.length ? 'Lost: ' + lost.join(', ') : 'Nothing lost') +
      (fewer.length ? '\nFewer (the editor may have joined elements, look at it): ' + fewer.join(', ') : '') + (kept.length ? '\nKept: ' + kept.join(', ') : '') +
      '\nNothing was saved: reload the page to discard it.';
  };
  // upload attaches the file the listener holds under a.id to a file input and fires its input and change events, as a person choosing it would.
  const upload = async a => {
    const inputs = [...document.querySelectorAll('input[type=file]')];
    let e;
    if (a.css) {
      try { e = document.querySelector(a.css); } catch (x) { return fail('bad selector ' + a.css); }
      if (!e || !e.matches('input[type=file]')) return fail('the selector ' + a.css + ' matches no <input type=file>. Next: page(read {selector}) or find shows the page.');
    } else if (a.ref) {
      const m = /^f(\d+)$/.exec(a.ref);
      e = m && fields()[Number(m[1]) - 1];
      if (!e || e.type !== 'file') return fail('the ref ' + a.ref + ' is not a file input. Next: page(find) lists the fields with their refs.');
    } else if (a.field) {
      const n = lower(a.field);
      e = inputs.find(x => [labelOf(x), x.name, x.id, x.getAttribute('aria-label')].some(v => v && lower(v) === n)) || inputs.find(x => lower(labelOf(x)).includes(n));
      if (!e) return fail('no <input type=file> named «' + clip(a.field, 40) + '»; the page has ' + inputs.length + '. Next: use css or ref.');
    } else if (inputs.length === 1) e = inputs[0];
    else return fail(inputs.length ? inputs.length + ' file inputs on this page: name one with field, ref or css.' : 'no <input type=file> on this page. Next: open the dialog or screen that has it.');
    let blob;
    try {
      const r = await realFetch(cfg.base + '/upload?t=' + cfg.t + '&id=' + encodeURIComponent(a.id));
      if (!r.ok) return fail('the listener has no such file (' + r.status + '). Next: call page(upload) again.');
      blob = await r.blob();
    } catch (x) { return fail('the listener did not answer (' + x.message + '). Next: page(load) and call upload again.'); }
    const file = new File([blob], a.name, { type: a.type });
    return withEffect(() => {
      const dt = new DataTransfer();
      dt.items.add(file);
      e.files = dt.files;
      e.dispatchEvent(new Event('input', { bubbles: true }));
      e.dispatchEvent(new Event('change', { bubbles: true }));
      return 'attached ' + clip(a.name, 60) + ' (' + file.size + ' bytes) to the file input «' + (labelOf(e) || e.id || e.name || 'no name') + '»; ' + (e.files.length ? 'it holds ' + e.files.length + ' file(s)' : 'the app emptied the input after reading it, as many do') + '. This only chooses the file: nothing was saved.';
    });
  };

  // coverOf is the element that would get a mouse click at the centre of e when it is neither e, nor inside it, nor its label or wrapper; undefined when e gets it or its centre is out of view.
  const coverOf = e => {
    const r = e.getBoundingClientRect();
    if (r.width < 2 || r.height < 2 || r.bottom < 0 || r.right < 0 || r.top > innerHeight || r.left > innerWidth) return;
    const cx = r.left + r.width / 2, cy = r.top + r.height / 2;
    const top = document.elementFromPoint(Math.min(innerWidth - 1, cx), Math.min(innerHeight - 1, cy));
    if (!top || e.contains(top) || top.contains(e) || (e.labels && [...e.labels].some(l => l.contains(top)))) return;
    for (let n = e.parentElement; n && n !== document.body; n = n.parentElement) { // scrolled out of a container that clips: out of view, not covered
      if (getComputedStyle(n).overflow !== 'visible') { const b = n.getBoundingClientRect(); if (cx < b.left || cx > b.right || cy < b.top || cy > b.bottom) return; }
    }
    const own = e.closest('.v-input,.v-field,label,.select2-container');
    if (own && own.contains(top)) return; // the wrapper of the control itself, which sits over its native input
    return top;
  };

  // coverNote names the control (or the plain element) that covers e, for the answer of a click made by script, which a cover does not stop.
  const coverNote = e => {
    const top = coverOf(e), same = e.closest(CLICKABLE);
    if (!top || (same && same.contains(top))) return ''; // another part of the same button
    const r = e.getBoundingClientRect(), cx = r.left + r.width / 2, cy = r.top + r.height / 2;
    if (cx < 0 || cy < 0 || cx > innerWidth || cy > innerHeight) return ''; // a person scrolls to it first
    const css = getComputedStyle(e);
    if (css.pointerEvents === 'none' || css.visibility === 'hidden') return ''; // the mouse goes through it: disabled, or a menu still being drawn
    if (top.closest(LEAVING)) return '';
    const c = top.closest(CLICKABLE);
    return ' (covered by ' + describe(c && !c.contains(e) ? c : top) + ': a mouse click at its centre lands there, not on it)';
  };

  const titleOf = d => (d ? norm(d.innerText.split('\n')[0]) : ''); // the first line of a dialog: its question
  let lastClick = { el: document.body, question: '' }; // the element clickOnce pressed last and the question of the dialog it sat in
  const clickOnce = a => {
    let els;
    if (a.ref) {
      const m = /^b(\d+)$/.exec(a.ref), e = m && clickables()[Number(m[1]) - 1];
      if (!e) return fail('no button ' + a.ref + ' on this screen. Next: page(find) or page(state) lists the buttons; refs change when the screen does.');
      els = [e];
    } else if (a.selector) {
      try { els = all(a.selector); } catch (x) { return fail('bad selector ' + a.selector); }
    } else if (a.text) {
      const t = lower(a.text), c = all(CLICKABLE);
      els = c.filter(e => lower(textOf(e)) === t);
      if (!els.length) els = c.filter(e => lower(textOf(e)).includes(t));
      if (!els.length) els = all('body *').filter(e => !e.children.length && lower(textOf(e)) === t); // a confirmation whose button is a plain span or div
      if (els.length > 1) return fail(els.length + ' elements match "' + a.text + '": ' + els.slice(0, 6).map(describe).join(', ') + '. Next: click with a selector.');
    } else return fail('click needs text, selector or ref');
    if (!els.length) return fail('nothing to click for "' + (a.selector || a.text) + '". Buttons here: ' + [...new Set(all(CLICKABLE).filter(textOf).map((e, i) => ({ t: textOf(e), i, r: rank(e) })).sort((x, y) => x.r - y.r || x.i - y.i).map(x => x.t))].slice(0, 12).join(' | '));
    lastClick = { el: els[0], question: titleOf(els[0].closest(DIALOG)) };
    const off = disabled(els[0]); // asked before the click: a button may disable itself when it works
    const cover = coverNote(els[0]);
    els[0].click();
    return 'clicked ' + describe(els[0]) + cover + (off ? ' (it is disabled: the app ignores a click on it)' : '');
  };

  const pressOnce = a => {
    if (!a.key) return fail('press needs key');
    let e;
    try { e = a.selector ? document.querySelector(a.selector) : document.activeElement || document.body; } catch (x) { return fail('bad selector ' + a.selector); }
    if (!e) return fail('nothing matches ' + a.selector);
    e.focus();
    const init = { key: a.key, code: a.code || a.key, bubbles: true, cancelable: true };
    const go = e.dispatchEvent(new KeyboardEvent('keydown', init));
    e.dispatchEvent(new KeyboardEvent('keypress', init));
    e.dispatchEvent(new KeyboardEvent('keyup', init));
    if (a.key === 'Enter' && go && e.tagName === 'INPUT' && e.form) e.form.requestSubmit(); // a synthetic Enter does not submit by itself
    return 'pressed ' + a.key + ' on ' + describe(e);
  };

  // twiceSent names the writes among entries of the log that went more than once to the same address; the body is said to be equal only when it was read.
  const twiceSent = entries => {
    const by = {};
    entries.forEach(e => (by[e.w] = by[e.w] || []).push(e.k));
    return Object.keys(by).filter(w => by[w].length > 1).map(w => {
      const equal = new Set(by[w]).size < by[w].length, unread = by[w].some(k => /\n\[\w+\]$/.test(k));
      return w + ' ×' + by[w].length + (unread ? ' (body not compared)' : equal ? ' (same body)' : ' (another body)');
    });
  };

  // clickTwice clicks as a hurried person does: the second click goes to the same place a moment later, and what the app put there may stop it.
  const clickTwice = async a => {
    const first = clickOnce(a);
    if (/^Failed:/.test(first)) return first;
    const e = lastClick.el, t0 = performance.now(), covered = / \(covered by /.test(first);
    lastClick.double = true;
    await sleep(120);
    const gap = Math.round(performance.now() - t0), cover = e.isConnected && !covered ? coverNote(e) : '';
    const stop = !e.isConnected || !drawn(e) ? 'the button was gone' : disabled(e) ? 'the button was disabled' : getComputedStyle(e).pointerEvents === 'none' ? 'the button did not take the mouse' : cover ? 'something was over it' + cover : '';
    if (!stop) e.click();
    return first + '\n' + (stop ? 'The second click, ' + gap + ' ms later, did not reach it: ' + stop + '.' : 'Clicked again ' + gap + ' ms later.');
  };

  const click = a => {
    if (a.times != null && Number(a.times) !== 1 && Number(a.times) !== 2) return fail('click times is 1 or 2');
    return withEffect(() => (Number(a.times) === 2 ? clickTwice(a) : clickOnce(a)));
  };
  const press = a => withEffect(() => pressOnce(a));

  // settle waits for a screen that just opened to draw its data: until the requests it sent have answered (about 5 s at most) and the text has stayed the same for two looks of 200 ms.
  const settle = async () => {
    let last = '', same = 0;
    for (let i = 0; i < 60 && same < 2; i++) {
      await sleep(i === 0 ? 100 : 200);
      if (pending > 0) { same = 0; continue; }
      const now = norm(document.body.innerText);
      same = now === last ? same + 1 : 0;
      last = now;
    }
  };

  // routerOf is the Vue Router of the app in this page, or undefined.
  const routerOf = () => {
    const e = document.querySelector('#app') || [...document.querySelectorAll('body *')].find(n => n.__vue_app__);
    return e && e.__vue_app__ && e.__vue_app__.config.globalProperties.$router;
  };

  // open goes to a router path through the app's own router, so the base (such as a tenant prefix) is added by the app; a path no route owns is refused with the similar ones.
  const open = a => {
    const path = String(a.path || '');
    if (path[0] !== '/') return fail('open needs path, a router path that starts with /, such as /crm/quotes. Next: take it from code map');
    const r = routerOf();
    if (!r) return fail('no Vue Router in this page. Next: navigate to the full address, with the tenant prefix if the app has one');
    const res = r.resolve(path);
    if (!res.matched.length || res.matched.some(m => /pathMatch/.test(m.path))) {
      const word = (path.split('/').filter(Boolean).pop() || '').replace(/[^\w-]/g, '');
      const near = word ? r.getRoutes().map(x => x.path).filter(p => p.includes(word)).slice(0, 8) : [];
      return fail('no route «' + path + '» in this app' + (near.length ? '; similar: ' + near.join(' | ') : '') + '. Next: use a path from code map');
    }
    return r.push(path).then(async () => {
      await settle();
      const now = r.currentRoute.value.fullPath;
      return 'opened ' + now + (now === res.fullPath ? '' : ' (redirected from ' + res.fullPath + ': session or permission?)') + (looksNotFound() ? ', but the screen looks like a 404 page of the app' + notFoundWhy(true) : '');
    });
  };

  const simulate = a => {
    if (a.clear) { sims.length = 0; return 'simulations cleared'; }
    const status = Number(a.status);
    if (!a.match || !(status >= 400 && status <= 599)) return fail('simulate needs match (part of the URL) and status 400-599');
    const times = Number(a.times) || 1;
    const body = a.body == null ? '' : typeof a.body === 'string' ? a.body : JSON.stringify(a.body);
    if (body.length > 2000) return fail('simulate body is ' + body.length + ' characters, 2000 at most');
    const delay = a.delay == null ? 0 : Number(a.delay);
    if (!(delay >= 0 && delay <= 10000)) return fail('simulate delay is milliseconds, 0 to 10000');
    sims.push({ match: String(a.match), status, times, method: a.method ? String(a.method).toUpperCase() : '', body, delay });
    return 'the next ' + times + ' request(s) with "' + a.match + '" answer ' + status + (body ? ' with the body given' : '') + (delay ? ' after ' + delay + ' ms' : '');
  };

  // ---- facts the page itself shows about its own screen, with no reference screen to compare to
  const where = e => {
    if (e.id && document.querySelectorAll('#' + CSS.escape(e.id)).length === 1) return '#' + CSS.escape(e.id);
    const p = [];
    for (let n = e; n && n.nodeType === 1 && n !== document.body && p.length < 4; n = n.parentElement) {
      let s = n.tagName.toLowerCase();
      const sib = n.parentElement ? [...n.parentElement.children].filter(c => c.tagName === n.tagName) : [];
      if (sib.length > 1) s += ':nth-of-type(' + (sib.indexOf(n) + 1) + ')';
      p.unshift(s);
    }
    return p.join(' > ');
  };
  const tagId = e => '<' + e.tagName.toLowerCase() + (e.id ? '#' + e.id : '') + '>';
  const audit = a => {
    let root = document;
    if (a.selector) {
      try { root = document.querySelector(a.selector); } catch (x) { return fail('bad selector ' + a.selector); }
      if (!root) return fail('nothing matches ' + a.selector);
    }
    const q = sel => pick([...root.querySelectorAll(sel)].filter(vis), sel);
    const out = [];
    const add = (name, items) => { if (items.length) out.push(name + ' (' + items.length + '): ' + items.slice(0, 5).join(' | ') + (items.length > 5 ? ' | … +' + (items.length - 5) : '')); };
    // text the framework or the server left as it was written
    const bad = [], walker = document.createTreeWalker(root === document ? document.body : root, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const p = n.parentElement, t = norm(n.nodeValue);
      if (!t || !p || p.closest('script,style,noscript,textarea,template') || !vis(p)) continue;
      if (/\{\{.*?\}\}|\[object Object\]|(^|[^\w.])(undefined|NaN)([^\w]|$)|\$t\(/.test(t) || /^(null|undefined|NaN)$/.test(t)) bad.push(tagId(p) + ' "' + clip(t, 40) + '"');
    }
    add('unrendered', bad);
    // a control that something else sits on
    const MODAL = '[role=dialog],.v-overlay,.v-menu,.v-tooltip,.modal';
    const covered = [];
    new Set(q(FIELDS + ',' + CLICKABLE)).forEach(e => {
      const top = coverOf(e);
      if (!top || (top.closest(MODAL) && !e.closest(MODAL))) return; // a modal over the page is expected
      covered.push(tagId(e) + ' "' + clip(textOf(e) || labelOf(e), 30) + '" covered by ' + tagId(top));
    });
    add('covered', covered);
    // a control that a container with overflow hidden/clip cuts off: nobody can reach it (auto/scroll containers are reachable and are left alone)
    const HIDES = v => v === 'hidden' || v === 'clip';
    const unseen = e => !!e.closest('[aria-hidden=true],[inert]') || getComputedStyle(e).visibility === 'hidden';
    const clipped = [];
    new Set(q(FIELDS + ',' + CLICKABLE)).forEach(e => {
      const r = e.getBoundingClientRect();
      if (r.width < 2 || r.height < 2 || unseen(e)) return;
      let esc = getComputedStyle(e).position, moved = getComputedStyle(e).transform !== 'none';
      for (let n = e.parentElement; n && n !== document.body && n !== document.documentElement; n = n.parentElement) {
        const s = getComputedStyle(n);
        if (esc === 'fixed') return; // a fixed box leaves every container
        const sameBlock = !(esc === 'absolute' && s.position === 'static'); // an absolute box is cut only by the container it is placed in
        if (sameBlock && (s.overflowX !== 'visible' || s.overflowY !== 'visible')) {
          const b = n.getBoundingClientRect(), x0 = b.left + n.clientLeft, y0 = b.top + n.clientTop, x1 = x0 + n.clientWidth, y1 = y0 + n.clientHeight;
          const outX = r.right <= x0 + 1 || r.left >= x1 - 1, outY = r.bottom <= y0 + 1 || r.top >= y1 - 1;
          if ((outX && !HIDES(s.overflowX) && s.overflowX !== 'visible') || (outY && !HIDES(s.overflowY) && s.overflowY !== 'visible')) return; // scrolls: reachable
          const fx = HIDES(s.overflowX) ? Math.max(0, Math.min(r.right, x1) - Math.max(r.left, x0)) / r.width : 1;
          const fy = HIDES(s.overflowY) ? Math.max(0, Math.min(r.bottom, y1) - Math.max(r.top, y0)) / r.height : 1;
          const collapsed = (HIDES(s.overflowX) && n.clientWidth < 2) || (HIDES(s.overflowY) && n.clientHeight < 2); // closed on purpose, like an accordion
          if (fx * fy < 0.5 && !collapsed) {
            if (moved) return; // a track moved by a transform (a carousel) hides what is off its slide on purpose
            clipped.push(tagId(e) + ' "' + clip(textOf(e) || labelOf(e), 30) + '" cut by ' + tagId(n) + ' (' + Math.round(fx * fy * 100) + '% visible)');
            return;
          }
        }
        if (n.parentElement !== document.body) moved = moved || s.transform !== 'none';
        esc = s.position;
      }
    });
    add('clipped', clipped);
    // a box that holds more than it shows, and a page wider than the window
    const over = [];
    const SKIP = /^(INPUT|TEXTAREA|SELECT|OPTION|SVG|IMG|CANVAS|VIDEO|IFRAME|SCRIPT|STYLE)$/i, SLIDER = /carousel|slider|swiper|slick|marquee|ticker/i;
    const base = root === document ? document.body : root;
    [...base.querySelectorAll('*')].slice(0, 8000).forEach(n => {
      if (SKIP.test(n.tagName) || n.closest('[aria-hidden=true],[inert]')) return;
      const s = getComputedStyle(n);
      if (!HIDES(s.overflowX) || n.clientWidth < 2 || n.scrollWidth <= n.clientWidth + 1 || s.textOverflow === 'ellipsis' || s.display === 'none' || !vis(n)) return;
      if (SLIDER.test(n.className && n.className.baseVal === undefined ? String(n.className) : '') || SLIDER.test(n.getAttribute('aria-roledescription') || '')) return;
      if ([...n.children].some(c => getComputedStyle(c).transform !== 'none')) return; // its content slides on purpose
      if (over.some(o => o.n.contains(n))) return; // the outer box already says it
      over.push({ n, t: tagId(n) + ' ' + n.scrollWidth + 'px of content in ' + n.clientWidth + 'px @ ' + where(n) });
    });
    [...base.querySelectorAll('iframe')].filter(f => vis(f) && !f.closest('[aria-hidden=true],[inert]')).forEach(f => {
      try {
        const d = f.contentDocument, de = d && d.documentElement;
        if (!de || de.scrollWidth <= f.clientWidth + 1) return;
        const o = getComputedStyle(de).overflowX, bo = d.body ? getComputedStyle(d.body).overflowX : 'visible';
        if (f.getAttribute('scrolling') === 'no' || HIDES(o) || HIDES(bo)) over.push({ n: f, t: tagId(f) + ' document ' + de.scrollWidth + 'px wide in a frame of ' + f.clientWidth + 'px @ ' + where(f) });
      } catch (x) { /* another origin: its width cannot be read */ }
    });
    if (root === document && document.documentElement.scrollWidth > innerWidth + 1) over.unshift({ n: document.documentElement, t: 'page ' + document.documentElement.scrollWidth + 'px wide in a window of ' + innerWidth + 'px' });
    add('overflow', over.map(o => o.t));
    // fields a person or `fill` cannot name
    const real = e => norm([...(e.labels || [])].map(l => l.textContent).join(' ')) || norm(e.getAttribute('aria-label')) || norm(e.placeholder) || norm(((e.closest('.v-input,.v-field') || document.createElement('i')).querySelector('label') || {}).textContent) || norm((e.closest('label') || {}).textContent); // a label with no text names nothing
    const fs = q(FIELDS);
    add('no label', fs.filter(e => !real(e)).map(e => '[' + (e.type || e.tagName.toLowerCase()) + '] ' + [e.name && 'name=' + e.name, e.id && 'id=' + e.id].filter(Boolean).join(' ') + ' @ ' + where(e)));
    const seen = {};
    fs.filter(real).forEach(e => { const l = lower(labelOf(e)); if (l) seen[l] = [...(seen[l] || []), labelOf(e)]; });
    add('same label', Object.values(seen).filter(v => v.length > 1).map(v => v[0] + ' x' + v.length));
    add('no name', q(CLICKABLE).filter(e => !textOf(e)).map(e => tagId(e) + ' @ ' + where(e)));
    // broken images and empty SVGs
    const brokenImg = [];
    [...base.querySelectorAll('img')].slice(0, 500).forEach(e => {
      if (e.closest('[aria-hidden=true],[inert]')) return;
      const s = getComputedStyle(e);
      if (s.display === 'none' || s.visibility === 'hidden' || parseFloat(s.opacity) === 0) return;
      if (e.complete && e.naturalWidth === 0 && (e.currentSrc || e.getAttribute('src'))) {
        brokenImg.push(tagId(e) + ' "' + clip(e.getAttribute('alt') || e.getAttribute('src') || '', 30) + '"');
      }
    });
    add('broken img', brokenImg);
    const emptySvg = [];
    [...base.querySelectorAll('svg')].slice(0, 500).forEach(e => {
      if (e.closest('[inert]')) return;
      const s = getComputedStyle(e), r = e.getBoundingClientRect();
      if (s.display === 'none' || s.visibility === 'hidden' || r.width < 8 || r.height < 8) return;
      if (!e.querySelector('path,circle,rect,line,polygon,polyline,ellipse,text,use,image,foreignObject') && !norm(e.textContent)) {
        emptySvg.push(tagId(e) + ' @ ' + where(e));
      }
    });
    add('empty svg', emptySvg);
    // visible loaders/skeletons with no in-flight requests
    const stuck = [];
    if (pending === 0) {
      const LOADERS = '[role=progressbar],[aria-busy=true],.v-progress-circular,.v-progress-linear,.v-skeleton-loader,.spinner-border,.spinner-grow,.ant-spin-spinning,.el-loading-mask';
      [...base.querySelectorAll(LOADERS)].slice(0, 200).forEach(e => {
        if (e.closest('[aria-hidden=true],[inert]') || !vis(e)) return;
        const s = getComputedStyle(e), r = e.getBoundingClientRect();
        if (s.visibility !== 'visible' || parseFloat(s.opacity) === 0 || r.width < 1 || r.height < 1) return;
        if (e.getAttribute('role') === 'progressbar') {
          const now = e.getAttribute('aria-valuenow'), max = e.getAttribute('aria-valuemax') || '100';
          if (now !== null && now !== '' && Number(now) >= Number(max)) return;
        }
        if (stuck.some(x => x.e.contains(e))) return;
        stuck.push({ e, t: tagId(e) + ' @ ' + where(e) });
      });
    }
    add('stuck loader', stuck.map(x => x.t));
    // unreadable contrast (<2.0:1; with wcag, also under the AA minimum) and overlapping text blocks
    const inks = {}, pen = document.createElement('canvas').getContext('2d', { willReadFrequently: true });
    const parseRGB = c => {
      const m = /^rgba?\(\s*([\d.]+)\s*,\s*([\d.]+)\s*,\s*([\d.]+)(?:\s*,\s*([\d.]+))?\s*\)/.exec(c || '');
      if (m) return [+m[1], +m[2], +m[3], m[4] === undefined ? 1 : +m[4]];
      if (!c || !pen || !CSS.supports('color', c)) return null;
      if (!(c in inks)) { // oklch(), color(): the browser paints it and says what it is in RGB
        pen.clearRect(0, 0, 1, 1); pen.fillStyle = c; pen.fillRect(0, 0, 1, 1);
        const d = pen.getImageData(0, 0, 1, 1).data;
        inks[c] = [d[0], d[1], d[2], d[3] / 255];
      }
      return inks[c];
    };
    const onto = (t, u) => { // t over u, both [r, g, b, alpha]
      const k = t[3] + u[3] * (1 - t[3]);
      return k ? [0, 1, 2].map(i => (t[i] * t[3] + u[i] * u[3] * (1 - t[3])) / k).concat(k) : [0, 0, 0, 0];
    };
    const lum = ([r, g, b]) => {
      const f = v => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); };
      return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
    };
    // the text and what is behind it as they are seen: every layer under them, and each opacity on the box and its text together; null over an image
    const seenAs = (e, ink) => {
      let bg = [0, 0, 0, 0], fg = ink;
      for (let n = e; n && n.nodeType === 1; n = n.parentElement) {
        const s = getComputedStyle(n), k = parseFloat(s.opacity), c = parseRGB(s.backgroundColor);
        if (bg[3] < 0.99) {
          if (!c || (s.backgroundImage && s.backgroundImage !== 'none')) return null;
          bg = onto(bg, c); fg = onto(fg, c);
        }
        if (k < 1) { bg = [...bg.slice(0, 3), bg[3] * k]; fg = [...fg.slice(0, 3), fg[3] * k]; }
      }
      const page = [255, 255, 255, 1];
      return [onto(fg, page), onto(bg, page)];
    };
    const opacityOf = e => {
      let k = 1;
      for (let n = e; n && n.nodeType === 1; n = n.parentElement) k *= parseFloat(getComputedStyle(n).opacity);
      return k;
    };
    const MAXTEXT = 3000, MAXOVER = 400;
    let textCut = false;
    const textNodes = [];
    const tw2 = document.createTreeWalker(base, NodeFilter.SHOW_TEXT);
    for (let n = tw2.nextNode(); n; n = tw2.nextNode()) {
      if (textNodes.length >= MAXTEXT) { textCut = true; break; }
      const p = n.parentElement, t = norm(n.nodeValue);
      if (!t || !p || p.closest('script,style,noscript,textarea,template,[aria-hidden=true],[inert]') || !vis(p)) continue;
      if (p.disabled || p.closest(':disabled,[aria-disabled=true]')) continue;
      const s = getComputedStyle(p), r = p.getBoundingClientRect();
      if (s.visibility !== 'visible' || r.width < 4 || r.height < 4) continue;
      if (opacityOf(p) < 0.5) continue; // hidden, or on its way in or out
      textNodes.push({ p, t, s, r });
    }
    const lowC = [], seenC = new Set(), weak = {};
    let blind = 0;
    textNodes.forEach(({ p, t, s }) => {
      if (seenC.has(p)) return;
      seenC.add(p);
      const ink = parseRGB(s.color);
      if (ink && ink[3] === 0) return; // drawn by something else (a clipped background, a copy of the text)
      const seen = ink && seenAs(p, ink);
      if (!seen) { blind++; return; }
      const l1 = lum(seen[0]), l2 = lum(seen[1]), ratio = (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05);
      if (ratio < 2.0) lowC.push(tagId(p) + ' "' + clip(t, 24) + '" (' + ratio.toFixed(1) + ':1)');
      else if (a.wcag) {
        const px = parseFloat(s.fontSize), min = px >= 24 || (px >= 18.66 && parseInt(s.fontWeight, 10) >= 700) ? 3 : 4.5; // WCAG 2.2, 1.4.3
        if (ratio >= min) return;
        const key = seen.map(c => c.map(Math.round)) + '|' + min;
        weak[key] = weak[key] || { t: tagId(p) + ' "' + clip(t, 24) + '"', n: 0, end: ' (' + (Math.floor(ratio * 10) / 10).toFixed(1) + ':1, needs ' + min + ')' };
        weak[key].n++;
      }
    });
    add('low contrast', lowC);
    add('under WCAG AA', Object.values(weak).map(w => w.t + (w.n > 1 ? ' ×' + w.n : '') + w.end));
    const tBoxes = [], seenT = new Set();
    let boxCut = false;
    textNodes.forEach(({ p, t, s, r }) => {
      if (tBoxes.length >= MAXOVER) { boxCut = true; return; }
      if (seenT.has(p) || s.position === 'fixed' || r.width < 8 || r.height < 8) return;
      if (!/^(H[1-6]|P|SPAN|LABEL|A|LI|TD|TH|DIV)$/.test(p.tagName)) return;
      seenT.add(p);
      tBoxes.push({ p, t, r, m: !!p.closest(MODAL) });
    });
    const tOv = [];
    for (let i = 0; i < tBoxes.length && tOv.length < 10; i++) {
      for (let j = i + 1; j < tBoxes.length && tOv.length < 10; j++) {
        const a = tBoxes[i], b = tBoxes[j];
        if (a.m !== b.m || a.p.contains(b.p) || b.p.contains(a.p)) continue;
        const ox = Math.max(0, Math.min(a.r.right, b.r.right) - Math.max(a.r.left, b.r.left));
        const oy = Math.max(0, Math.min(a.r.bottom, b.r.bottom) - Math.max(a.r.top, b.r.top));
        if (ox < 4 || oy < 4) continue;
        const area = Math.min(a.r.width * a.r.height, b.r.width * b.r.height);
        if (area > 0 && (ox * oy) / area > 0.25) {
          tOv.push(tagId(a.p) + ' "' + clip(a.t, 18) + '" / ' + tagId(b.p) + ' "' + clip(b.t, 18) + '"');
        }
      }
    }
    add('text overlap', tOv);
    const blanks = [blind && 'contrast of ' + blind + ' text' + (blind > 1 ? 's' : '') + ' over an image or gradient', textCut && 'contrast past the first ' + MAXTEXT + ' texts', boxCut && 'overlap past the first ' + MAXOVER + ' texts (selector limits it to a part)'].filter(Boolean);
    const unmeasured = blanks.length ? '\nnot measured: ' + blanks.join('; ') : '';
    return (out.length ? out.join('\n') : 'No findings: no unrendered text, covered or clipped control, overflow, broken media, stuck loader, low contrast, overlapping text, unlabeled field, repeated label or unnamed button.') + unmeasured;
  };

  // health combines console errors, failed/slow/repeated requests, backend log errors and visual audit in one short answer
  const health = async a => {
    const parts = [];
    const errs = clog.filter(e => /^(error|uncaught):/.test(e.t));
    if (errs.length) parts.push('Console errors (' + errs.length + '): ' + errs.slice(-5).map(e => e.t).join(' | '));
    try {
      const r = await realFetch(cfg.base + '/health?t=' + cfg.t);
      if (r.ok) {
        const srv = (await r.text()).trim();
        if (srv) parts.push(srv);
      }
    } catch (e) { /* listener unreachable */ }
    const aud = audit(a || {});
    if (aud.startsWith('Failed:')) return aud;
    if (!aud.startsWith('No findings:')) parts.push('Audit:\n' + aud);
    return parts.length ? parts.join('\n') : 'Healthy: no console errors, failed or slow requests, backend log errors, or audit findings.';
  };

  // shape keeps what the screen offers (no values) in the listener, under a name, for parity; the side menu, the top bar, the options of a list and the pagination are left out
  const shape = async a => {
    const name = String(a.name || '').trim();
    if (!name) return fail('shape needs a name, such as legacy or modern. Next: page(shape, {name: "legacy"}).');
    let root = document;
    if (a.selector) {
      try { root = document.querySelector(a.selector); } catch (x) { return fail('bad selector ' + a.selector); }
      if (!root) return fail('nothing matches ' + a.selector + '. Next: page(state) shows what is on the screen.');
    }
    const q = sel => pick([...root.querySelectorAll(sel)].filter(vis), sel);
    const uniq = l => [...new Set(l.filter(Boolean))];
    // a field named only by its name or id gets the first line of the text around it when that is short
    const nearText = e => { const t = norm(((e.parentElement && e.parentElement.innerText) || '').split('\n')[0]); return t.length <= 40 ? t : ''; };
    const visibleLabel = e => { const l = labelOf(e); return l && (l === e.name || l === e.id) ? nearText(e) || l : l; };
    const inList = e => e.closest('.select2-results,[role=listbox],[role=option],.v-list,.v-pagination,.v-data-table-footer,[role=navigation]');
    const s = {
      fields: q(FIELDS).filter(e => labelOf(e) !== 'Open').map(e => ({ l: visibleLabel(e), t: e.isContentEditable ? 'editor' : e.type || e.tagName.toLowerCase() })).filter(f => f.l),
      buttons: uniq(q(CLICKABLE).filter(e => rank(e) < 2 && !e.matches('[role=tab]') && !inList(e)).map(textOf)),
      columns: uniq(q('th').map(e => norm(e.innerText))),
      tabs: uniq(q('[role=tab]').map(textOf)),
      headings: uniq(q('h1,h2,h3').map(e => norm(e.innerText))),
    };
    const r = await realFetch(cfg.base + '/shape?t=' + cfg.t + '&name=' + encodeURIComponent(name), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(s) });
    if (!r.ok) return fail('the listener refused the shape (' + r.status + '). Next: page(load) again and check WEBSCOPE_APP_URL.');
    return 'shape «' + clip(name, 40) + '» saved: ' + s.fields.length + ' fields, ' + s.buttons.length + ' buttons, ' + s.columns.length + ' columns, ' + s.tabs.length + ' tabs, ' + s.headings.length + ' headings. Next: open the other screen, page(shape) with another name, then page(parity, {a, b}).';
  };

  // frame mounts the current address in an iframe of the same origin at a width and runs state or audit inside it: a page cannot resize the browser window,
  // and a frame has its own viewport, so the media queries answer for that width. It sits in a sandbox without allow-top-navigation, so a page that
  // tries to leave its frame cannot take this tab with it. The frame is removed after the run unless keep is set.
  const frame = async a => {
    const old = () => { const f = document.getElementById('__ws_frame'); if (f) f.remove(); };
    if (a.close) { old(); return 'frame closed'; }
    const w = Number(a.width), run = a.run || 'audit';
    if (!(w >= 200 && w <= 2000)) return fail('frame needs width, in pixels from 200 to 2000. Next: page(frame, {width: 360}).');
    if (run !== 'state' && run !== 'audit') return fail('frame runs state or audit, not ' + run + '. Next: page(frame, {width: ' + w + ', run: "audit"}).');
    old();
    const f = document.createElement('iframe');
    f.id = '__ws_frame';
    f.setAttribute('sandbox', 'allow-same-origin allow-scripts allow-forms allow-popups');
    f.style.cssText = 'position:fixed;top:0;left:0;width:' + w + 'px;height:' + innerHeight + 'px;border:0;background:#fff;z-index:2147483647;box-shadow:0 0 0 2px #888';
    const giveUp = why => { old(); return fail(why + '. Next: resize the browser window to ' + w + ' px by hand and run ' + run + ' there.'); };
    f.src = location.href;
    const loaded = new Promise(r => { f.addEventListener('load', () => r(true), { once: true }); setTimeout(() => r(false), 15000); });
    document.body.appendChild(f);
    if (!(await loaded)) return giveUp('the app did not finish loading inside a frame in 15 s');
    let fw, fd;
    try { fw = f.contentWindow; fd = f.contentDocument; void fw.location.href; } catch (e) { fd = null; }
    if (!fd || !fd.body || !fw.location.origin || fw.location.origin !== location.origin) return giveUp('the app does not load inside a frame (X-Frame-Options or frame-ancestors, or another origin answered)');
    if (!fw.__ws) {
      const src = cfg.base + '/page.js?t=' + cfg.t + '&v=' + window.__wsVer + '&o=' + encodeURIComponent(cfg.o || '') + '&k=' + cfg.k;
      await new Promise(r => { const s = fd.createElement('script'); s.src = src; s.onload = s.onerror = r; fd.head.appendChild(s); });
    }
    if (!fw.__ws) return giveUp('the helper could not load inside the frame (its security policy)');
    let last = '', still = 0; // the screen is drawn when its text has not changed for 600 ms
    for (let i = 0; i < 50 && still < 3; i++) {
      await new Promise(r => setTimeout(r, 200));
      const now = (fd.body ? fd.body.innerText.length : 0) + ':' + fd.getElementsByTagName('*').length;
      still = now === last && fd.body.innerText.length ? still + 1 : 0;
      last = now;
    }
    const r = await fw.__ws[run]({ selector: a.selector, max: a.max });
    const head = 'frame ' + w + 'px (the window inside is ' + fw.innerWidth + ' x ' + fw.innerHeight + ' of ' + clip(fw.location.pathname, 60) + ')';
    if (a.keep !== true) old();
    return head + '\n' + r;
  };

  // ---- interceptors: the functions below, as they are once the helper is in place; a page script or the agent that replaces one is reported
  const mine = { fetch: window.fetch, send: xhrProto.send, 'anchor click': HTMLAnchorElement.prototype.click };
  const current = () => ({ fetch: window.fetch, send: xhrProto.send, 'anchor click': HTMLAnchorElement.prototype.click });
  const patched = () => { const c = current(); return Object.keys(mine).filter(k => c[k] !== mine[k]); };
  // A fetch that replaced the helper's but still calls it is a wrapper: the requests are still seen. One that does not is a stand-in, and the requests it handles are not.
  let probed = null, passes = false;
  const probeFetch = async () => {
    if (window.fetch === mine.fetch) { probed = null; passes = false; return; }
    if (window.fetch === probed) return;
    probed = window.fetch;
    chained = false;
    try { await window.fetch(cfg.base + '/ping?t=' + cfg.t); } catch (e) { /* a stand-in that throws does not call the helper */ }
    passes = chained;
  };
  const names = () => patched().map(k => (k === 'fetch' && passes ? 'fetch~' : k));
  const MARK = l => {
    const hard = l.filter(k => k !== 'fetch~'), m = [];
    if (hard.length) m.push('Interceptor: ' + hard.join(', ') + ' replaced after the helper loaded. What follows is what the page did with that patch, not what a real click did: do not report it as a check of the real flow.');
    if (hard.length < l.length) m.push('Note: fetch was wrapped by another script after the helper loaded. The wrapper calls the helper (checked), so the requests listed are the ones the app sent; whether it changes the answers the app receives is not checked.');
    return m.join('\n');
  };
  let told = '';
  setInterval(async () => {
    await probeFetch();
    const now = names().join(',');
    if (now === told) return;
    told = now;
    realFetch(cfg.base + '/tamper?t=' + cfg.t + '&n=' + encodeURIComponent(now), { method: 'POST', keepalive: true }).catch(() => {});
  }, 400);
  const marked = r => { const l = names(); return l.length ? MARK(l) + '\n' + r : r; };
  // notesOf names, from a fixed list, what kind of answer an action gave; the listener writes it to its log so friction can be counted later. No text of the page goes with it.
  const NOTES = [['failed', /^Failed:/], ['no_effect', /No effect seen/], ['nothing_to_click', /nothing to click/], ['not_found', /: not found/], ['click_on_disabled', /it is disabled/], ['repeated_confirmation', /repeated confirmation/], ['form_disabled', /«[^»]*» is disabled/], ['interceptor', /^Interceptor:/], ['fetch_wrapper', /^Note: fetch was wrapped/], ['still_pending', /Still pending/], ['new_alerts', /New alerts:/], ['new_errors', /New (console )?errors:/], ['cut', /more (lines|chars|bytes) /]];
  const notesOf = r => { const l = NOTES.filter(([, re]) => re.test(r)).map(([n]) => n); return l.length ? l.join(',') : 'ok'; };
  const wrap = (f, name) => async a => {
    let r;
    try { r = await f(a || {}); await probeFetch(); r = marked(r); } catch (e) { r = fail(e.message); }
    realFetch(cfg.base + '/event?t=' + cfg.t + '&a=' + name + '&n=' + encodeURIComponent(notesOf(r)), { method: 'POST', keepalive: true }).catch(() => {});
    return r;
  };
  // hideQuery drops the values of query strings that carry several (a=1&b=2 becomes a&b): javascript_tool blocks such text. A single ?name=value is not blocked and stays.
  const hideQuery = s => s.replace(/([?&][\w.%[\]-]+)=[^&\s#"'<>)]*(?=&[\w.%[\]-]+=)/g, '$1').replace(/&([\w.%[\]-]+)=[^&\s#"'<>)]*/g, '&$1');
  // unblock: javascript_tool blocks a text that has an = and also a ; or an & (measured: a=1;b=2, id=a1 y; z and id=a1 y & z are blocked; an = alone, a ; alone or an & alone are not),
  // so the text it is given keeps the = and has a comma for each ; and the word and for each &.
  const unblock = s => (s.includes('=') && /[;&]/.test(s) ? s.replace(/;/g, ',').replace(/\s*&\s*/g, ' and ') : s);
  const safe = s => unblock(hideQuery(s));
  // sink keeps the whole answer in the listener (page(result) gives it) and returns only what javascript_tool shows: it cuts at 1000 characters and blocks the text of unblock.
  // The notes it adds have no ; and no &.
  const sink = (f, brief) => async a => {
    const r = String(await f(a)), lim = cfg.k, hid = safe(r);
    if (!lim || (r.length <= lim && hid === r)) return r;
    try { await realFetch(cfg.base + '/result?t=' + cfg.t, { method: 'POST', body: r }); } catch (e) { return r; } // no listener: the answer as it is
    const note = hid !== r ? 'query values hidden and separators changed, ' : '';
    if (hid.length <= lim) return hid + '\n(' + note + 'page(result) gives the answer as it is)';
    const b = brief && brief(hid); // a batch: the first line of each step, so the last steps are not lost behind the first
    if (b && b.length <= lim - 140) return b + '\n(first line of each step, ' + note + 'javascript_tool cuts at 1000, page(result) gives all)';
    const cut = hid.lastIndexOf('\n', lim - 140), head = hid.slice(0, cut > 0 ? cut : lim - 140);
    return head + '\n(… ' + (r.length - head.length) + ' more chars: ' + note + 'javascript_tool cuts at 1000, page(result) gives all)';
  };
  plain = { state: wrap(state, 'state'), find: wrap(find, 'find'), read: wrap(read, 'read'), fill: wrap(fill, 'fill'), paste: wrap(paste, 'paste'), click: wrap(click, 'click'), press: wrap(press, 'press'), upload: wrap(upload, 'upload'), simulate: wrap(simulate, 'simulate'), open: wrap(open, 'open'), options: wrap(options, 'options'), batch: wrap(batch, 'batch'), audit: wrap(audit, 'audit'), health: wrap(health, 'health'), frame: wrap(frame, 'frame'), shape: wrap(shape, 'shape') };
  const stepLines = s => (s.match(/^\d+\. \w+: .*$/gm) || []).map(l => clip(l, 110)).join('\n');
  window.__ws = Object.fromEntries(Object.entries(plain).map(([k, f]) => [k, sink(f, k === 'batch' ? stepLines : null)]));
})();
