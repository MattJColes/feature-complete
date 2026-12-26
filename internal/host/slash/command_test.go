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

func TestCriteriaListMustBeCompleteAndNumbered(t *testing.T) {
	const first = "1. [api] Given orders | When I export | Then I get a CSV"
	const next = "2. [ui] Given a CSV | When I upload | Then the orders appear"
	for _, tc := range []struct {
		list  string
		valid bool
	}{
		{first, true},
		{first + "\r\n" + next + "\r\n", true},
		{"1. [cli] Given a file | When I run import | Then it exits 0", true},
		{"", false}, {next, false}, {first + "\n" + first, false}, {first + "\n\n" + next, false},
		{first + "\n/fc verify", false}, {first + "\nextra", false}, {first + "\x00", false},
		{"1. [job] Given a | When b | Then c", false},
		{"1. [api] Given a | When   | Then c", false},
		{"1. [api] Given a | When b | Then c | Then d", false},
	} {
		body := "/fc criteria\r\n" + tc.list
		if ParseCommand(body) != Criteria || ValidCriteria(body) != tc.valid {
			t.Errorf("criteria list %q expected validity %t", tc.list, tc.valid)
		}
	}
}
