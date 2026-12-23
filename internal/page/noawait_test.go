package page

import (
	"strings"
	"testing"
)

// Some browser tools evaluate an expression as a classic script, where a leading await is an error, and wait for the promise by themselves.
func TestAwaitFalseGivesAnExpressionThatAClassicScriptRuns(t *testing.T) {
	ask := func(p *Tool, action string, args map[string]any) string {
		t.Helper()
		s, err := askPage(t, p, action, args)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	const button = `<button id=g onclick="document.title='saved'">Save</button><input id=box name=await type=checkbox checked>`
	// indirect eval runs the text as a classic script
	run := func(s string) string {
		return "(async()=>{try{return await (0,eval)(" + jsString(s) + ")}catch(e){return 'threw '+e.name}})()"
	}
	out, _ := runStepsTool(t, func(p *Tool, _ string) []string {
		return []string{
			fixtureStep(button),
			run(ask(p, "click", map[string]any{"text": "Save"})),
			run(ask(p, "click", map[string]any{"text": "Save", "await": false})), // loads the helper by itself
			run(ask(p, "batch", map[string]any{"await": false, "steps": []any{map[string]any{"action": "read"}, map[string]any{"action": "find", "args": map[string]any{"text": "Save"}}}})),
			run(ask(p, "fill", map[string]any{"await": false, "fields": map[string]any{"await": false}})),
			"String(document.getElementById('box').checked)",
		}
	}, nil)
	if !strings.HasPrefix(out[1], "threw ") {
		t.Fatalf("the default snippet should not run as a classic script, so this test proves nothing: %q", out[1])
	}
	if !strings.HasPrefix(out[2], `clicked <button#g> "Save"`) {
		t.Errorf("click with await:false: %q", out[2])
	}
	if !strings.Contains(out[3], "2") || !strings.Contains(out[3], "Save") {
		t.Errorf("batch with await:false: %q", out[3])
	}
	if out[5] != "false" {
		t.Errorf("a field named await inside fields is still a field: %q, checked %s", out[4], out[5])
	}
}

func TestAwaitStaysUnlessItIsFalseAndNeverReachesTheAction(t *testing.T) {
	for _, c := range []struct {
		args  map[string]any
		await bool
	}{
		{nil, true}, {map[string]any{"await": true}, true}, {map[string]any{"await": false}, false}, {map[string]any{"await": "a text for a field"}, true},
	} {
		p := testPage(t, appOrigin)
		got, err := askPage(t, p, "state", c.args)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(got, "await") != c.await {
			t.Errorf("%v: %.60q", c.args, got)
		}
		if _, isBool := c.args["await"].(bool); isBool && strings.Contains(got, `"await"`) {
			t.Errorf("%v: the option went on to the action: %q", c.args, got)
		}
	}
}
