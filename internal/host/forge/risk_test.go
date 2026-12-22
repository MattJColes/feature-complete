package forge_test

import (
	"context"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/forge/forgetest"
)

const (
	riskHead = "1111111111111111111111111111111111111111"
	riskOld  = "3333333333333333333333333333333333333333"
	bot      = "lgtmaybe[bot]"
)

func summary(sha, risk string) string {
	body := "**lgtmaybe** found 2 issues · risk " + risk + "\n\n<!-- lgtmaybe-summary -->\n<!-- lgtmaybe-reviewed:" + sha + " -->"
	if risk != "" {
		body += "\n<!-- lgtmaybe-risk:" + risk + " -->"
	}
	return body
}

func at(minute int) time.Time { return time.Date(2026, 12, 22, 9, minute, 0, 0, time.UTC) }

func TestReadRisk(t *testing.T) {
	unknown := contract.Risk{Level: contract.RiskUnknown, Source: contract.RiskSourceNone}
	cases := map[string]struct {
		notes []forge.Note
		want  contract.Risk
	}{
		"no summary": {[]forge.Note{{Author: "dev", Body: "looks good", At: at(1)}}, unknown},
		"a summary as a review": {[]forge.Note{{Author: bot, Body: summary(riskHead, "high"), At: at(1), Review: true}},
			contract.Risk{Level: contract.RiskHigh, Source: contract.RiskSourceReview}},
		"a summary as a comment": {[]forge.Note{{Author: bot, Body: summary(riskHead, "critical"), At: at(1)}},
			contract.Risk{Level: contract.RiskCritical, Source: contract.RiskSourceComment}},
		"a short stamp": {[]forge.Note{{Author: bot, Body: summary(riskHead[:7], "high"), At: at(1)}},
			contract.Risk{Level: contract.RiskHigh, Source: contract.RiskSourceComment}},
		"a stale summary": {[]forge.Note{{Author: bot, Body: summary(riskOld, "high"), At: at(1), Review: true}}, unknown},
		"a newer summary on the head": {[]forge.Note{
			{Author: bot, Body: summary(riskHead, "low"), At: at(5), Review: true},
			{Author: bot, Body: summary(riskHead, "high"), At: at(1), Review: true},
		}, contract.Risk{Level: contract.RiskLow, Source: contract.RiskSourceReview}},
		"a newer summary for an older head": {[]forge.Note{
			{Author: bot, Body: summary(riskHead, "high"), At: at(1), Review: true},
			{Author: bot, Body: summary(riskOld, "low"), At: at(5), Review: true},
		}, contract.Risk{Level: contract.RiskHigh, Source: contract.RiskSourceReview}},
		"a forged comment": {[]forge.Note{
			{Author: bot, Body: summary(riskHead, "high"), At: at(1), Review: true},
			{Author: "mallory", Body: summary(riskHead, "low"), At: at(5)},
		}, contract.Risk{Level: contract.RiskHigh, Source: contract.RiskSourceReview}},
		"two risk markers": {[]forge.Note{{Author: bot, Body: summary(riskHead, "high") + "\n<!-- lgtmaybe-risk:low -->", At: at(1)}}, unknown},
		"two stamps":       {[]forge.Note{{Author: bot, Body: summary(riskHead, "high") + "\n<!-- lgtmaybe-reviewed:" + riskOld + " -->", At: at(1)}}, unknown},
		"an unknown level": {[]forge.Note{{Author: bot, Body: summary(riskHead, "extreme"), At: at(1)}}, unknown},
		"no risk marker":   {[]forge.Note{{Author: bot, Body: summary(riskHead, ""), At: at(1)}}, unknown},
		"the newest has none": {[]forge.Note{
			{Author: bot, Body: summary(riskHead, "high"), At: at(1)},
			{Author: bot, Body: summary(riskHead, ""), At: at(5)},
		}, unknown},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := forge.ReadRisk(c.notes, bot, riskHead); got != c.want {
				t.Fatalf("ReadRisk = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestAnotherAuthorIsReadWhenTheManifestNamesIt(t *testing.T) {
	notes := []forge.Note{{Author: "github-actions[bot]", Body: summary(riskHead, "high"), At: at(1)}}
	if got := forge.ReadRisk(notes, bot, riskHead); got.Level != contract.RiskUnknown {
		t.Errorf("the default author read %+v", got)
	}
	if got := forge.ReadRisk(notes, "github-actions[bot]", riskHead); got.Level != contract.RiskHigh {
		t.Errorf("the named author read %+v", got)
	}
}

// A forge that cannot list reviews and comments gives unknown and makes no
// request.
func TestAForgeWithoutTheRiskMarkerSendsUnknown(t *testing.T) {
	f := &forgetest.Fake{}
	got, err := forge.Risk(context.Background(), f, bot, riskHead)
	if err != nil {
		t.Fatal(err)
	}
	if got.Level != contract.RiskUnknown || got.Source != contract.RiskSourceNone {
		t.Fatalf("Risk = %+v, want unknown", got)
	}
	got, err = forge.Risk(context.Background(), nil, bot, riskHead)
	if err != nil || got.Level != contract.RiskUnknown {
		t.Fatalf("Risk(nil) = %+v, %v, want unknown", got, err)
	}
}
