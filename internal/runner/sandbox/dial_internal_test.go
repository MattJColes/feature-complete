package sandbox

import "testing"

func TestRunNetworkAddr(t *testing.T) {
	for in, want := range map[string]string{
		"172.18.0.3\n": "172.18.0.3:8080",
		"fd00::3":      "[fd00::3]:8080",
		"":             "",
		"  ":           "",
		"0.0.0.0":      "",
		"127.0.0.1":    "",
		"<no value>":   "",
	} {
		got, err := runNetworkAddr(in, "8080")
		if got != want || (want == "") != (err != nil) {
			t.Errorf("runNetworkAddr(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}
