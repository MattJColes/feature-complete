package sandbox

import (
	"encoding/json"
	"testing"
)

func TestTheMutationModelTakesTheNetworkAway(t *testing.T) {
	frozen := []byte(`{"name":"p","services":{
		"tests":{"image":"x","networks":{"p-run":{}},"depends_on":{"db":{}},"read_only":true,"cap_drop":["ALL"],
			"volumes":[{"type":"tmpfs","target":"/gotmp"}]},
		"db":{"image":"postgres","networks":{"p-run":{}}}},
		"networks":{"p-run":{"internal":true}}}`)
	out, err := mutationModel(frozen, "tests", "fc-mutation-tools-1", "p-mutation")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Services map[string]map[string]any `json:"services"`
		Volumes  map[string]map[string]any `json:"volumes"`
	}
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	svc := m.Services["tests"]
	if svc["network_mode"] != "none" || svc["networks"] != nil || svc["depends_on"] != nil {
		t.Errorf("service = %v, want no network and no dependencies", svc)
	}
	if svc["read_only"] != true || svc["cap_drop"] == nil {
		t.Errorf("service = %v, lost its hardening", svc)
	}
	vols, _ := svc["volumes"].([]any)
	if len(vols) != 3 {
		t.Fatalf("volumes = %v, want the tmpfs, the tools and the tree", vols)
	}
	tools := vols[1].(map[string]any)
	if tools["source"] != "fc-mutation-tools-1" || tools["target"] != ToolsDir || tools["read_only"] != true {
		t.Errorf("tools mount = %v", tools)
	}
	if tree := vols[2].(map[string]any); tree["source"] != "p-mutation" || tree["target"] != MutationDir || tree["read_only"] != nil {
		t.Errorf("tree mount = %v", tree)
	}
	for _, v := range []string{"fc-mutation-tools-1", "p-mutation"} {
		if m.Volumes[v]["external"] != true {
			t.Errorf("volume %s is not external: %v", v, m.Volumes[v])
		}
	}
	if _, err := mutationModel(frozen, "missing", "a", "b"); err == nil {
		t.Error("a missing service was accepted")
	}
}
