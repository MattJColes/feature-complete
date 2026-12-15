package sandbox

import "fmt"

// Boot step names, as a boot_failed result names them.
const (
	StepBuild  = "build"
	StepStart  = "start"
	StepHealth = "health"
	// StepTests is tests.command, for the test audit.
	StepTests = "tests"
)

// StepSetup names the setup command at index i, as in setup[1].
func StepSetup(i int) string { return fmt.Sprintf("setup[%d]", i) }
