package redact

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Placeholder replaces every redacted secret.
const Placeholder = "[REDACTED]"

// SDKPlaceholder lets an SDK initialise inside the sandbox without a credential.
const SDKPlaceholder = "fc-sandbox-placeholder-only"

// Redact returns text with known secret shapes replaced by Placeholder.
// extraSecrets are exact strings, such as the test users' passwords, that are
// replaced wherever they appear, before the patterns run. Empty strings are
// ignored.
func Redact(text string, extraSecrets []string) string {
	text = strings.ReplaceAll(text, SDKPlaceholder, Placeholder)
	text = redactExact(text, extraSecrets)
	text = redactPEM(text)
	for _, re := range simplePatterns() {
		if re.SubexpIndex("token") >= 0 {
			text = replaceGroup(re, text, "token")
		} else {
			text = re.ReplaceAllLiteralString(text, Placeholder)
		}
	}
	text = replaceGroup(reGenericAssignment, text, "secret")
	text = replaceGroup(reQuotedPassword, text, "dq", "sq")
	text = redactBarePasswords(text)
	text = replaceGroup(reAuthorization, text, "secret")
	text = replaceGroup(reURLCredential, text, "secret")
	text = replaceGroup(reAzureKey, text, "secret")
	return text
}

func redactExact(text string, secrets []string) string {
	var olds []string
	for _, s := range secrets {
		if s != "" {
			olds = append(olds, s)
		}
	}
	if len(olds) == 0 {
		return text
	}
	// Longest first, so a secret that contains another goes whole.
	slices.SortStableFunc(olds, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	pairs := make([]string, 0, 2*len(olds))
	for _, s := range olds {
		pairs = append(pairs, s, Placeholder)
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

// --- Python's \s and case folding ------------------------------------------

// pyWS is the body of a class matching Python's \s on str: every character
// for which str.isspace() is true. Go's \s is ASCII only and has no \v.
const pyWS = `\n\r` + horizontalWS
const horizontalWS = `\t\x0b\x0c\x1c-\x1f \x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`

// ciLetters is the body of a class matching what Python's (?i)[A-Za-z]
// matches: ASCII letters plus dotted and dotless i, long s and the Kelvin
// sign. Go's (?i) misses the two Turkish i forms.
const ciLetters = `A-Za-z\x{130}\x{131}\x{17f}\x{212a}`

// isPyWS reports whether r is whitespace to Python's \s.
func isPyWS(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// ci spells an ASCII word as a case-insensitive pattern the way Python's
// (?i) matches it.
func ci(word string) string {
	var b strings.Builder
	for _, r := range word {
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

// ciKey spells a compound key such as api[_\-]?key.
func ciKey(words ...string) string {
	parts := make([]string, len(words))
	for i, w := range words {
		parts[i] = ci(w)
	}
	return strings.Join(parts, `[_\-]?`)
}

func ciAny(words ...string) string {
	parts := make([]string, len(words))
	for i, w := range words {
		parts[i] = ci(w)
	}
	return "(?:" + strings.Join(parts, "|") + ")"
}

// Only indented or quoted values may follow a newline. A diff marker
// in column one belongs to the next line, not to the assignment.
const (
	valueGap      = `[` + horizontalWS + `]*(?:\r?\n[ \t]+)?`
	quotedGap     = `[` + horizontalWS + `]*(?:\r?\n(?:[` + horizontalWS + `]*\r?\n)*[ \t]*)?`
	keyTail       = `["']?\]?[` + pyWS + `]*(?:==|[:=])`
	optionalQuote = `(?:` + quotedGap + `["']|` + valueGap + `)`
)

// --- simple patterns: the whole match is replaced ----------------------------

var (
	reAWSKey       = regexp.MustCompile(`AKIA[0-9A-Z]{16}`)
	reOpenAIKey    = regexp.MustCompile(`sk-[A-Za-z0-9\-_]{20,}`)
	reGitHubToken  = regexp.MustCompile(`gh[pousrt]_[A-Za-z0-9]{20,}`)
	reGitHubPAT    = regexp.MustCompile(`github_pat_[A-Za-z0-9_]{22,}`)
	reSlackToken   = regexp.MustCompile(`xox[baprs]-[A-Za-z0-9\-]{10,}`)
	reGoogleAPIKey = regexp.MustCompile(`AIza[0-9A-Za-z\-_]{35}`)
	reStripeKey    = regexp.MustCompile(`sk_(?:live|test)_[A-Za-z0-9]{16,}`)
	reNPMToken     = regexp.MustCompile(`npm_[A-Za-z0-9]{36,}`)
	rePyPIToken    = regexp.MustCompile(`pypi-[A-Za-z0-9_-]{16,}`)
	reGitLabPAT    = regexp.MustCompile(`glpat-[A-Za-z0-9_\-]{20,}`)

	// JWE then JWT. Python's (?<![A-Za-z0-9_-]) lookbehind becomes a consumed
	// prefix: the start of the text or one character outside the token set.
	// Only the token group is replaced, so the prefix stays.
	reJWE = regexp.MustCompile(`(?:^|[^A-Za-z0-9_-])(?P<token>eyJ[A-Za-z0-9_-]{8,}(?:\.[A-Za-z0-9_-]{8,}){4})`)
	reJWT = regexp.MustCompile(`(?:^|[^A-Za-z0-9_-])(?P<token>eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,})`)
)

// simplePatterns runs in lgtmaybe's _SIMPLE_PATTERNS order. The JWE and JWT
// patterns replace only their token group, which leaves the prefix that stands
// in for the lookbehind.
func simplePatterns() []*regexp.Regexp {
	return []*regexp.Regexp{
		reAWSKey, reOpenAIKey, reGitHubToken, reGitHubPAT, reSlackToken, reGoogleAPIKey, reStripeKey,
		reJWE, reJWT, reNPMToken, rePyPIToken, reGitLabPAT,
	}
}

// --- value patterns: only the secret group is replaced -----------------------

var (
	// Generic high-entropy assignments: api_key = "...", token: ... (16+).
	reGenericAssignment = regexp.MustCompile(
		`(?:` + strings.Join([]string{
			ciKey("api", "key"), ciKey("api", "secret"), ciKey("secret", "access", "key"),
			ciKey("session", "token"), ciKey("access", "token"), ciKey("secret", "key"),
			ciKey("client", "secret"), ciKey("private", "key"), ci("token"), ci("secret"),
		}, "|") + `)` + keyTail + optionalQuote +
			`(?P<secret>[A-Za-z0-9\-_/+=` + ciLetters + `]{16,})["']?`,
	)

	// Quoted password literals. Python's (?P<q>["'])...(?P=q) backreference
	// becomes one branch per quote; the value class excludes both quotes, so
	// the two forms match the same text.
	reQuotedPassword = regexp.MustCompile(
		ciAny("password", "passwd", "passphrase", "pwd") + keyTail + quotedGap +
			`(?:"(?P<dq>(?:[^"'\r\n\\]|\\[^\r\n]){4,})"|'(?P<sq>(?:[^"'\r\n\\]|\\[^\r\n]){4,})')`,
	)

	// Authorization headers carrying a Bearer or Basic credential.
	reAuthorization = regexp.MustCompile(
		`["']?` + ci("authorization") + keyTail + optionalQuote + ciAny("bearer", "basic") +
			`(?:[` + horizontalWS + `]+|[` + horizontalWS + `]*\r?\n[ \t]+)(?P<secret>[A-Za-z0-9\-._~+/=` + ciLetters + `]{16,})`,
	)

	// Credentials in connection-string URLs: scheme://user:secret@host.
	reURLCredential = regexp.MustCompile(
		`[` + ciLetters + `][` + ciLetters + `0-9+.\-]{0,31}://[^:/?#` + pyWS + `]+:` +
			`(?P<secret>[^@/?#` + pyWS + `]{4,})@`,
	)

	// Azure storage and Cosmos keys: AccountKey=<base64>.
	reAzureKey = regexp.MustCompile(
		`(?:` + ci("Account") + `|` + ci("Shared") + `(?:` + ci("Access") + `)?)` + ci("Key") +
			`[` + pyWS + `]*=` + valueGap + `(?P<secret>[A-Za-z0-9/+` + ciLetters + `]{32,}={0,2})`,
	)

	// The key of an unquoted password; redactBarePasswords scans the rest.
	reBarePasswordKey = regexp.MustCompile(ciAny("password", "passwd", "pwd") + keyTail + valueGap)
	reTrailingKey     = regexp.MustCompile(ciAny("password", "passwd", "pwd") + `\]?(?:==|[:=])?$`)

	// The value shape that lgtmaybe's guard treats as a reference to another
	// password variable, such as user.password or hashed_password.
	reBarePasswordReference = regexp.MustCompile(
		`^(?:[` + guardClass + `]*[._])?` + ciAny("password", "passwd", "pwd") +
			`(?:[._][` + guardClass + `]*)?$`,
	)
)

const guardClass = `A-Za-z0-9_.` + `\x{130}\x{131}\x{17f}\x{212a}`

// replaceGroup replaces the first participating named group of every match
// with Placeholder and keeps the rest of the match, as lgtmaybe's
// _replace_value does.
func replaceGroup(re *regexp.Regexp, text string, groups ...string) string {
	idx := make([]int, 0, len(groups))
	for _, g := range groups {
		idx = append(idx, re.SubexpIndex(g))
	}
	matches := re.FindAllStringSubmatchIndex(text, -1)
	if matches == nil {
		return text
	}
	var b strings.Builder
	last := 0
	for _, m := range matches {
		for _, g := range idx {
			start, end := m[2*g], m[2*g+1]
			if start < 0 {
				continue
			}
			b.WriteString(text[last:start])
			b.WriteString(Placeholder)
			last = end
			break
		}
	}
	b.WriteString(text[last:])
	return b.String()
}

// --- unquoted connection-string passwords -----------------------------------

// Skip rejected runs in one pass, retaining a trailing key that may
// introduce a separate value after the delimiter.
func redactBarePasswords(text string) string {
	var b strings.Builder
	last, pos := 0, 0
	for pos < len(text) {
		loc := reBarePasswordKey.FindStringIndex(text[pos:])
		if loc == nil {
			break
		}
		start := pos + loc[1]
		end := strings.IndexFunc(text[start:], isDelimiter)
		if end < 0 {
			end = len(text)
		} else {
			end += start
		}
		pos = end
		if !bareSecret(text[start:end]) {
			// Python retries == as a single = when the second = is part of the value.
			if strings.HasSuffix(text[:start], "==") && bareSecret(text[start-1:end]) {
				start--
			} else {
				if key := reTrailingKey.FindStringIndex(text[start:end]); key != nil {
					pos = start + key[0]
				}
				continue
			}
		}
		b.WriteString(text[last:start])
		b.WriteString(Placeholder)
		last = end
	}
	if last == 0 {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

func bareSecret(value string) bool {
	last, _ := utf8.DecodeLastRuneInString(value)
	return !strings.ContainsRune("()[]", last) && utf8.RuneCountInString(value) >= 4 && !reBarePasswordReference.MatchString(value)
}

func isDelimiter(r rune) bool {
	return r == ';' || r == '"' || r == '\'' || isPyWS(r)
}
