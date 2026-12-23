package page

import (
	"strings"
	"testing"
)

// A click made by script reaches a control that a person's mouse cannot: the answer says so, and the click is made all the same.
func TestClickSaysWhenAnotherElementCoversTheControl(t *testing.T) {
	const over = `position:absolute;left:0;top:0;width:200px;height:40px`
	box := func(id, inner string) string {
		return `<div id=` + id + ` style="position:fixed;left:0;top:0;width:200px;height:40px;z-index:9;background:#fff">` + inner + `</div>`
	}
	const save = `<button id=g style="position:absolute;left:0;top:0;width:200px;height:40px" onclick="document.title='saved'">Save</button>`
	cases := []struct{ name, html, click, want string }{
		{"another button", box("c", save+`<button id=bot style="`+over+`">Assistant</button>`), "{text:'Save'}", `covered by <button#bot> "Assistant"`},
		{"an icon of another button", box("c", save+`<button id=bot style="`+over+`"><i style="display:block;width:200px;height:40px"></i>Assistant</button>`), "{text:'Save'}", `covered by <button#bot>`},
		{"a plain box", box("c", save+`<div id=veil style="`+over+`"></div>`), "{selector:'#g'}", `covered by <div#veil>`},
		{"an open dialog over the page", box("c", save) + `<div id=dlg role=dialog style="position:fixed;left:0;top:0;width:300px;height:200px;z-index:10;background:#fff">Sure?</div>`, "{selector:'#g'}", `covered by <div#dlg>`},

		{"nothing", box("c", save), "{text:'Save'}", ""},
		{"its own icon and text", box("c", `<button id=g style="`+over+`"><span style="display:block;width:190px;height:30px">Save</span></button>`), "{text:'Save'}", ""},
		{"a sibling inside the same button", box("c", `<button style="`+over+`"><span id=g style="`+over+`">Save</span><span style="`+over+`"></span></button>`), "{selector:'#g'}", ""},
		{"a layer that lets the mouse through", box("c", save+`<div style="`+over+`;pointer-events:none"></div>`), "{text:'Save'}", ""},
		{"a disabled button that ignores the mouse", box("c", `<button id=g disabled style="`+over+`;pointer-events:none">Save</button>`), "{text:'Save'}", ""},
		{"the label over its checkbox", box("c", `<input id=g type=checkbox style="`+over+`"><label for=g style="`+over+`">Agree</label>`), "{selector:'#g'}", ""},
		{"only a corner covered", box("c", save+`<div style="position:absolute;left:0;top:0;width:30px;height:40px"></div>`), "{text:'Save'}", ""},
		{"a button inside an open dialog", `<div role=dialog style="position:fixed;left:0;top:0;width:300px;height:200px;z-index:10;background:#fff">` + save + `</div>`, "{text:'Save'}", ""},
		{"a dialog that is closing", box("c", save) + `<div role=dialog style="position:fixed;left:0;top:0;width:300px;height:200px;z-index:10"><div class="fade-leave-from fade-leave-active" style="width:300px;height:200px"></div></div>`, "{text:'Save'}", ""},
		{"a menu still being drawn", `<div style="visibility:hidden;pointer-events:none;position:fixed;left:0;top:0;z-index:1"><button id=g style="width:200px;height:40px">Save</button></div>` + box("c", ""), "{selector:'#g'}", ""},
		{"a button below the window", `<button id=g style="position:absolute;top:5000px;width:200px;height:40px">Save</button>`, "{text:'Save'}", ""},
		{"a button half out of the window, behind a fixed bar", `<button id=g style="position:fixed;left:0;bottom:-30px;width:200px;height:40px">Save</button><div style="position:fixed;left:0;bottom:0;width:400px;height:20px;z-index:9;background:#eee"></div>`, "{text:'Save'}", ""},
		{"a row scrolled out of its list", box("c", `<div style="height:40px;overflow:auto"><div style="height:300px"></div><button id=g>Save</button></div>`) + `<div style="position:fixed;left:0;top:40px;width:400px;height:500px;z-index:9;background:#eee"></div>`, "{text:'Save'}", ""},
	}
	out, _ := runSteps(t, func(load string) []string {
		steps := []string{load}
		for _, c := range cases {
			steps = append(steps,
				"(document.title='',document.body.insertAdjacentHTML('beforeend',"+jsString("<div class=fx>"+c.html+"</div>")+"),'ok')",
				"window.__ws.click("+c.click+")",
				"(document.querySelectorAll('.fx').forEach(n=>n.remove()),document.title)")
		}
		return steps
	}, nil)
	for i, c := range cases {
		got, title := strings.SplitN(out[2+3*i], "\n", 2)[0], out[3+3*i]
		if !strings.HasPrefix(got, "clicked ") {
			t.Errorf("%s: the click is never refused: %q", c.name, got)
		}
		if c.want == "" && strings.Contains(got, "covered") {
			t.Errorf("%s: a false alarm: %q", c.name, got)
		}
		if c.want != "" && (!strings.Contains(got, c.want) || title != "saved") {
			t.Errorf("%s: want %q and the click made (title %q): %q", c.name, c.want, title, got)
		}
	}
}
