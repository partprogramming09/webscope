package code

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestHelpListsEveryActionAndSaysWhenToUseThePlaybook(t *testing.T) {
	out, err := code(t, codeSetup(t), "help", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range codeActions {
		if !strings.Contains(out, a) {
			t.Errorf("help does not name the action %q:\n%s", a, out)
		}
	}
	for _, want := range []string{"migration", "parity", "legacy"} {
		if !strings.Contains(out, want) {
			t.Errorf("help must say when to ask for the migration playbook (lacks %q):\n%s", want, out)
		}
	}
}

func TestEveryActionOfTheListIsKnownToTheDispatcher(t *testing.T) {
	c := codeSetup(t)
	for _, a := range codeActions {
		if _, err := code(t, c, a, map[string]any{}); err != nil && strings.Contains(err.Error(), "unknown action") {
			t.Errorf("%q is listed but the dispatcher does not know it: %v", a, err)
		}
	}
}

func TestMigrationPlaybookOnlyNamesActionsThatExist(t *testing.T) {
	out, err := code(t, codeSetup(t), "help", map[string]any{"topic": "migration"})
	if err != nil {
		t.Fatal(err)
	}
	pageActions := []string{"load", "state", "read", "fill", "click", "press", "payloads", "simulate", "audit", "shape", "parity", "help"}
	for _, m := range regexp.MustCompile("`?\\b(code|page) ([a-z_]+)").FindAllStringSubmatch(out, -1) {
		known := codeActions
		if m[1] == "page" {
			known = pageActions
		}
		if !slices.Contains(known, m[2]) {
			t.Errorf("the playbook names %s %s, which is not an action", m[1], m[2])
		}
	}
	for _, want := range []string{"code flows", "code legacy", "page shape", "page parity", "code rows", "code cases", "code snap_diff", "ZZ_"} {
		if !strings.Contains(out, want) {
			t.Errorf("the playbook lacks %q:\n%s", want, out)
		}
	}
	if len(out) > 4000 {
		t.Errorf("the playbook is %d bytes; keep it under 4000 so it costs little to read", len(out))
	}
}

func TestHelpRefusesAnUnknownTopicAndListsTheKnownOnes(t *testing.T) {
	_, err := code(t, codeSetup(t), "help", map[string]any{"topic": "nope"})
	if err == nil {
		t.Fatal("want error for unknown topic")
	}
	for _, topic := range []string{"migration", "debug", "audit", "db", "security"} {
		if !strings.Contains(err.Error(), topic) {
			t.Errorf("an unknown topic must list %q, got %v", topic, err)
		}
	}
}

func TestEveryCodeHelpTopicExistsIsShortAndOnlyNamesRealActions(t *testing.T) {
	c := codeSetup(t)
	index, err := code(t, c, "help", nil)
	if err != nil {
		t.Fatal(err)
	}
	pageActions := []string{"load", "state", "find", "read", "fill", "click", "press", "options", "open", "batch", "upload", "result", "payloads", "simulate", "audit", "frame", "shape", "parity", "download", "verify", "help"}
	re := regexp.MustCompile("`?\\b(code|page) ([a-z_]+)")
	for _, topic := range []string{"migration", "debug", "audit", "db", "security"} {
		if !strings.Contains(index, topic) {
			t.Errorf("code(help) index does not list topic %q:\n%s", topic, index)
		}
		out, err := code(t, c, "help", map[string]any{"topic": topic})
		if err != nil {
			t.Fatalf("topic %q failed: %v", topic, err)
		}
		if len(out) == 0 || len(out) > 4000 {
			t.Errorf("topic %q is %d bytes; keep it non-empty and under 4000", topic, len(out))
		}
		for _, m := range re.FindAllStringSubmatch(out, -1) {
			known := codeActions
			if m[1] == "page" {
				known = pageActions
			}
			if !slices.Contains(known, m[2]) {
				t.Errorf("topic %q names %s %s, which is not a known action", topic, m[1], m[2])
			}
		}
	}
}

func TestAMissingTableWithoutATenantSaysToPassOne(t *testing.T) {
	err := withTenantHint(errors.New("Error 1146 (42S02): Table 'acme.app_x' doesn't exist"), map[string]any{})
	if !strings.Contains(err.Error(), "pass tenant") {
		t.Errorf("want a hint to pass tenant: %v", err)
	}
	if err := withTenantHint(errors.New("Error 1146 (42S02): Table"), map[string]any{"tenant": "demo"}); strings.Contains(err.Error(), "pass tenant") {
		t.Errorf("a call that named a tenant needs no hint: %v", err)
	}
	if withTenantHint(nil, nil) != nil {
		t.Error("no error stays no error")
	}
}

func TestHelpListsContract(t *testing.T) {
	out, _ := code(t, codeSetup(t), "help", nil)
	if !slices.Contains(codeActions, "contract") || !strings.Contains(out, "contract {endpoint, table?, tenant?, map?}") {
		t.Fatalf("contract must be listed and explained:\n%s", out)
	}
}
