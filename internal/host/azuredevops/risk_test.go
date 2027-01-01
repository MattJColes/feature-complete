package azuredevops

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/forge"
)

func TestRiskNotesReadsNewestLiveTextComment(t *testing.T) {
	stamp := func(sha, risk string) string {
		return "summary\n<!-- lgtmaybe-reviewed:" + sha + " -->\n<!-- lgtmaybe-risk:" + risk + " -->"
	}
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.EscapedPath() != commitPath+"/threads" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
			return
		}
		// Two users share the display name lgtmaybe[bot]; only the id "bot" is
		// the posting identity, so the impostor's note must never be read.
		fmt.Fprintf(w, `{"value":[
			{"isDeleted":true,"comments":[{"id":1,"content":"deleted","author":{"id":"gone","displayName":"lgtmaybe[bot]"},"lastUpdatedDate":"2026-12-22T12:00:00Z"}]},
			{"comments":[
				{"id":2,"content":%q,"commentType":"text","author":{"id":"bot","displayName":"lgtmaybe[bot]"},"lastContentUpdatedDate":"2026-12-22T09:10:00Z","lastUpdatedDate":"2026-12-22T09:00:00.123456789Z","publishedDate":"2026-12-22T08:00:00Z"},
				{"id":3,"content":%q,"author":{"id":"bot","displayName":"lgtmaybe[bot]"},"lastUpdatedDate":"2026-12-22T09:40:00Z"},
				{"id":4,"content":%q,"commentType":"system","author":{"id":"bot","displayName":"lgtmaybe[bot]"},"lastUpdatedDate":"2026-12-22T10:00:00Z"},
				{"id":5,"content":%q,"commentType":1,"author":{"displayName":""},"lastUpdatedDate":"2026-12-22T10:00:00Z"},
				{"id":6,"content":%q,"commentType":1,"author":{"id":"bot","displayName":"lgtmaybe[bot]"},"lastUpdatedDate":"not-a-time","publishedDate":"also-not-a-time"},
				{"id":7,"content":%q,"commentType":"text","author":{"id":"impostor","displayName":"lgtmaybe[bot]"},"lastUpdatedDate":"2026-12-22T11:00:00Z"},
				{"id":8,"content":%q,"commentType":"text","author":{"id":"bot","displayName":"lgtmaybe[bot]"},"publishedDate":"2026-12-22T11:00:00Z"}
			]}
		]}`,
			stamp(headSHA, "high"),
			stamp(headSHA, "low"),
			stamp(headSHA, "critical"),
			stamp(headSHA, "low"),
			stamp(headSHA, "low"),
			stamp(headSHA, "critical"),
			stamp(baseSHA, "high"),
		)
	})
	notes, err := gateway.RiskNotes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 5 {
		t.Fatalf("notes = %+v", notes)
	}
	at := func(h, m int) time.Time { return time.Date(2026, 12, 22, h, m, 0, 0, time.UTC) }
	// lastContentUpdatedDate wins, lastUpdatedDate and publishedDate fall back.
	if !notes[0].At.Equal(at(9, 10)) || !notes[1].At.Equal(at(9, 40)) || !notes[2].At.IsZero() || !notes[4].At.Equal(at(11, 0)) {
		t.Fatalf("timestamps = %+v", notes)
	}
	if got := forge.ReadRisk(notes, "bot", headSHA); got != (contract.Risk{Level: contract.RiskLow, Source: contract.RiskSourceComment}) {
		t.Fatalf("risk = %+v want %+v", got, contract.Risk{Level: contract.RiskLow, Source: contract.RiskSourceComment})
	}
	if got := forge.ReadRisk(notes, "impostor", headSHA); got.Level != contract.RiskCritical {
		t.Fatalf("impostor risk = %+v", got)
	}
}

func TestRiskNotesRejectsTruncatedThreads(t *testing.T) {
	gateway := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"value":[],"continuationToken":"next"}`)
	})
	if _, err := gateway.RiskNotes(t.Context()); err == nil {
		t.Fatal("accepted truncated thread list")
	}
}
