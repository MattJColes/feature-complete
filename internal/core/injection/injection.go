package injection

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Family names one kind of untrusted text. Each gets its own markers, so text
// of one kind can neither close its own block nor pose as another.
type Family string

// The registered families. A new kind of untrusted block gets a new family
// here, and the forged-marker table test covers it at once.
const (
	// Intent is the pull request's title, description and commit messages.
	Intent Family = "INTENT"
	// Diff is the pull request's diff.
	Diff Family = "DIFF"
	// FeatureMap is the Feature Map, read from the base branch.
	FeatureMap Family = "FEATUREMAP"
	// Page is content read from the app's pages.
	Page Family = "PAGE"
	// Log is the app's logs and command output.
	Log Family = "LOG"
	// Tests is the pull request's tests and their output.
	Tests Family = "TESTS"
	// Leads is lgtmaybe findings passed in as leads.
	Leads Family = "LEADS"
	// Deps is the gateway's log of the app's outside calls: the requests
	// the app sent and the answers it got.
	Deps Family = "DEPS"
)

// Families returns every registered family, in a fixed order. Markers and
// Neutralise derive from this one list, so a family cannot be half
// registered: wrapped, but with markers that other blocks can forge.
func Families() []Family {
	return []Family{Intent, Diff, FeatureMap, Page, Log, Tests, Leads, Deps}
}

// Markers returns the start and end markers of a family, such as
// ===DIFF_START=== and ===DIFF_END===.
func Markers(f Family) (start, end string) {
	return "===" + string(f) + "_START===", "===" + string(f) + "_END==="
}

// Wrap returns text as a block of family f: its start marker, the neutralised
// text and its end marker, each on its own line. The text cannot close the
// block early or forge a block of any other family.
//
// Wrap panics if f is not registered, as a block with unregistered markers
// would be open to forgery.
func Wrap(f Family, text string) string {
	if !slices.Contains(Families(), f) {
		panic("injection: unregistered marker family " + string(f))
	}
	start, end := Markers(f)
	return start + "\n" + Neutralise(text) + "\n" + end
}

// Neutralise defangs every forged marker token of every family in text by
// swapping its underscore for a hyphen: DIFF_END becomes DIFF-END. The text
// stays readable to the model as data, but no longer holds a marker.
//
// Matching ignores case the way Python's re.IGNORECASE does, so Diff_End and
// DıFF_END are defanged too, and the rest of the match keeps its case.
func Neutralise(text string) string {
	return reMarker.ReplaceAllStringFunc(text, func(m string) string {
		return strings.ReplaceAll(m, "_", "-")
	})
}

// reMarker matches any family's start or end token, without the equals signs,
// in Families order as lgtmaybe's pattern is.
var reMarker = regexp.MustCompile(markerPattern())

func markerPattern() string {
	var alts []string
	for _, f := range Families() {
		for _, side := range []string{"START", "END"} {
			alts = append(alts, foldCase(string(f)+"_"+side))
		}
	}
	return strings.Join(alts, "|")
}

// foldCase spells an ASCII token as a pattern that matches it the way
// Python's re.IGNORECASE does. Go's (?i) misses two of Python's folds, dotted
// and dotless i, so each letter becomes an explicit class: i also matches İ
// and ı, k matches the Kelvin sign and s matches long s.
func foldCase(token string) string {
	var b strings.Builder
	for _, r := range token {
		lower := unicode.ToLower(r)
		if lower < 'a' || lower > 'z' {
			b.WriteString(regexp.QuoteMeta(string(r)))
			continue
		}
		b.WriteString("[" + string(lower) + string(unicode.ToUpper(lower)))
		switch lower {
		case 'i':
			b.WriteString(`\x{130}\x{131}`)
		case 'k':
			b.WriteString(`\x{212a}`)
		case 's':
			b.WriteString(`\x{17f}`)
		}
		b.WriteString("]")
	}
	return b.String()
}
