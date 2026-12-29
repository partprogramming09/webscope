package page

import (
	"strings"
	"testing"
)

// overlay writes a full-screen modal as Vuetify and Bootstrap draw it: the root has the role and covers the window, the box sits in the middle.
func overlay(id, z, body string) string {
	return `<div role=dialog id=` + id + ` style="position:fixed;inset:0;z-index:` + z + `"><div style="margin:80px auto;width:300px;background:#fff">` + body + `</div></div>`
}

// TestTheDialogOnTopIsTheOneDescribed runs in a real Chrome: with a question over a form, state, the form line of fill and the effect of a click speak of
// the one a person sees. The healthy cases keep the order of the page: dialogs that do not cover each other, and one that is closing.
func TestTheDialogOnTopIsTheOneDescribed(t *testing.T) {
	form := `<div>Editar ZZ</div><input aria-label=Secuencia id=sq><button type=button id=sv>Guardar</button><button type=button>Cancelar</button>`
	ask := `<div>¿Bajar la secuencia?</div><button type=button id=no onclick="document.getElementById('q').remove()">No bajar</button><button type=button disabled>Confirmar</button>`
	side := func(id, left, text string) string {
		return `<div role=dialog id=` + id + ` style="position:fixed;top:0;left:` + left + `;width:100px;height:60px">` + text + `</div>`
	}
	state := map[string]any{"max": 6000}
	for _, c := range []struct {
		name, html, action string
		args               map[string]any
		want, not          []string
	}{
		{"question after the form", overlay("f", "10", form) + overlay("q", "20", ask), "state", state, []string{"Dialog: ¿Bajar la secuencia?", "Dialog behind it: Editar ZZ", "last): No bajar | Confirmar (disabled) | Guardar"}, nil},
		{"question before the form in the page", overlay("q", "20", ask) + overlay("f", "10", form), "state", state, []string{"Dialog: ¿Bajar la secuencia?", "Dialog behind it: Editar ZZ"}, nil},
		{"same z-index: the later one is on top", overlay("f", "10", form) + overlay("q", "10", ask), "state", state, []string{"Dialog: ¿Bajar la secuencia?"}, nil},
		{"a notice over both does not decide", overlay("f", "10", form) + overlay("q", "20", ask) + `<div role=alert style="position:fixed;inset:0;z-index:99">Aviso</div>`, "state", state, []string{"Dialog: ¿Bajar la secuencia?"}, nil},
		{"one that is closing is not the one", overlay("f", "10", form) + strings.Replace(overlay("q", "20", ask), `<div style="margin`, `<div class="fade-leave-active" style="margin`, 1), "state", state, []string{"Dialog: Editar ZZ", "Dialog that is closing: ¿Bajar la secuencia?"}, []string{"behind", "beside"}},
		{"side by side: the order of the page", side("a", "0", "Primero") + side("b", "300px", "Segundo"), "state", state, []string{"Dialog: Primero", "Dialog beside it: Segundo"}, nil},
		{"a picker inside a form is part of it", overlay("f", "10", form+`<div role=dialog>Calendario</div>`), "state", state, []string{"Dialog: Editar ZZ"}, []string{"behind", "beside"}},
		{"only one", overlay("f", "10", form), "state", state, []string{"Dialog: Editar ZZ"}, []string{"behind", "beside"}},
		{"a root the mouse goes through, with its box away from the middle", overlay("f", "10", form) + `<div role=dialog style="position:fixed;inset:0;z-index:20;pointer-events:none"><div style="pointer-events:auto;margin:20px auto;width:300px;height:120px;background:#fff">¿Bajar?</div></div>`, "state", state, []string{"Dialog: ¿Bajar?", "Dialog behind it: Editar ZZ"}, nil},
		{"a native modal before the form in the page", `<dialog id=nd><p>¿Bajar?</p><button type=button>Seguir</button></dialog>` + overlay("f", "9999", form), "state", state, []string{"Dialog: ¿Bajar?", "last): Seguir | "}, nil},
		{"the form line speaks of the form that was filled", overlay("f", "10", form) + overlay("q", "20", ask), "fill", map[string]any{"Secuencia": "3"}, []string{"«Guardar» is enabled"}, []string{"Confirmar"}},
		{"not of a chat over a corner of it", overlay("f", "10", form) + `<div role=dialog style="position:fixed;right:0;bottom:0;width:120px;height:90px;z-index:999"><input aria-label=Mensaje><button type=button disabled>Enviar</button></div>`, "fill", map[string]any{"Secuencia": "3"}, []string{"«Guardar» is enabled"}, []string{"Enviar"}},
		{"a name in two dialogs is the one on top", overlay("f", "10", form) + overlay("q", "20", `<div>Otra</div><input aria-label=Secuencia id=top>`), "fill", map[string]any{"Secuencia": "3"}, []string{"filled #top", "others are #sq"}, nil},
		{"answering no is not a repeated question", overlay("f", "10", form) + overlay("q", "20", ask), "click", map[string]any{"selector": "#no"}, []string{"The screen text changed"}, []string{"open again"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			app, mu, html_ := fixtureApp(t)
			p := testPage(t, app.URL)
			load, err := askPage(t, p, "load", nil)
			if err != nil {
				t.Fatal(err)
			}
			sn, err := snippet(c.action, c.args)
			if err != nil {
				t.Fatal(err)
			}
			build := "(()=>{document.querySelectorAll('[role=dialog],dialog').forEach(e=>e.remove());document.body.insertAdjacentHTML('beforeend',`" + c.html + "`);const nd=document.getElementById('nd');if(nd)nd.showModal();return 'built'})()"
			out := runSnippets(t, p, app, mu, html_, []string{load, build, sn})[2]
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("lacks %q in:\n%s", w, out)
				}
			}
			for _, w := range c.not {
				if strings.Contains(out, w) {
					t.Errorf("must not say %q in:\n%s", w, out)
				}
			}
		})
	}
}
