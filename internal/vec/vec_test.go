package vec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditDetectsAllSixVectorDefectsAndDrift(t *testing.T) {
	dir := t.TempDir()
	baseFile := filepath.Join(dir, "base.jsonl")
	candFile := filepath.Join(dir, "cand.jsonl")

	// Baseline centered around [1, 0, 0, 0]
	_ = os.WriteFile(baseFile, []byte(strings.Join([]string{
		`{"id":"b1","vector":[1.0,0.0,0.0,0.0]}`,
		`{"id":"b2","vector":[0.98,0.19,0.0,0.0]}`,
	}, "\n")+"\n"), 0o644)

	// Candidate: shifted heavily toward [0, 1, 0, 0] (drift!) + dim mismatch + zero norm + unnormalized + near-dup + duplicate ID
	_ = os.WriteFile(candFile, []byte(strings.Join([]string{
		`{"id":"v1","vector":[0.0,2.0,0.0,0.0],"text":"billing doc"}`,
		`{"id":"v2","vector":[0.01,0.9999,0.0,0.0],"text":"billing doc copy"}`,
		`{"id":"v3","vector":[0.0,0.99,0.1,0.0]}`,
		`{"id":"v4","vector":[0.0,0.98,0.15,0.0]}`,
		`{"id":"v5","vector":[0.0,0.97,0.2,0.0]}`,
		`{"id":"v5","vector":[0.0,0.0,0.0,0.0]}`,
		`{"id":"bad-dim","vector":[0.5,0.5]}`,
	}, "\n")+"\n"), 0o644)

	rep, err := Audit(candFile, Options{ComparePath: baseFile})
	if err != nil {
		t.Fatalf("Audit failed: %v", err)
	}
	seen := make(map[string]bool)
	for _, f := range rep.Findings {
		seen[f.RuleID] = true
	}
	for _, want := range []string{"VK001", "VK002", "VK003", "VK004", "VK005", "VK006"} {
		if !seen[want] {
			t.Errorf("expected rule %s, got findings=%+v", want, rep.Findings)
		}
	}
	if rep.Drift == nil || rep.Drift.CentroidDriftPct < 50.0 {
		t.Fatalf("expected large centroid drift, got %+v", rep.Drift)
	}

	// Test SearchTopK
	recs, _, err := LoadRecords(candFile)
	if err != nil {
		t.Fatal(err)
	}
	matches, err := SearchTopK(recs, "v1", 2)
	if err != nil || len(matches) != 2 || matches[0].ID != "v2" {
		t.Fatalf("expected v2 as nearest neighbor of v1, got %+v err=%v", matches, err)
	}

	// Renderers
	if !strings.Contains(FormatTable(rep), "Drift vs Base") {
		t.Fatalf("unexpected table output")
	}
	if !strings.Contains(FormatMarkdown(rep), "## vecknit Embedding Audit") {
		t.Fatalf("unexpected markdown output")
	}
	if js, err := FormatJSON(rep); err != nil || !json.Valid(js) {
		t.Fatalf("FormatJSON failed: %v", err)
	}
}
