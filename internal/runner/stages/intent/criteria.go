package intent

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/unified"
	"github.com/MattJColes/feature-complete/internal/runner/model"
)

// triage asks the triage model whether a change the path rules could not
// decide is runtime or library_internal.
func triage(ctx context.Context, c model.Client, name string, in inputs) (Class, model.Usage, error) {
	schema, err := replySchema("triage-reply.schema.json")
	if err != nil {
		return "", model.Usage{}, err
	}
	raw, resp, err := model.CompleteJSON(ctx, c, model.Request{
		Model:     name,
		System:    triageSystem,
		Messages:  []model.Message{{Role: model.RoleUser, Text: triagePrompt(in)}},
		MaxTokens: triageMaxTokens,
		Output:    &model.Output{Name: "classify_change", Schema: schema},
	})
	if err != nil {
		return "", resp.Usage, fmt.Errorf("intent: triage: %w", err)
	}
	var reply struct {
		Class Class `json:"class"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return "", resp.Usage, fmt.Errorf("intent: decode the triage reply: %w", err)
	}
	return reply.Class, resp.Usage, nil
}

// proposal is one criterion as the model proposed it.
type proposal struct {
	Expected *contract.Expectation `json:"expected"`
	Given    string                `json:"given"`
	When     string                `json:"when"`
	Then     string                `json:"then"`
	Surface  contract.Surface      `json:"surface"`
	Risk     string                `json:"risk"`
	Source   string                `json:"source"`
	Quote    string                `json:"quote"`
	DiffLine string                `json:"diff_line"`
	Route    string                `json:"route"`
	Role     string                `json:"role"`
	Lead     string                `json:"lead"`
}

// propose asks the main model for criteria.
func propose(ctx context.Context, c model.Client, name, system, prompt string) ([]proposal, model.Usage, error) {
	schema, err := replySchema("intent-reply.schema.json")
	if err != nil {
		return nil, model.Usage{}, err
	}
	raw, resp, err := model.CompleteJSON(ctx, c, model.Request{
		Model:     name,
		System:    system,
		Messages:  []model.Message{{Role: model.RoleUser, Text: prompt}},
		MaxTokens: criteriaMaxTokens,
		Output:    &model.Output{Name: "propose_criteria", Schema: schema},
	})
	if err != nil {
		return nil, resp.Usage, fmt.Errorf("intent: propose criteria: %w", err)
	}
	var reply struct {
		Criteria []proposal `json:"criteria"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, resp.Usage, fmt.Errorf("intent: decode the criteria reply: %w", err)
	}
	return reply.Criteria, resp.Usage, nil
}

// settle turns proposals into numbered criteria by rules, not by trusting the
// model. A criterion on a surface the manifest turns off is dropped and named.
// One from a lead is assumed. One claimed as stated stays stated only when its
// quote is in the pull request text; otherwise it is assumed. A role the
// manifest has no test user for is cleared. A citation establishes provenance,
// not whether the words justify the assertion.
func settle(proposed []proposal, in inputs, m *contract.Manifest) ([]contract.Criterion, []contract.Warning, bool) {
	changed := make(map[string]bool)
	for line := range unified.Lines(truncate(in.diff, criteriaDiffBytes)) {
		if (line.Added || line.Deleted) && strings.TrimSpace(line.Raw[1:]) != "" {
			changed[strings.TrimSpace(line.Raw)] = true
		}
	}
	roles := manifestRoles(m)
	grounded := true
	kept := []contract.Criterion{}
	var dropped []contract.Warning
	for _, p := range proposed {
		if !m.SurfaceOn(p.Surface) {
			dropped = append(dropped, droppedWarning(p.Surface, p.Given, p.When, p.Then))
			continue
		}
		c := contract.Criterion{
			Expected: p.Expected, Given: p.Given, When: p.When, Then: p.Then,
			Surface: p.Surface, Risk: p.Risk, Source: "assumed", Route: p.Route,
		}
		if c.Expected == nil {
			c.Expected = &contract.Expectation{Kind: "unsupported"}
		}
		if p.Lead != "" {
			grounded = grounded && slices.Contains(in.leadIDs, p.Lead)
		} else if p.Source == "stated" && slices.ContainsFunc(in.sources, func(s string) bool { return quoted(s, p.Quote) }) {
			c.Source, c.Quote = "stated", p.Quote
		} else if !changed[strings.TrimSpace(p.DiffLine)] {
			grounded = false
		}
		if slices.Contains(roles, p.Role) {
			c.Role = p.Role
		}
		c.Number = len(kept) + 1
		c.ID = fmt.Sprintf("ac-%d", c.Number)
		kept = append(kept, c)
	}
	return kept, dropped, grounded
}

// keepAuthorCriteria keeps the criteria the request carries, as the author
// numbered them, less any on a surface the manifest turns off.
func keepAuthorCriteria(criteria []contract.Criterion, m *contract.Manifest) ([]contract.Criterion, []contract.Warning) {
	kept := []contract.Criterion{}
	var dropped []contract.Warning
	for _, c := range criteria {
		if !m.SurfaceOn(c.Surface) {
			dropped = append(dropped, droppedWarning(c.Surface, c.Given, c.When, c.Then))
			continue
		}
		kept = append(kept, c)
	}
	return kept, dropped
}

func droppedWarning(s contract.Surface, given, when, then string) contract.Warning {
	return contract.Warning{
		Code: "criterion_dropped",
		Message: fmt.Sprintf("Dropped a %s criterion, because surfaces.%s is off: Given %s, When %s, Then %s",
			s, s, given, when, then),
	}
}

// quoted reports whether quote appears in text, ignoring case and runs of
// white space.
func quoted(text, quote string) bool {
	q := squash(quote)
	return q != "" && strings.Contains(squash(text), q)
}

func squash(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// generate gives the model one chance to correct an off-topic proposal.
// Check the criteria left after disabled surfaces have been removed.
func (o *Outcome) generate(ctx context.Context, s Stage, name string, in inputs, m *contract.Manifest) ([]contract.Warning, error) {
	claims := responseClaim.FindAllStringSubmatch(in.intent, -1)
	if len(claims) > 0 && !m.SurfaceOn(contract.SurfaceAPI) {
		return o.stop("The change names an API response but surfaces.api is off."), nil
	}
	prompt := criteriaPrompt(in, m)
	var dropped []contract.Warning
	var correction, reason string
	for range 2 {
		if correction == sourceCorrection {
			prompt = sourcePrompt(in, m, o.Criteria, s.Evidence.Redact)
		}
		proposed, usage, err := propose(ctx, s.Model, name, criteriaSystem+correction, prompt)
		o.spent(name, usage)
		if err != nil {
			return nil, err
		}
		var grounded bool
		previous := o.Criteria
		o.Criteria, dropped, grounded = settle(proposed, in, m)
		switch {
		case !coversResponses(claims, o.Criteria):
			correction = responseCorrection
			reason = "Neither proposal checked the API response named in the change. Supply criteria that check the endpoint and response field."
		case !pairedConversion(o.Criteria, correction == conversionCorrection):
			correction = conversionCorrection
			reason = "Could not establish a matching JSON input and XML result. Supply a paired example."
		case correction == sourceCorrection && !keepsPromises(previous, o.Criteria):
			reason = "The correction was empty or dropped a stated quote. Supply criteria covering each stated behaviour."
		case !grounded:
			correction = sourceCorrection
			reason = "A criterion still lacked an exact quote, a changed diff line or a supplied review lead. Name the affected controls and expected behaviour in the description."
		default:
			return dropped, nil
		}
	}
	warning := o.stop(reason)
	return append(dropped, warning...), nil
}

// Several behaviours can cite the same sentence. Keep each occurrence.
func keepsPromises(previous, next []contract.Criterion) bool {
	quotes := make(map[string]int)
	for _, c := range next {
		if c.Source == "stated" {
			quotes[squash(c.Quote)]++
		}
	}
	for _, c := range previous {
		if c.Source == "stated" {
			key := squash(c.Quote)
			quotes[key]--
			if quotes[key] < 0 {
				return false
			}
		}
	}
	return len(next) > 0
}

var emptyObject = regexp.MustCompile(`(?:^|[\s\x60'"])[{]\s*[}](?:$|[\s\x60'".,])`)
var negativeExpectation = regexp.MustCompile(`(?i)\b(?:not|never|without|absent|no)\b|n't\b`)
var xmlAttributes = regexp.MustCompile(`<[a-zA-Z_:][\w:.-]*\s+[\w:.-]+\s*=`)

// A correction must keep the conversion, even if it uses a different example.
func pairedConversion(criteria []contract.Criterion, required bool) bool {
	found := false
	for _, c := range criteria {
		context := squash(c.Given + " " + c.When + " " + c.Then + " " + c.Route)
		if !strings.Contains(context, "json") || !strings.Contains(context, "xml") {
			continue
		}
		found = true
		prefix, _, _ := strings.Cut(c.Then, "<")
		if c.Source == "assumed" && emptyObject.MatchString(c.When) && xmlAttributes.MatchString(c.Then) && !negativeExpectation.MatchString(prefix) {
			return false
		}
	}
	return found || !required
}

func (o *Outcome) stop(reason string) []contract.Warning {
	o.Criteria = nil
	o.Skip, o.Reason, o.Stopped = true, "no_criteria_attempted", reason
	return []contract.Warning{{Code: "criterion_dropped", Message: reason}}
}

const httpMethod = `\b(?:GET|POST|PUT|PATCH|DELETE) /`

const responseField = `(?:\x60\w+\x60|[a-z]\w*(?:_[a-z]|[A-Z])\w*\b)`

// responseClaim recognises concrete claims such as "GET /stats returns
// visit_count". A path used for setup or an ordinary prose description does
// not establish a response field. A quote alone is never an assertion.
var responseClaim = regexp.MustCompile(`(?m)(?:^|[.!?]\s+|^Title: )\s*(?:[-*] |[0-9]+\. )?\x60?(` + httpMethod + `[\w/~.-]+)\x60?\s+(?:now\s+)?(?:returns|includes)\s+(` + responseField + `)`)

// Read the whole path so /stats:preview cannot stand in for /stats.
var endpointPattern = regexp.MustCompile(httpMethod + `[^\s?\x60]*`)
var identifierPattern = regexp.MustCompile(`\w+`)

func coversResponses(claims [][]string, criteria []contract.Criterion) bool {
	if len(claims) == 0 {
		return true
	}
	assertions := make(map[string][][]string)
	for _, c := range criteria {
		if c.Surface != contract.SurfaceAPI {
			continue
		}
		fields := identifierPattern.FindAllString(c.Then, -1)
		actions := endpointPattern.FindAllString(c.When, -1)
		if len(actions) == 0 {
			actions = endpointPattern.FindAllString(c.Route, -1)
		}
		for _, raw := range actions {
			path := strings.TrimRight(raw, ".,;)")
			assertions[path] = append(assertions[path], fields)
		}
	}
	for _, match := range claims {
		key := strings.Trim(match[2], "`")
		if !slices.ContainsFunc(assertions[match[1]], func(fields []string) bool {
			return slices.Contains(fields, key)
		}) {
			return false
		}
	}
	return true
}
