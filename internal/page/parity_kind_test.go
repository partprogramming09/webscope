package page

import (
	"strings"
	"testing"
)

func TestParityComparesTheKindOfFieldsWhoseNamesDifferOnlyInAccentsOrBrackets(t *testing.T) {
	p := testPage(t, appOrigin)
	if _, err := askPage(t, p, "load", nil); err != nil {
		t.Fatal(err)
	}
	rest := `"buttons":[],"columns":[],"tabs":[],"headings":[]}`
	postShape(t, p.base, p.token, "old", `{"fields":[{"l":"Descripción","t":"textarea"},{"l":"Oficina[]","t":"select-one"},{"l":"Valor","t":"text"},{"l":"Valor","t":"checkbox"}],`+rest)
	postShape(t, p.base, p.token, "new", `{"fields":[{"l":"DESCRIPCION","t":"text"},{"l":"oficina","t":"select-one"},{"l":"Valor","t":"checkbox"},{"l":"Valor","t":"text"}],`+rest)
	out, err := askPage(t, p, "parity", map[string]any{"a": "old", "b": "new"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "field Descripción: textarea → text") {
		t.Errorf("the kind changed:\n%s", out)
	}
	if strings.Contains(out, "Valor") || strings.Contains(strings.ToLower(out), "oficina") {
		t.Errorf("the same kinds in another order are equal:\n%s", out)
	}
}
