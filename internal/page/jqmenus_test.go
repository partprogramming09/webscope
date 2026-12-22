package page

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

// jqMenusPage has the menus of select2 and chosen drawn by the real libraries (testdata/jqmenus, MIT), with local and remote data, inside and
// outside a Bootstrap 3 modal. window.heard keeps the events the app would react to.
const jqMenusPage = `<!doctype html><meta charset=utf-8><title>Menus</title>
<link rel=stylesheet href=/lib/bootstrap-3.3.7.min.css><link rel=stylesheet href=/lib/select2.min.css><link rel=stylesheet href=/lib/chosen.min.css>
<script src=/lib/jquery-3.1.1.min.js></script><script src=/lib/{{SELECT2}}></script><script src=/lib/chosen-1.8.2.jquery.min.js></script><script src=/lib/bootstrap-3.3.7.min.js></script>
<style>select{width:220px}</style>
<label for=lo>Local</label><select id=lo><option value="">...<option value=1>uno<option value=2>dos</select>
<label for=re>Remoto</label><select id=re><option value="">...</select>
<label for=mu>Varios</label><select id=mu multiple><option value=a>alfa<option value=b>beta<option value=c>gama</select>
<label for=rm>Clientes</label><select id=rm multiple></select>
<label for=em>Vacio</label><select id=em><option value="">...</select>
<label for=ch>Elegido</label><select id=ch><option value=1>uno<option value=2>dos</select>
<label for=cm>Etiquetas</label><select id=cm multiple><option value=x>equis<option value=y>ye</select>
<label for=mi>Minimo</label><select id=mi><option value="">...</select>
<label for=te>Plantilla</label><select id=te multiple></select>
<label for=di>Apagado</label><select id=di disabled><option value="">...</select>
<label for=pa>Paginas</label><select id=pa></select>
<label for=er>Roto</label><select id=er><option value="">...</select>
<label for=na>Nativo</label><select id=na multiple><option value=1>uno<option value=2>dos</select>
<label for=un>Unica</label><select id=un multiple></select>
<label for=ge>Gemelos</label><select id=ge><option value="">...</select>
<label for=cl>Alcerrar</label><select id=cl><option value="">...</select>
<label for=va>Validado</label><select id=va><option value="">...</select>
<div class="form-group has-error"><label for=ve>Marcado</label><select id=ve multiple><option value=1>uno</select></div>
<select id=hid style="display:none"><option>oculto</select>
<div class="modal" id=md role=dialog><div class=modal-dialog><div class=modal-content><h4>Editar</h4><label for=mo>Destino</label><select id=mo><option value="">...</select></div></div></div>
<pre id=out></pre><script type=application/json id=steps>{{STEPS}}</script>
<script>
window.heard=[];
const remote=url=>({placeholder:'...',allowClear:true,ajax:{url,type:'POST',dataType:'json',delay:250,data:p=>({q:p.term||'',page:p.page||1}),processResults:d=>d}});
$('#lo').select2();$('#mu').select2();$('#re').select2(remote('/remote'));$('#rm').select2(remote('/remote'));$('#em').select2(remote('/none'));
$('#mi').select2(Object.assign(remote('/remote'),{minimumInputLength:3}));$('#di').select2(remote('/remote'));$('#pa').select2(remote('/pages'));$('#er').select2(remote('/broken'));
$('#te').select2(Object.assign(remote('/remote'),{templateResult:d=>d.id?$('<span>').html(d.text+'<br><small>NIT 900'+d.id+'</small>'):d.text}));
$('#un').select2(remote('/one'));$('#ge').select2(Object.assign(remote('/twins'),{templateResult:d=>d.id?$('<span>').html(d.text+'<br><small>NIT '+d.id+'</small>'):d.text}));
$('#cl').select2(Object.assign(remote('/remote'),{selectOnClose:true}));$('#va').select2(remote('/remote'));
$('#ch,#cm,#ve').chosen();$('#va,#ch').after('<label class=error>Required</label>'); // where jQuery Validate puts its message
$('#mo').select2(Object.assign(remote('/remote'),{dropdownParent:$('#md')}));
$('select').on('change',function(){heard.push(this.id+':change')}).on('select2:select',function(e){heard.push(this.id+':select '+e.params.data.id)});
// a page may open a select2 when it gets the focus, so that Tab opens it
$(document).on('focus','.select2.select2-container',function(e){if(window.openOnFocus&&e.originalEvent&&$(this).find('.select2-selection--single').length)$(this).siblings('#lo,#re').filter((i,x)=>$(x).next()[0]===this).select2('open')});
const pend=[],_ap=document.head.appendChild.bind(document.head);document.head.appendChild=e=>{if(e.tagName==='SCRIPT')pend.push(new Promise(r=>{e.addEventListener('load',r);e.addEventListener('error',r)}));return _ap(e)}
const steps=JSON.parse(document.getElementById('steps').textContent),res=[];
(async()=>{for(const s of steps){try{res.push(String(await (0,eval)("(async()=>("+s+"))()")))}catch(e){res.push('THROW '+e)}await Promise.all(pend.splice(0));await new Promise(r=>setTimeout(r,300))}out.textContent=JSON.stringify(res)})()
</script>`

// jqStep is one step: a page action with its arguments, or raw JavaScript, and a regular expression its answer must match.
type jqStep struct {
	action string
	args   map[string]any
	want   string
}

func jqFill(field, value string) map[string]any { return map[string]any{field: value} }

// runJQMenus runs the steps in a real Chrome against one version of select2 and checks each answer.
func runJQMenus(t *testing.T, select2 string, steps []jqStep) {
	t.Helper()
	var body string
	app := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/lib/"):
			http.ServeFile(w, r, "testdata/jqmenus/"+strings.TrimPrefix(r.URL.Path, "/lib/"))
		case r.URL.Path == "/broken":
			http.Error(w, "no", http.StatusInternalServerError)
		case r.URL.Path == "/one":
			io.WriteString(w, `{"results":[{"id":"5","text":"Pérez Sola"}]}`)
		case r.URL.Path == "/twins":
			io.WriteString(w, `{"results":[{"id":"1","text":"Gemelo"},{"id":"2","text":"Gemelo"}]}`)
		case r.URL.Path == "/pages":
			json.NewEncoder(w).Encode(map[string]any{"results": []map[string]string{{"id": r.FormValue("page"), "text": "Fila " + r.FormValue("page")}}, "pagination": map[string]bool{"more": true}})
		case r.URL.Path == "/remote" || r.URL.Path == "/none":
			q, rows := strings.ToLower(r.FormValue("q")), []map[string]string{}
			for _, o := range [][2]string{{"7", "Demo Uno"}, {"8", "Demo Dos"}, {"9", "Otro"}} {
				if r.URL.Path == "/remote" && strings.Contains(strings.ToLower(o[1]), q) {
					rows = append(rows, map[string]string{"id": o[0], "text": o[1]})
				}
			}
			time.Sleep(200 * time.Millisecond) // the server takes a moment: the menu says it is searching
			json.NewEncoder(w).Encode(map[string]any{"results": rows, "pagination": map[string]bool{"more": false}})
		default:
			io.WriteString(w, body)
		}
	}))
	origin := "http://" + app.Listener.Addr().String() // known before Start, so body is complete when the first request comes
	p := testPage(t, origin)
	load, err := askPage(t, p, "load", nil)
	if err != nil {
		t.Fatal(err)
	}
	code := []string{load}
	for _, s := range steps {
		js := s.action
		if s.args != nil {
			if js, err = snippet(s.action, s.args); err != nil {
				t.Fatal(err)
			}
		}
		code = append(code, js)
	}
	raw, _ := json.Marshal(code)
	body = strings.NewReplacer("{{SELECT2}}", select2, "{{STEPS}}", string(raw)).Replace(jqMenusPage)
	app.Start()
	defer app.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	flags := []string{"--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check", "--user-data-dir=" + t.TempDir(), "--virtual-time-budget=90000", "--dump-dom"}
	if os.Getenv("CI") != "" {
		flags = append(flags, "--no-sandbox")
	}
	dom, err := exec.CommandContext(ctx, chromePath(t), append(flags, origin+"/")...).Output()
	if err != nil {
		t.Fatalf("chrome: %v", err)
	}
	m := regexp.MustCompile(`(?s)<pre id="out">(.*?)</pre>`).FindSubmatch(dom)
	if m == nil {
		t.Fatalf("the page did not finish its steps; DOM tail: %.600s", dom[max(0, len(dom)-600):])
	}
	var out []string
	if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &out); err != nil || len(out) != len(code) {
		t.Fatalf("results %q: %v", m[1], err)
	}
	for i, s := range steps {
		if !regexp.MustCompile(s.want).MatchString(out[i+1]) {
			a, _ := json.Marshal(s.args)
			t.Errorf("step %d %s %s\n got  %q\n want %s", i+1, s.action, a, out[i+1], s.want)
		}
	}
}

func TestSelect2AndChosenMenusAreReadAndFilledLikeTheirSelect(t *testing.T) {
	steps := []jqStep{
		{"state", map[string]any{}, `(?s)\] Local = "\.\.\.".*\] Elegido = "uno"`},
		{"document.querySelector('#hid') && !/oculto/.test(await window.__ws.state({}))", nil, `^true$`}, // a select hidden by the app itself stays hidden
		// local data: the select holds every option
		{"options", map[string]any{"field": "Local"}, `^Local: \.\.\. \| uno \| dos$`},
		{"fill", jqFill("Local", "dos"), `^Local: ok`},
		{"$('#lo').val()+' '+$('#select2-lo-container').text()+' '+heard.splice(0)", nil, `^2 .*dos lo:.*change`},
		// remote data: the options come from the server when the menu is open
		{"options", map[string]any{"field": "Remoto", "match": "demo"}, `^Remoto: Demo Uno \| Demo Dos`},
		{"String($('.select2-container--open').length)+heard.splice(0)", nil, `^0$`}, // looking chooses nothing and closes the menu
		{"fill", jqFill("Remoto", "Demo Dos"), `^Remoto: ok`},
		{"$('#re').val()+' '+heard.splice(0)", nil, `^8 .*re:select 8`},
		{"fill", jqFill("Remoto", "Nadie"), `^Remoto: no option "Nadie"`},
		{"$('#re').val()+' '+$('.select2-container--open').length", nil, `^8 0$`},
		{"options", map[string]any{"field": "Vacio", "match": "demo"}, `^Vacio: \(none\)`},
		// multiple: filling adds
		{"fill", jqFill("Varios", "beta"), `^Varios: ok`},
		{"fill", jqFill("Varios", "gama"), `^Varios: ok`},
		{"fill", jqFill("Varios", "gama"), `^Varios: ok`},
		{"String($('#mu').val())", nil, `^b,c$`},
		{"fill", jqFill("Clientes", "Demo Uno"), `^Clientes: ok`},
		{"fill", jqFill("Clientes", "Otro"), `^Clientes: ok`},
		{"String($('#rm').val())", nil, `^7,9$`},
		// what a menu can answer other than a list
		{"options", map[string]any{"field": "Minimo"}, `^Minimo: \(none\) \(the menu says "Please enter 3 or more characters"\)`},
		{"fill", jqFill("Minimo", "Demo Uno"), `^Minimo: ok`},
		{"fill", jqFill("Remoto", "Demo"), `^Remoto: "Demo" fits several options: Demo Uno \| Demo Dos`}, // two rows fit: none is guessed
		{"fill", jqFill("Remoto", ""), `^Remoto: ok`},
		{"String($('#re').val())+'|'+$('#mi').val()", nil, `^\|7$`},
		{"fill", jqFill("Plantilla", "Demo Uno"), `^Plantilla: ok`},
		{"fill", jqFill("Plantilla", "Demo Uno"), `^Plantilla: ok`},
		{"String($('#te').val())", nil, `^7$`},
		{"fill", jqFill("Apagado", "Otro"), `^Apagado: .*did not open: it may be disabled`},
		{"options", map[string]any{"field": "Paginas"}, `^Paginas: Fila 1( \| Fila \d+)* \(… may have more`},
		{"options", map[string]any{"field": "Roto"}, `^Roto: \(none\) \(the menu says "The results could not be loaded|^Failed: «Roto» its menu was still searching after 10 s`}, // 4.0.0 hides the error and searches for ever,
		{"fill", jqFill("Nativo", "dos"), `^Nativo: ok`},
		{"fill", jqFill("css:#ch", "uno"), `^css:#ch: ok`},
		// chosen
		{"options", map[string]any{"field": "Elegido"}, `^Elegido: uno \| dos$`},
		{"heard.splice(0),0", nil, `0`},
		{"fill", jqFill("Elegido", "dos"), `^Elegido: ok`},
		{"$('#ch').val()+' '+$('#ch_chosen .chosen-single').text().trim()+' '+heard.splice(0)", nil, `^2 dos ch:change`},
		{"fill", jqFill("Etiquetas", "equis"), `^Etiquetas: ok`},
		{"fill", jqFill("Etiquetas", "ye"), `^Etiquetas: ok`},
		{"/covered|clipped/.test(await window.__ws.audit({}))", nil, `^false$`},
		{"$('#cm').val()+' '+$('#cm_chosen .search-choice').length", nil, `^x,y 2$`},
		{"find", map[string]any{"text": "Elegido"}, `\] Elegido #ch = "dos"`},
		// an empty value chooses no row, twins are not guessed, and looking never changes a value
		{"fill", jqFill("Unica", ""), `^Unica: no option ""`},
		{"String($('#un').val()||'')", nil, `^$`},
		{"options", map[string]any{"field": "Unica", "match": "900-5"}, `^Unica: Pérez Sola$`}, // the server found it by something the row does not show
		{"fill", jqFill("Gemelos", "Gemelo"), `^Gemelos: "Gemelo" fits several options: Gemelo NIT 1 \| Gemelo NIT 2`},
		{"fill", jqFill("Gemelos", "Gemelo NIT 2"), `^Gemelos: ok`},
		{"$('#ge').val()", nil, `^2$`},
		{"options", map[string]any{"field": "Alcerrar"}, `^Alcerrar: Demo Uno`},
		{"fill", jqFill("Alcerrar", "Nadie"), `^Alcerrar: no option`},
		{"String($('#cl').val())", nil, `^$`},
		{"fill", jqFill("Alcerrar", "Otro"), `^Alcerrar: ok`},
		{"$('#cl').val()", nil, `^9$`},
		{"fill", jqFill("Validado", "Otro"), `^Validado: ok`},
		{"fill", jqFill("Marcado", "uno"), `(?s)^Marcado: ok.*with an error: Marcado($|[^,])`},
		// a page that opens its select2 on focus: filling leaves no menu open over the next field
		{"window.openOnFocus=1,$('#lo').next().find('.select2-selection')[0].focus(),$('#lo').data('select2').isOpen()", nil, `^true$`}, // the page does open it
		{"$('#lo').select2('close'),document.activeElement.blur(),$('.select2-container--open').length", nil, `^0$`},
		{"fill", jqFill("Local", "uno"), `^Local: ok`},
		{"$('#lo').val()+' '+$('.select2-container--open').length", nil, `^1 0$`},
		{"fill", jqFill("Remoto", "Otro"), `^Remoto: ok`},
		{"$('#re').val()+' '+$('.select2-container--open').length", nil, `^9 0$`},
		{"window.openOnFocus=0", nil, `0`},
		// in a Bootstrap modal
		{"$('#md').modal('show'),1", nil, `1`},
		{"fill", jqFill("Destino", "Otro"), `^Destino: ok`},
		{"$('#mo').val()+' '+$('#md').is(':visible')", nil, `^9 true$`},
	}
	for _, v := range []string{"select2-4.1.0-rc.0.min.js", "select2-4.0.3.min.js", "select2-4.0.0.min.js"} {
		t.Run(v, func(t *testing.T) {
			t.Parallel()
			runJQMenus(t, v, steps)
		})
	}
}
