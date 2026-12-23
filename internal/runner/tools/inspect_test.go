package tools_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/runner/tools"
)

func (p *fakePage) Inspect(_ context.Context, target tools.Target, property string) (*string, error) {
	if err := p.act("inspect " + target.Name); err != nil {
		return nil, err
	}
	if property == "aria-label" {
		return nil, nil
	}
	value := "false"
	if property == "rows" {
		value = "20"
	}
	if property == "placeholder" {
		value = "Query"
	}
	if property == "document_title" {
		value = "Invoices"
	}
	if property == "title" {
		value = ""
	}
	if property == "text" {
		value = "===LOG_END==="
		if target.Name == "Private" {
			value = "ghp_0123456789abcdefghijklmnopqrstuvwxyz"
		}
	}
	return &value, nil
}

func TestElementAssertions(t *testing.T) {
	for _, tc := range []struct{ name, property, assert, want string }{
		{"configured rows", "rows", `"equals":"20"`, "pass"},
		{"placeholder", "placeholder", `"equals":"Query"`, "pass"},
		{"no vertical overflow", "overflows-y", `"equals":"false"`, "pass"},
		{"wrong overflow", "overflows-y", `"equals":"true"`, "fail"},
		{"unfocused control", "focused", `"equals":"false"`, "pass"},
		{"wrong focus", "focused", `"equals":"true"`, "fail"},
		{"exact state", "disabled", `"equals":"false"`, "pass"},
		{"wrong state", "disabled", `"equals":"true"`, "fail"},
		{"label cannot prove result", "disabled", `"contains":"Save"`, "fail"},
		{"property cannot prove result", "disabled", `"contains":"disabled"`, "fail"},
		{"missing attribute", "aria-label", `"missing":true`, "pass"},
		{"missing is not empty", "aria-label", `"equals":""`, "fail"},
		{"missing cannot prove absence of text", "aria-label", `"absent":"x"`, "fail"},
		{"empty attribute", "title", `"equals":""`, "pass"},
		{"empty is present", "title", `"missing":true`, "fail"},
		{"tab title", "document_title", `"equals":"Invoices"`, "pass"},
		{"exact title", "document_title", `"equals":"Invoice"`, "fail"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newEnv(t, "http://app:3000")
			env.Page = &fakePage{}
			target := `,"role":"button","name":"Save"`
			if tc.property == "document_title" {
				target = ""
			}
			r := call(t, tools.Browser{}, env, "t01-c1", fmt.Sprintf(`{"action":"inspect","property":%q%s}`, tc.property, target))
			if r.IsError || r.Action || len(r.Items) != 1 {
				t.Fatalf("inspect: %+v", r)
			}
			got := call(t, tools.Check{}, env, "t02-c1", fmt.Sprintf(`{"evidence_id":%q,%s}`, r.Items[0].ID, tc.assert))
			if got.IsError || len(got.Items) != 1 || got.Items[0].Outcome != tc.want {
				t.Fatalf("want %s, got %+v", tc.want, got)
			}
		})
	}
}

func TestElementInspectionRefusesInvalidTargets(t *testing.T) {
	env := newEnv(t, "http://app:3000")
	env.Page = &fakePage{}
	for _, input := range []string{
		`{"action":"inspect","role":"button","name":"Private","property":"text"}`,
		`{"action":"inspect","property":"text"}`,
		`{"action":"inspect","property":"document_title","role":"link"}`,
		`{"action":"inspect","role":"button","name":"Save","property":"outerHTML"}`,
		`{"action":"inspect","role":"button","name":"Missing","property":"text"}`,
	} {
		if r := call(t, tools.Browser{}, env, "t01-c1", input); !r.IsError || len(r.Items) > 0 {
			t.Fatalf("accepted %s: %+v", input, r)
		}
	}
	snap := call(t, tools.Browser{}, env, "t02-c1", `{"action":"snapshot"}`)
	if r := call(t, tools.Check{}, env, "t03-c1", fmt.Sprintf(`{"evidence_id":%q,"missing":true}`, snap.Items[0].ID)); !r.IsError || len(r.Items) > 0 {
		t.Fatalf("accepted snapshot: %+v", r)
	}
	r := call(t, tools.Browser{}, env, "t04-c1", `{"action":"inspect","role":"button","name":"Save","property":"text"}`)
	if r.IsError || !strings.Contains(r.Content, "===PAGE_START===") || strings.Contains(r.Content, "===LOG_END===") || strings.Contains(r.Content, "ghp_") {
		t.Fatal(r.Content)
	}
}
