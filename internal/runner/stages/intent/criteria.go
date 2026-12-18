package intent

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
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
	Given   string           `json:"given"`
	When    string           `json:"when"`
	Then    string           `json:"then"`
	Surface contract.Surface `json:"surface"`
	Risk    string           `json:"risk"`
	Source  string           `json:"source"`
	Quote   string           `json:"quote"`
	Route   string           `json:"route"`
	Role    string           `json:"role"`
	Lead    string           `json:"lead"`
}

// propose asks the main model for criteria.
func propose(ctx context.Context, c model.Client, name string, in inputs, m *contract.Manifest) ([]proposal, model.Usage, error) {
	schema, err := replySchema("intent-reply.schema.json")
	if err != nil {
		return nil, model.Usage{}, err
	}
	raw, resp, err := model.CompleteJSON(ctx, c, model.Request{
		Model:     name,
		System:    criteriaSystem,
		Messages:  []model.Message{{Role: model.RoleUser, Text: criteriaPrompt(in, m)}},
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
// manifest has no test user for is cleared.
func settle(proposed []proposal, intent string, m *contract.Manifest) ([]contract.Criterion, []contract.Warning) {
	roles := manifestRoles(m)
	kept := []contract.Criterion{}
	var dropped []contract.Warning
	for _, p := range proposed {
		if !m.SurfaceOn(p.Surface) {
			dropped = append(dropped, droppedWarning(p.Surface, p.Given, p.When, p.Then))
			continue
		}
		c := contract.Criterion{
			Given: p.Given, When: p.When, Then: p.Then,
			Surface: p.Surface, Risk: p.Risk, Source: "assumed", Route: p.Route,
		}
		if p.Lead == "" && p.Source == "stated" && quoted(intent, p.Quote) {
			c.Source, c.Quote = "stated", p.Quote
		}
		if slices.Contains(roles, p.Role) {
			c.Role = p.Role
		}
		c.Number = len(kept) + 1
		c.ID = fmt.Sprintf("ac-%d", c.Number)
		kept = append(kept, c)
	}
	return kept, dropped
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
