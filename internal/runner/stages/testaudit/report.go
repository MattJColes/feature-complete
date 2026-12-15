package testaudit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"strings"
)

// The report formats the audit reads from a test command's output.
const (
	FormatGoTestJSON = "go_test_json"
	FormatJUnit      = "junit"
)

// Outcome is how one test case ended.
type Outcome string

// The outcomes, from least to most telling: a pass says more than a skip,
// and a failure more than either.
const (
	Skipped Outcome = "skipped"
	Passed  Outcome = "passed"
	Failed  Outcome = "failed"
)

func (o Outcome) rank() int {
	switch o {
	case Failed:
		return 2
	case Passed:
		return 1
	default:
		return 0
	}
}

// Case is one test case in a report.
type Case struct {
	// Package is a Go test's import path.
	Package string
	// File is the JUnit file attribute, when the runner writes one.
	File string
	// Class is the JUnit classname.
	Class   string
	Name    string
	Outcome Outcome
}

// Report is what a test command said about its cases. Format is empty when
// the output held no report the audit can read.
type Report struct {
	Format string
	Cases  []Case
	// BuildFailed names the Go packages whose tests did not compile.
	BuildFailed []string
	// Raw is the report itself, without the output around it.
	Raw []byte
}

// ParseReport reads the test report from a command's output: `go test -json`
// events or a JUnit XML document. Lines around the report, such as Docker
// Compose's own output, are skipped. The output is untrusted; anything the
// audit cannot read is left out, never guessed at.
func ParseReport(output []byte) Report {
	if r := parseGoJSON(output); r.Format != "" {
		return r
	}
	return parseJUnit(output)
}

// goEvent is one `go test -json` event.
type goEvent struct {
	Action      string
	Package     string
	Test        string
	FailedBuild string
}

func parseGoJSON(output []byte) Report {
	var r Report
	index := map[Case]int{}
	sc := bufio.NewScanner(bytes.NewReader(output))
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if !bytes.HasPrefix(line, []byte("{")) {
			continue
		}
		var ev goEvent
		if json.Unmarshal(line, &ev) != nil || ev.Package == "" {
			continue
		}
		r.Format = FormatGoTestJSON
		r.Raw = append(append(r.Raw, line...), '\n')
		if ev.Test == "" {
			if ev.Action == "fail" && ev.FailedBuild != "" {
				r.BuildFailed = append(r.BuildFailed, ev.Package)
			}
			continue
		}
		if strings.Contains(ev.Test, "/") {
			continue
		}
		var o Outcome
		switch ev.Action {
		case "pass":
			o = Passed
		case "fail":
			o = Failed
		case "skip":
			o = Skipped
		default:
			continue
		}
		r.add(index, Case{Package: ev.Package, Name: ev.Test}, o)
	}
	return r
}

// add records a case, keeping the most telling outcome when it repeats.
func (r *Report) add(index map[Case]int, key Case, o Outcome) {
	if i, ok := index[key]; ok {
		if o.rank() > r.Cases[i].Outcome.rank() {
			r.Cases[i].Outcome = o
		}
		return
	}
	index[key] = len(r.Cases)
	key.Outcome = o
	r.Cases = append(r.Cases, key)
}

// junitSuite is a JUnit testsuite; testsuites nest them.
type junitSuite struct {
	Suites []junitSuite `xml:"testsuite"`
	Cases  []junitCase  `xml:"testcase"`
}

type junitCase struct {
	File    string    `xml:"file,attr"`
	Class   string    `xml:"classname,attr"`
	Name    string    `xml:"name,attr"`
	Failure *struct{} `xml:"failure"`
	Error   *struct{} `xml:"error"`
	Skipped *struct{} `xml:"skipped"`
}

func parseJUnit(output []byte) Report {
	start := bytes.Index(output, []byte("<?xml"))
	if start < 0 {
		start = bytes.Index(output, []byte("<testsuite"))
	}
	if start < 0 {
		return Report{}
	}
	var doc junitSuite
	dec := xml.NewDecoder(bytes.NewReader(output[start:]))
	if dec.Decode(&doc) != nil {
		return Report{}
	}
	r := Report{Format: FormatJUnit, Raw: output[start : start+int(dec.InputOffset())]}
	index := map[Case]int{}
	var walk func(s junitSuite)
	walk = func(s junitSuite) {
		for _, c := range s.Cases {
			o := Passed
			switch {
			case c.Failure != nil || c.Error != nil:
				o = Failed
			case c.Skipped != nil:
				o = Skipped
			}
			r.add(index, Case{File: c.File, Class: c.Class, Name: c.Name}, o)
		}
		for _, sub := range s.Suites {
			walk(sub)
		}
	}
	walk(doc)
	return r
}
