package slash

import "strings"

// Command names the supported pull request commands.
type Command uint8

// Ignore unrecognised comments. Verify requests a writer-approved run.
const (
	Ignore Command = iota
	Verify
)

// ParseCommand accepts a command only when it occupies the entire comment.
func ParseCommand(body string) Command {
	fields := strings.Fields(strings.ToLower(body))
	if len(fields) == 2 && fields[0] == "/fc" && fields[1] == "verify" {
		return Verify
	}
	return Ignore
}
