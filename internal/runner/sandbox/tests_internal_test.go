package sandbox

import "testing"

func TestCappedKeepsTheStartAndSaysItCut(t *testing.T) {
	c := &capped{max: 8}
	for _, p := range []string{"abc", "defg", "hij", "kl"} {
		if n, err := c.Write([]byte(p)); n != len(p) || err != nil {
			t.Fatalf("Write(%q) = %d, %v, want all of it taken", p, n, err)
		}
	}
	if got := c.buf.String(); got != "abcdefgh" || !c.truncated {
		t.Fatalf("kept %q, truncated %v, want the first 8 bytes and a cut", got, c.truncated)
	}

	over := &capped{max: 4}
	_, _ = over.Write([]byte("abcde"))
	if got := over.buf.String(); got != "abcd" || !over.truncated {
		t.Errorf("kept %q, truncated %v, want one byte over the cap cut", got, over.truncated)
	}

	whole := &capped{max: 8}
	_, _ = whole.Write([]byte("abcdefgh"))
	if whole.truncated {
		t.Error("output of exactly the cap was marked cut")
	}
}
