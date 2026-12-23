package contract_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestSurfaceOnFollowsTheSchemaDefaults(t *testing.T) {
	cases := []struct {
		surfaces    string
		ui, api, cl bool
	}{
		{``, true, true, false},
		{`"surfaces": {}`, true, true, false},
		{`"surfaces": {"ui": false, "api": false, "cli": true}`, false, false, true},
		{`"surfaces": {"api": {"openapi": "openapi.yaml"}, "cli": {"container": "app"}}`, true, true, true},
		{`"surfaces": {"cli": false}`, true, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.surfaces, func(t *testing.T) {
			doc := `{"version": 1, "app": {"start": "s", "health": "h", "base_url": "b"}`
			if tc.surfaces != "" {
				doc += ", " + tc.surfaces
			}
			var m contract.Manifest
			if err := json.Unmarshal([]byte(doc+"}"), &m); err != nil {
				t.Fatal(err)
			}
			got := []bool{m.SurfaceOn(contract.SurfaceUI), m.SurfaceOn(contract.SurfaceAPI), m.SurfaceOn(contract.SurfaceCLI)}
			want := []bool{tc.ui, tc.api, tc.cl}
			for i := range got {
				if got[i] != want[i] {
					t.Errorf("ui, api, cli = %v, want %v", got, want)
					break
				}
			}
			if m.SurfaceOn("mobile") {
				t.Error("an unknown surface is never on")
			}
		})
	}
}

func TestViewportListDefaultsToDesktopAndMobile(t *testing.T) {
	var m contract.Manifest
	got := m.ViewportList()
	want := []contract.Viewport{{Name: "desktop", Width: 1280, Height: 800}, {Name: "mobile", Width: 390, Height: 844}}
	if !slices.Equal(got, want) {
		t.Errorf("default viewports = %+v, want %+v", got, want)
	}
	m.Viewports = []contract.Viewport{{Name: "tablet", Width: 820, Height: 1180}}
	if got := m.ViewportList(); !slices.Equal(got, m.Viewports) {
		t.Errorf("set viewports = %+v", got)
	}
}

func TestTheViewportDefaultMatchesTheSchema(t *testing.T) {
	raw, err := os.ReadFile("../../schemas/manifest.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Viewports struct {
				Default []contract.Viewport `json:"default"`
			} `json:"viewports"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	var m contract.Manifest
	if got := m.ViewportList(); !slices.Equal(got, schema.Properties.Viewports.Default) {
		t.Errorf("ViewportList() = %+v, the schema says %+v", got, schema.Properties.Viewports.Default)
	}
}

func TestCriterionLimitDefaultsToSerial(t *testing.T) {
	var m contract.Manifest
	if m.CriterionLimit() != 1 {
		t.Fatal("missing parallelism must keep a single app")
	}
	m.Parallelism = 4
	if m.CriterionLimit() != 4 {
		t.Fatal("explicit limit ignored")
	}
}
