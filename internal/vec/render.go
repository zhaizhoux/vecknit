package vec

import (
	"encoding/json"
	"fmt"
	"strings"
)

// FormatTable renders a crisp terminal vector health & drift report.
func FormatTable(r *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "vecknit — Embedding & Vector-DB Health, Collapse & Drift Auditor\n")
	fmt.Fprintf(&b, "=================================================================\n")
	fmt.Fprintf(&b, "Index File      : %s (%d rows, %d valid, dim=%d)\n", r.Path, r.TotalRows, r.ValidVectors, r.DominantDim)
	fmt.Fprintf(&b, "Health Score    : %d/100 (Grade %s) | HIGH=%d MEDIUM=%d LOW=%d\n",
		r.Score, r.Grade, r.HighCount, r.MediumCount, r.LowCount)
	fmt.Fprintf(&b, "L2 Norm Range   : min=%.4f  mean=%.4f  max=%.4f  (unnormalized=%d)\n",
		r.MinNorm, r.MeanNorm, r.MaxNorm, r.Unnormalized)
	fmt.Fprintf(&b, "Diversity       : avg_pairwise_cosine=%.4f | near_dup_pairs=%d\n",
		r.AvgPairCosine, r.DuplicatePairs)
	if r.Drift != nil {
		fmt.Fprintf(&b, "Drift vs Base   : centroid_cosine=%.4f (drift=%.2f%%, norm_delta=%+.4f, dim_match=%v)\n",
			r.Drift.CentroidCosine, r.Drift.CentroidDriftPct, r.Drift.MeanNormDelta, r.Drift.DimensionMatch)
	}

	if len(r.Findings) == 0 {
		b.WriteString("\n0 defects found — embeddings are healthy and ready for vector indexing.\n")
		return b.String()
	}

	b.WriteString("\nDetected Embedding & Index Defects\n-----------------------------------------------------------------\n")
	for _, f := range r.Findings {
		loc := ""
		if f.RecordID != "" {
			loc = " [" + f.RecordID + "]"
		}
		fmt.Fprintf(&b, "  [%-6s] %-5s%s %s\n", f.Severity, f.RuleID, loc, f.Detail)
		fmt.Fprintf(&b, "          Fix: %s\n", f.Suggestion)
	}
	return b.String()
}

// FormatMarkdown renders a GitHub PR / pipeline audit table.
func FormatMarkdown(r *Report) string {
	var b strings.Builder
	status := "PASS"
	if r.HighCount > 0 {
		status = "FAIL"
	}
	fmt.Fprintf(&b, "## vecknit Embedding Audit — %d/100 (Grade %s · %s)\n\n", r.Score, r.Grade, status)
	fmt.Fprintf(&b, "| Metric | Value |\n|---|---|\n")
	fmt.Fprintf(&b, "| Vectors (Valid / Total) | %d / %d (dim=%d) |\n", r.ValidVectors, r.TotalRows, r.DominantDim)
	fmt.Fprintf(&b, "| L2 Norm (min / mean / max) | %.4f / %.4f / %.4f |\n", r.MinNorm, r.MeanNorm, r.MaxNorm)
	fmt.Fprintf(&b, "| Avg Pairwise Cosine / Near-Dups | %.4f / %d |\n", r.AvgPairCosine, r.DuplicatePairs)
	if r.Drift != nil {
		fmt.Fprintf(&b, "| Centroid Drift vs Baseline | **%.2f%%** (cosine %.4f) |\n", r.Drift.CentroidDriftPct, r.Drift.CentroidCosine)
	}
	return b.String()
}

// FormatJSON marshals any value to pretty JSON.
func FormatJSON(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}
