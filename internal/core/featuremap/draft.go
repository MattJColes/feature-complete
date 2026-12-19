package featuremap

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	hexID     = regexp.MustCompile(`^[0-9a-fA-F-]{8,}$`)
	slugBreak = regexp.MustCompile(`[^a-z0-9]+`)
)

// Crawl is what fcx map init saw: each page it opened, by first visit, and
// the links it chose not to follow.
type Crawl struct {
	// Roles are the roles it crawled as; empty means logged out.
	Roles []string
	Pages []Page
	// Skipped are links it found and did not follow, such as sign out.
	Skipped []Link
}

// Page is one page the crawl opened. Every string in it came from the app,
// so the draft treats it as text.
type Page struct {
	Path    string
	Title   string
	Heading string
	// Roles are the roles that reached the page.
	Roles []string
	Links []Link
	Forms []Form
}

// Link is a same-origin link: its text and the path it goes to.
type Link struct {
	Text string
	Path string
}

// Form is a form the crawl recorded and never submitted.
type Form struct {
	Method string
	Action string
	// Submit are the labels of its submit buttons.
	Submit []string
	// Fields are the labels or names of its inputs.
	Fields []string
}

// GroupKey is the page group a path belongs to: the path with each ID
// segment, a number or a long hex or UUID-like string, replaced by :id.
func GroupKey(path string) string {
	segs := strings.Split(strings.Trim(path, "/"), "/")
	if len(segs) == 1 && segs[0] == "" {
		return "/"
	}
	for i, s := range segs {
		if isID(s) {
			segs[i] = ":id"
		}
	}
	return "/" + strings.Join(segs, "/")
}

func isID(s string) bool {
	if s == "" {
		return false
	}
	if strings.Trim(s, "0123456789") == "" {
		return true
	}
	return hexID.MatchString(s) && strings.ContainsAny(s, "0123456789")
}

// group is the pages of one page group, in crawl order.
type group struct {
	key   string
	title string
	pages []Page
}

// Draft writes a Feature Map from a crawl: the three opening sections, then
// one feature entry per page group, in the order the crawl first reached
// each. What the crawl could not tell is marked TODO. Page text is cleaned
// to one line with no backticks, so it cannot add structure to the map.
func Draft(c Crawl) string {
	groups := groupPages(c.Pages)
	var b strings.Builder
	b.WriteString("# Feature Map\n\n")
	fmt.Fprintf(&b, "Drafted by `fcx map init` from %d %s, crawled as %s. Edit every TODO, then check the map with\n`fcx map lint`.",
		len(c.Pages), plural(len(c.Pages), "page", "pages"), roleList(c.Roles, "a logged-out visitor"))
	if len(c.Skipped) > 0 {
		var skipped []string
		for _, l := range c.Skipped {
			skipped = append(skipped, fmt.Sprintf("`%s` (`%s`)", clean(l.Text), clean(l.Path)))
		}
		b.WriteString(" Skipped while crawling: " + strings.Join(skipped, ", ") + ".")
	}
	b.WriteString("\n\n## Baseline Preconditions\n\n")
	b.WriteString("- TODO: the state every recipe starts from, such as seed data and flags.\n")
	if len(c.Roles) > 0 {
		b.WriteString("- Test users from the manifest: " + roleList(c.Roles, "") + ".\n")
	}
	b.WriteString("\n## Driving Conventions\n\n")
	b.WriteString("- Find elements by ARIA role and accessible name, never by CSS class or\n  position.\n")
	b.WriteString("- Browser actions go through the `browser` tool, API calls through the `http`\n  tool.\n")
	b.WriteString("- TODO: anything else the agent should always do.\n")
	b.WriteString("\n## Proof and Skip Reporting\n\n")
	b.WriteString("- UI proof: a photo after the last action, and the attempt's video or trace.\n")
	b.WriteString("- API proof: the request and response in the network log.\n")
	b.WriteString("- TODO: what a change to stored data needs as proof.\n")
	if len(groups) == 0 {
		b.WriteString("\nTODO: the crawl reached no pages. Check the manifest's `base_url` and login.\n")
	}
	incoming := incomingLinks(groups)
	for _, g := range groups {
		writeEntry(&b, g, incoming[g.key])
	}
	return b.String()
}

// incomingLinks lists, for each group, the links into it from other
// groups' pages, once each, in crawl order.
func incomingLinks(groups []group) map[string][]string {
	out := map[string][]string{}
	seen := map[string]bool{}
	for _, g := range groups {
		for _, p := range g.pages {
			for _, l := range p.Links {
				to := GroupKey(l.Path)
				text := clean(l.Text)
				if to == g.key || text == "" {
					continue
				}
				line := fmt.Sprintf("- Choose `%s` on the %s page.\n", text, g.title)
				if !seen[to+line] {
					seen[to+line] = true
					out[to] = append(out[to], line)
				}
			}
		}
	}
	return out
}

func groupPages(pages []Page) []group {
	var groups []group
	index := map[string]int{}
	used := map[string]bool{}
	for _, p := range pages {
		key := GroupKey(p.Path)
		i, ok := index[key]
		if !ok {
			title := clean(p.Heading)
			if title == "" {
				title = clean(p.Title)
			}
			if title == "" {
				title = key
			}
			if used[title] {
				title += " (" + key + ")"
			}
			used[title] = true
			index[key] = len(groups)
			groups = append(groups, group{key: key, title: title})
			i = len(groups) - 1
		}
		groups[i].pages = append(groups[i].pages, p)
	}
	return groups
}

func writeEntry(b *strings.Builder, g group, incoming []string) {
	fmt.Fprintf(b, "\n## %s\n\nTODO: one paragraph on what the user sees here.\n", g.title)

	b.WriteString("\n### Sub-features\n\n")
	fmt.Fprintf(b, "- `%s`: TODO: say what it does.\n", slug(g.key))

	b.WriteString("\n### How to Get to It (User POV)\n\n")
	if strings.Contains(g.key, ":id") {
		fmt.Fprintf(b, "- Go to `%s` directly, for example `%s`.\n", clean(g.key), clean(g.pages[0].Path))
	} else {
		fmt.Fprintf(b, "- Go to `%s` directly.\n", clean(g.key))
	}
	for _, l := range incoming {
		b.WriteString(l)
	}

	b.WriteString("\n### Driving It with feature-complete\n\nPreconditions:\n\n")
	var roles []string
	for _, p := range g.pages {
		for _, r := range p.Roles {
			if !slices.Contains(roles, r) {
				roles = append(roles, r)
			}
		}
	}
	if len(roles) == 0 {
		b.WriteString("- Not logged in.\n\n")
	} else {
		fmt.Fprintf(b, "- Logged in as %s.\n\n", orList(roles))
	}
	forms := pageForms(g)
	if len(forms) == 0 {
		b.WriteString("- TODO: the steps, naming elements by role and accessible name.\n")
	} else {
		b.WriteString("- TODO: the steps, naming elements by role and accessible name. Forms here:\n")
		for _, f := range forms {
			line := fmt.Sprintf("  %s (`%s`", formName(f), formTarget(f))
			if len(f.Fields) > 0 {
				var fields []string
				for _, name := range f.Fields {
					fields = append(fields, clean(name))
				}
				line += ", fields " + strings.Join(fields, ", ")
			}
			b.WriteString(line + ").\n")
		}
	}

	b.WriteString("\n### Gotchas\n\n")
	for _, f := range forms {
		if !strings.EqualFold(f.Method, "GET") {
			fmt.Fprintf(b, "- %s (`%s`) changes data; the crawl did not submit it.\n", formName(f), formTarget(f))
		}
	}
	b.WriteString("- TODO: loading quirks, time zones and actions that are not replay-safe.\n")
}

// pageForms are the group's forms, once each by method, target and label.
func pageForms(g group) []Form {
	var out []Form
	seen := map[string]bool{}
	for _, p := range g.pages {
		for _, f := range p.Forms {
			k := formTarget(f) + "|" + formName(f)
			if !seen[k] {
				seen[k] = true
				out = append(out, f)
			}
		}
	}
	return out
}

// formName is a form's submit labels, or "A form" when it has none.
func formName(f Form) string {
	var labels []string
	for _, s := range f.Submit {
		if c := clean(s); c != "" {
			labels = append(labels, "`"+c+"`")
		}
	}
	if len(labels) == 0 {
		return "A form"
	}
	return strings.Join(labels, " or ")
}

// formTarget is a form's method and action, such as POST /invoices.
func formTarget(f Form) string {
	method := strings.ToUpper(clean(f.Method))
	if method == "" {
		method = "GET"
	}
	return method + " " + clean(f.Action)
}

// clean makes page text safe to put in the map: one line, no backticks,
// no leading heading marks, at most 80 characters.
func clean(s string) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, "`", "'")), " ")
	s = strings.TrimSpace(strings.TrimLeft(s, "# "))
	if r := []rune(s); len(r) > 80 {
		s = string(r[:79]) + "…"
	}
	return s
}

// slug is a sub-feature ID for a group key: / is home.
func slug(key string) string {
	s := strings.Trim(slugBreak.ReplaceAllString(strings.ToLower(key), "-"), "-")
	if s == "" {
		return "home"
	}
	return s
}

func roleList(roles []string, none string) string {
	if len(roles) == 0 {
		return none
	}
	var out []string
	for _, r := range roles {
		out = append(out, "`"+clean(r)+"`")
	}
	return strings.Join(out, ", ")
}

func orList(roles []string) string {
	var out []string
	for _, r := range roles {
		out = append(out, "`"+clean(r)+"`")
	}
	if len(out) == 1 {
		return out[0]
	}
	return strings.Join(out[:len(out)-1], ", ") + " or " + out[len(out)-1]
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// Refresh appends the new route groups from a map init draft. Existing text
// belongs to the author, even when a page disappears or its title changes.
func Refresh(current, draft string) (string, error) {
	if problems := Lint(current); len(problems) > 0 {
		return "", fmt.Errorf("current map: %s", problems[0])
	}
	if problems := Lint(draft); len(problems) > 0 {
		return "", fmt.Errorf("crawl draft: %s", problems[0])
	}
	_, existing := parse(current)
	_, fresh := parse(draft)
	var out strings.Builder
	out.WriteString(current)
	for _, entry := range fresh {
		if !entry.feature {
			continue
		}
		// Draft always writes the group path before examples and link labels.
		if len(entry.routes) == 0 {
			return "", fmt.Errorf("crawl draft has no route for %q", entry.title)
		}
		if covers(existing, entry.routes[0]) {
			continue
		}
		if !strings.HasSuffix(out.String(), "\n") {
			out.WriteByte('\n')
		}
		fmt.Fprintf(&out, "\n## %s\n%s", entry.title, entry.text)
		existing = append(existing, entry)
	}
	return out.String(), nil
}

func covers(sections []section, path []string) bool {
	for _, s := range sections {
		if !s.feature {
			continue
		}
		for _, r := range s.routes {
			if matches(r, path) || slices.Equal(route(GroupKey("/"+strings.Join(r, "/"))), path) {
				return true
			}
		}
	}
	return false
}
