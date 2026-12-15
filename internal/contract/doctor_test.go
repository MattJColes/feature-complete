package contract_test

import (
	"encoding/json"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestDoctorReportValidatesAndRefusesBadInput(t *testing.T) {
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	good := contract.DoctorReport{
		SchemaVersion: contract.DoctorSchemaVersion,
		Checks: []contract.DoctorCheck{
			{Name: "build", Status: contract.DoctorPass, Detail: "built"},
			{Name: "health", Status: contract.DoctorFail, Detail: "exit code 7", Fix: "check app.health"},
			{Name: "setup[0]", Status: contract.DoctorSkip, Detail: "not reached"},
		},
		Photos: []string{"photos/admin.png"},
	}
	raw, err := json.Marshal(good)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(contract.KindDoctorReport, raw); err != nil {
		t.Fatalf("a good report is refused: %v", err)
	}
	for name, doc := range map[string]string{
		"an unknown status": `{"schema_version": "1.0", "checks": [{"name": "build", "status": "ok", "detail": ""}], "photos": []}`,
		"no name":           `{"schema_version": "1.0", "checks": [{"name": "", "status": "pass", "detail": ""}], "photos": []}`,
		"a photo outside":   `{"schema_version": "1.0", "checks": [], "photos": ["../admin.png"]}`,
		"a photo not png":   `{"schema_version": "1.0", "checks": [], "photos": ["photos/admin.svg"]}`,
		"an unknown field":  `{"schema_version": "1.0", "checks": [], "photos": [], "extra": 1}`,
		"another version":   `{"schema_version": "2.0", "checks": [], "photos": []}`,
	} {
		if err := v.Validate(contract.KindDoctorReport, []byte(doc)); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}
