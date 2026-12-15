package deploy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
)

func reviewDoc() map[string]any {
	doc := proposalReadDoc()
	doc["description"] = "Return HTTP 200 instead of 500 when the app is healthy. No extra charge."
	doc["organization_id"] = "org"
	doc["gardener_review"] = map[string]any{"name": "Shop", "alias": "myapp", "actor": "alice", "generation": "gen1", "decision": doc["decision"], "url": "https://app.dibbla.com/gardener?proposal=" + testProposalID}
	return doc
}

func TestGardenerProposalList(t *testing.T) {
	defer func() { proposalsQuiet = false; proposalsPending = false }()
	proposalsPending = true
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"GET /api/deploy/deployments/myapp/proposals": func(w http.ResponseWriter, _ *http.Request) {
			done := reviewDoc()
			done["status"] = "shipped"
			done["id"] = "old"
			writeJSON(w, 200, map[string]any{"total": 2, "proposals": []any{done, reviewDoc()}})
		},
	})
	var out, errs bytes.Buffer
	list := func(j bool) string {
		out.Reset()
		if code := runAppsProposalsListCore(&out, &errs, api.url(), "tok", "myapp", j); code != 0 {
			t.Fatal(code, errs.String())
		}
		return out.String()
	}
	got := list(false)
	for _, s := range []string{"Gardener", "Shop", "HTTP 200 instead of 500", "No extra charge", "owner or admin", "ready", "/gardener?proposal=" + testProposalID} {
		if !strings.Contains(got, s) {
			t.Fatal(got)
		}
	}
	if got := list(true); !json.Valid([]byte(got)) || strings.Contains(got, "shipped") || !strings.Contains(got, `"total":1`) {
		t.Fatal(got)
	}
	proposalsQuiet = true
	if got := list(false); got != testProposalID+"\n" {
		t.Fatal(got)
	}
}

func TestGardenerProposalDecision(t *testing.T) {
	const path = "/api/deploy/deployments/myapp/proposals/" + testProposalID
	mismatch := false
	api := newFakeChecksAPI(t, map[string]http.HandlerFunc{
		"GET " + path: func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, reviewDoc()) },
		"GET " + path + "/diff": func(w http.ResponseWriter, _ *http.Request) {
			doc := proposalDiffDoc("-w.WriteHeader(500)\n+w.WriteHeader(200)\x1b[2J")
			if mismatch {
				doc["diff"].(map[string]any)["head_sha"] = "other"
			}
			writeJSON(w, 200, doc)
		},
	})
	var out, errs bytes.Buffer
	t.Setenv("CI", "1")
	for _, action := range []string{"approve", "deny"} {
		for _, quiet := range []bool{false, true} {
			proposalsQuiet = quiet
			code := runAppsProposalActionCore(&out, &errs, api.url(), "tok", "myapp", testProposalID, action, true, !quiet, func(string) (bool, error) { t.Fatal("unexpected prompt"); return true, nil })
			proposalsQuiet = false
			if code != 5 || api.hit("POST "+path+"/"+action) != 0 || out.Len() != 0 {
				t.Fatal(code, out.String(), errs.String())
			}
		}
	}
	p, _, err := apps.GetProposal(api.url(), "tok", "myapp", testProposalID)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"\n", "yes\n", "approve different\n", "deny " + testProposalID + "\n", "approve " + testProposalID + "\n"} {
		out.Reset()
		answer, code := reviewGardener(strings.NewReader(line), &out, &errs, api.url(), "tok", "myapp", testProposalID, "approve", p, true)
		if code != 0 || !strings.Contains(out.String(), "+w.WriteHeader(200)") || strings.Contains(out.String(), "\x1b") {
			t.Fatal(code, out.String())
		}
		if line == "approve "+testProposalID+"\n" {
			if answer == nil || answer.Head != p.HeadSHA || answer.Base != p.BaseSHA || answer.Generation != "gen1" || answer.Org != "org" || answer.Actor != "alice" || answer.ID != testProposalID || answer.Decision != "approve" {
				t.Fatal(answer)
			}
		} else if answer != nil {
			t.Fatal(answer)
		}
	}
	mismatch = true
	if answer, code := reviewGardener(strings.NewReader("approve "+testProposalID+"\n"), &out, &errs, api.url(), "tok", "myapp", testProposalID, "approve", p, true); answer != nil || code != 6 {
		t.Fatal(answer, code)
	}
}
