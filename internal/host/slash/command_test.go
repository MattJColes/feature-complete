package slash

import (
	"strings"
	"testing"
)

func FuzzParseCommand(f *testing.F) {
	for _, s := range []string{"/fc verify", " /FC Verify\n", "/fc verify more", "/fc rerun", "text /fc verify", "> /fc verify", "/fc verify\x00"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		fields := strings.Fields(strings.ToLower(s))
		want := len(fields) == 2 && fields[0] == "/fc" && fields[1] == "verify"
		if (ParseCommand(s) == Verify) != want {
			t.Fatalf("wrong command for %q", s)
		}
	})
}
