package featuremap

import (
	"fmt"
	"slices"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// openingSections are the H2 sections every map opens with.
func openingSections() []string {
	return []string{"Baseline Preconditions", "Driving Conventions", "Proof and Skip Reporting"}
}

// entrySections are the four H3 sections of a feature entry, in order.
func entrySections() []string {
	return []string{"Sub-features", "How to Get to It (User POV)", "Driving It with feature-complete", "Gotchas"}
}

// WarningCode is the warning a run gives for each break of the feature
// entry contract.
const WarningCode = "feature_map_invalid"

// Problem is one break of the feature entry contract. Feature names the
// entry, or is empty for a problem with the map as a whole.
type Problem struct {
	Feature string
	Message string
}

// Warning is the run warning for p.
func (p Problem) Warning() contract.Warning {
	msg := "Feature Map: " + p.Message
	if p.Feature != "" {
		msg = fmt.Sprintf("Feature Map entry %q: %s", p.Feature, p.Message)
	}
	return contract.Warning{Code: WarningCode, Message: msg}
}

func (p Problem) String() string { return p.Warning().Message }

// heading is one H1, H2 or H3 outside a fenced code block.
type heading struct {
	level int
	title string
	// body is the text up to the next heading of any level.
	body string
}

func headings(md string) []heading {
	var out []heading
	fenced := false
	for line := range strings.Lines(md) {
		trimmed := strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(strings.TrimSpace(trimmed), "```") {
			fenced = !fenced
		}
		level := 0
		if !fenced {
			for _, l := range []int{1, 2, 3} {
				if strings.HasPrefix(trimmed, strings.Repeat("#", l)+" ") {
					level = l
				}
			}
		}
		if level > 0 {
			out = append(out, heading{level: level, title: strings.TrimSpace(trimmed[level+1:])})
			continue
		}
		if len(out) > 0 {
			out[len(out)-1].body += line
		}
	}
	return out
}

// Lint checks md against the feature entry contract: an H1, the three
// opening sections, and for each feature (an H2 with H3 sections) one
// paragraph, then exactly the four H3 sections in order, the third starting
// with Preconditions:. Each feature's breaks are one problem, so one
// missing section is one warning. An H2 with no H3 is a general section.
func Lint(md string) []Problem {
	if strings.TrimSpace(md) == "" {
		return []Problem{{Message: "the map is empty"}}
	}
	hs := headings(md)
	var problems []Problem
	first := strings.TrimSpace(md)
	if !strings.HasPrefix(first, "# ") {
		problems = append(problems, Problem{Message: "the map must start with an H1"})
	}
	var h2s []string
	for _, h := range hs {
		if h.level == 2 {
			h2s = append(h2s, h.title)
		}
	}
	for _, s := range openingSections() {
		if !slices.Contains(h2s, s) {
			problems = append(problems, Problem{Message: fmt.Sprintf("missing the %q section", s)})
		}
	}
	for i, h := range hs {
		if h.level != 2 {
			continue
		}
		var subs []heading
		for _, sub := range hs[i+1:] {
			if sub.level < 3 {
				break
			}
			subs = append(subs, sub)
		}
		if len(subs) == 0 {
			continue
		}
		if breaks := entryBreaks(h, subs); len(breaks) > 0 {
			problems = append(problems, Problem{Feature: h.title, Message: strings.Join(breaks, "; ")})
		}
	}
	return problems
}

// entryBreaks lists what is wrong with one feature entry.
func entryBreaks(h heading, subs []heading) []string {
	entrySections := entrySections()
	var breaks []string
	if strings.TrimSpace(h.body) == "" {
		breaks = append(breaks, "it needs one paragraph on what the user sees before its first H3")
	}
	var titles []string
	for _, s := range subs {
		titles = append(titles, s.title)
		if !slices.Contains(entrySections, s.title) {
			breaks = append(breaks, fmt.Sprintf("%q is not one of the four sections", s.title))
		}
	}
	for _, want := range entrySections {
		if !slices.Contains(titles, want) {
			breaks = append(breaks, fmt.Sprintf("missing %q", want))
		}
	}
	var known []string
	for _, t := range titles {
		if slices.Contains(entrySections, t) {
			known = append(known, t)
		}
	}
	if !inOrder(known) {
		breaks = append(breaks, "its sections are out of order; want "+strings.Join(entrySections, ", "))
	}
	for _, s := range subs {
		if s.title == entrySections[2] && !strings.HasPrefix(strings.TrimSpace(s.body), "Preconditions:") {
			breaks = append(breaks, fmt.Sprintf("%q must start with Preconditions:", s.title))
		}
	}
	return breaks
}

// inOrder reports whether titles follow the contract's order, each once.
func inOrder(titles []string) bool {
	last := -1
	for _, t := range titles {
		i := slices.Index(entrySections(), t)
		if i <= last {
			return false
		}
		last = i
	}
	return true
}
