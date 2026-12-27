package contract

// Surface is how a criterion is exercised.
type Surface string

// The surfaces a criterion can target.
const (
	SurfaceUI  Surface = "ui"
	SurfaceAPI Surface = "api"
	SurfaceCLI Surface = "cli"
)

// Expectation records the outcome requested before any observations exist.
type Expectation struct {
	ExitCode int     `json:"exit_code,omitempty"`
	Method   string  `json:"method,omitempty"`
	Path     string  `json:"path,omitempty"`
	Role     string  `json:"role,omitempty"`
	Name     string  `json:"name,omitempty"`
	Property string  `json:"property,omitempty"`
	Kind     string  `json:"kind"`
	Contains string  `json:"contains,omitempty"`
	Absent   string  `json:"absent,omitempty"`
	Status   *int    `json:"status,omitempty"`
	Equals   *string `json:"equals,omitempty"`
	PageURL  string  `json:"page_url,omitempty"`
}

// Criterion is one numbered Given/When/Then acceptance criterion
// (schemas/criterion.schema.json).
type Criterion struct {
	ID       string       `json:"id"`
	Number   int          `json:"number"`
	Given    string       `json:"given"`
	When     string       `json:"when"`
	Then     string       `json:"then"`
	Expected *Expectation `json:"expected,omitempty"`
	Surface  Surface      `json:"surface"`
	// Risk is low, medium or high.
	Risk string `json:"risk"`
	// Source is stated (the pull request says it, Quote holds the words) or
	// assumed (inferred from the diff).
	Source         string `json:"source"`
	Quote          string `json:"quote,omitempty"`
	Route          string `json:"route,omitempty"`
	Role           string `json:"role,omitempty"`
	EditedByAuthor *bool  `json:"edited_by_author,omitempty"`
}
