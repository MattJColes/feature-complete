package contract

// DoctorFile is where fc-runner doctor writes its report, in the folder
// fcx doctor passes with --output.
const DoctorFile = "doctor.json"

// DoctorSchemaVersion is the doctor report's schema_version.
const DoctorSchemaVersion = "1.0"

// The doctor check statuses. A skipped check neither passes nor fails.
const (
	DoctorPass = "pass"
	DoctorFail = "fail"
	DoctorSkip = "skip"
)

// DoctorReport is what fc-runner doctor found when it booted the app: one
// check per boot step, then login and one photo per role. It is checked
// against schemas/doctor-report.schema.json. It is local only: fcx prints it
// and never posts it.
type DoctorReport struct {
	SchemaVersion string        `json:"schema_version"`
	Checks        []DoctorCheck `json:"checks"`
	// Photos are slash paths relative to the output folder.
	Photos []string `json:"photos"`
}

// DoctorCheck is one check. Detail may quote the app's output, so it is
// untrusted text.
type DoctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}
