package contract_test

import (
	"encoding/json"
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
