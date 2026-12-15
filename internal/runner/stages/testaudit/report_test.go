package testaudit_test

import (
	"os"
	"slices"
	"testing"

	"github.com/MattJColes/feature-complete/internal/runner/stages/testaudit"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestGoTestJSONGivesTopLevelCasesAndBuildFailures(t *testing.T) {
	r := testaudit.ParseReport(readFixture(t, "go-test.json"))
	if r.Format != testaudit.FormatGoTestJSON {
		t.Fatalf("Format = %q, want %q", r.Format, testaudit.FormatGoTestJSON)
	}
	want := []testaudit.Case{
		{Package: "example.com/gj/ok", Name: "TestPass", Outcome: testaudit.Passed},
		{Package: "example.com/gj/ok", Name: "TestFail", Outcome: testaudit.Failed},
		{Package: "example.com/gj/ok", Name: "TestSkip", Outcome: testaudit.Skipped},
	}
	if !slices.Equal(r.Cases, want) {
		t.Errorf("Cases = %+v, want %+v", r.Cases, want)
	}
	if !slices.Equal(r.BuildFailed, []string{"example.com/gj/bad"}) {
		t.Errorf("BuildFailed = %v, want [example.com/gj/bad]", r.BuildFailed)
	}
}

func TestARepeatedCaseKeepsItsWorstOutcome(t *testing.T) {
	out := `{"Action":"fail","Package":"p","Test":"TestA"}
{"Action":"pass","Package":"p","Test":"TestA"}
{"Action":"skip","Package":"p","Test":"TestB"}
{"Action":"pass","Package":"p","Test":"TestB"}
`
	r := testaudit.ParseReport([]byte(out))
	want := []testaudit.Case{
		{Package: "p", Name: "TestA", Outcome: testaudit.Failed},
		{Package: "p", Name: "TestB", Outcome: testaudit.Passed},
	}
	if !slices.Equal(r.Cases, want) {
		t.Fatalf("Cases = %+v, want %+v", r.Cases, want)
	}
}

func TestJUnitGivesCasesWithTheirFileOrClass(t *testing.T) {
	r := testaudit.ParseReport(append([]byte("tests-1 | collected 5 items\n"), readFixture(t, "pytest.xml")...))
	if r.Format != testaudit.FormatJUnit {
		t.Fatalf("Format = %q, want %q", r.Format, testaudit.FormatJUnit)
	}
	want := []testaudit.Case{
		{Class: "tests.test_export", Name: "test_headers", Outcome: testaudit.Passed},
		{Class: "tests.test_export.TestRows", Name: "test_rows", Outcome: testaudit.Failed},
		{Class: "tests.test_export", Name: "test_boom", Outcome: testaudit.Failed},
		{Class: "tests.test_export", Name: "test_later", Outcome: testaudit.Skipped},
		{File: "/app/web/export.test.ts", Class: "export", Name: "writes headers", Outcome: testaudit.Passed},
	}
	if !slices.Equal(r.Cases, want) {
		t.Errorf("Cases = %+v, want %+v", r.Cases, want)
	}
}

func TestABareTestsuiteIsJUnitToo(t *testing.T) {
	r := testaudit.ParseReport([]byte(`<testsuite><testcase classname="a" name="b"/></testsuite>`))
	if r.Format != testaudit.FormatJUnit || len(r.Cases) != 1 {
		t.Fatalf("report = %+v, want one JUnit case", r)
	}
}

func TestOutputWithoutAReportHasNoFormat(t *testing.T) {
	for _, out := range []string{"", "PASS\nok  \texample.com/app\t0.1s\n", `{"not":"a test event"}`, "<testsuite><broken"} {
		if r := testaudit.ParseReport([]byte(out)); r.Format != "" || len(r.Cases) != 0 {
			t.Errorf("ParseReport(%q) = %+v, want no report", out, r)
		}
	}
}
