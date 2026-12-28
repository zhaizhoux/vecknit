package vec

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

// Record represents a single embedding vector row from JSONL.
type Record struct {
	ID     string    `json:"id"`
	Vector []float64 `json:"vector"`
	Text   string    `json:"text,omitempty"`
}

// Options controls vector health checks and optional drift comparison.
type Options struct {
	DupCosineThreshold float64 // Near-duplicate cosine similarity threshold (default 0.985)
	AnisotropyWarn     float64 // Avg pairwise cosine collapse warning threshold (default 0.75)
	ComparePath        string  // Optional second JSONL to measure centroid embedding drift
}

// Finding describes a detected vector index defect.
type Finding struct {
	RuleID     string `json:"rule_id"`
	Severity   string `json:"severity"` // HIGH, MEDIUM, LOW
	RecordID   string `json:"record_id,omitempty"`
	Detail     string `json:"detail"`
	Suggestion string `json:"suggestion"`
}

// DriftSummary compares baseline vs candidate embedding distributions.
type DriftSummary struct {
	BaselinePath     string  `json:"baseline_path"`
	BaselineCount    int     `json:"baseline_count"`
	CentroidCosine   float64 `json:"centroid_cosine"`
	CentroidDriftPct float64 `json:"centroid_drift_pct"` // (1 - cosine) * 100
	MeanNormDelta    float64 `json:"mean_norm_delta"`
	DimensionMatch   bool    `json:"dimension_match"`
}

// Report aggregates vector index health metrics and findings.
type Report struct {
	Path             string        `json:"path"`
	TotalRows        int           `json:"total_rows"`
	ValidVectors     int           `json:"valid_vectors"`
	DominantDim      int           `json:"dominant_dim"`
	DimMismatches    int           `json:"dim_mismatches"`
	ZeroOrNaNVectors int           `json:"zero_or_nan_vectors"`
	Unnormalized     int           `json:"unnormalized_vectors"`
	DuplicatePairs   int           `json:"near_duplicate_pairs"`
	MinNorm          float64       `json:"min_norm"`
	MeanNorm         float64       `json:"mean_norm"`
	MaxNorm          float64       `json:"max_norm"`
	AvgPairCosine    float64       `json:"avg_pairwise_cosine"`
	HighCount        int           `json:"high_count"`
	MediumCount      int           `json:"medium_count"`
	LowCount         int           `json:"low_count"`
	Score            int           `json:"score"`
	Grade            string        `json:"grade"`
	Drift            *DriftSummary `json:"drift,omitempty"`
	Findings         []Finding     `json:"findings"`
}

// LoadRecords parses JSONL embedding rows (`vector`, `embedding`, or `values`).
func LoadRecords(path string) ([]Record, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	var recs []Record
	malformed := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 32*1024*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		raw := strings.TrimSpace(sc.Text())
		if raw == "" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(raw), &obj); err != nil {
			malformed++
			continue
		}
		id, _ := obj["id"].(string)
		if id == "" {
			id = fmt.Sprintf("row-%04d", lineNo)
		}
		text, _ := obj["text"].(string)
		vecRaw := obj["vector"]
		if vecRaw == nil {
			vecRaw = obj["embedding"]
		}
		if vecRaw == nil {
			vecRaw = obj["values"]
		}
		arr, ok := vecRaw.([]any)
		if !ok {
			malformed++
			continue
		}
		vec := make([]float64, len(arr))
		validNums := true
		for i, item := range arr {
			switch x := item.(type) {
			case float64:
				vec[i] = x
			default:
				validNums = false
			}
		}
		if !validNums {
			malformed++
			continue
		}
		recs = append(recs, Record{ID: id, Vector: vec, Text: text})
	}
	return recs, malformed, sc.Err()
}

// Audit checks an embedding JSONL file against 6 vector-DB health & drift rules (VK001-VK006).
func Audit(path string, opts Options) (*Report, error) {
	if opts.DupCosineThreshold <= 0 {
		opts.DupCosineThreshold = 0.985
	}
	if opts.AnisotropyWarn <= 0 {
		opts.AnisotropyWarn = 0.75
	}

	recs, malformed, err := LoadRecords(path)
	if err != nil {
		return nil, err
	}

	rep := &Report{
		Path:      path,
		TotalRows: len(recs) + malformed,
	}
	add := func(rule, sev, id, detail, sug string) {
		if len(rep.Findings) < 100 {
			rep.Findings = append(rep.Findings, Finding{
				RuleID:     rule,
				Severity:   sev,
				RecordID:   id,
				Detail:     detail,
				Suggestion: sug,
			})
		}
		switch sev {
		case "HIGH":
			rep.HighCount++
		case "MEDIUM":
			rep.MediumCount++
		case "LOW":
			rep.LowCount++
		}
	}

	if malformed > 0 {
		add("VK001", "HIGH", "",
			fmt.Sprintf("%d malformed JSONL row(s) missing valid numeric vector array.", malformed),
			"Drop or re-embed corrupted rows before upserting to your vector database.")
	}
	if len(recs) == 0 {
		rep.Score, rep.Grade = 0, "F"
		return rep, nil
	}

	// Determine dominant dimension
	dimCounts := make(map[int]int)
	for _, r := range recs {
		dimCounts[len(r.Vector)]++
	}
	bestDim, bestCnt := 0, 0
	for d, c := range dimCounts {
		if c > bestCnt || (c == bestCnt && d > bestDim) {
			bestDim, bestCnt = d, c
		}
	}
	rep.DominantDim = bestDim

	type unitVec struct {
		id string
		v  []float64
	}
	var validUnits []unitVec
	var centroid []float64
	if bestDim > 0 {
		centroid = make([]float64, bestDim)
	}

	minNorm := math.MaxFloat64
	maxNorm := 0.0
	normSum := 0.0
	seenIDs := make(map[string]bool)

	for _, r := range recs {
		if seenIDs[r.ID] {
			add("VK005", "MEDIUM", r.ID,
				fmt.Sprintf("duplicate vector ID %q will silently overwrite previous entry on upsert.", r.ID),
				"Ensure deterministic unique chunk IDs across documents.")
		}
		seenIDs[r.ID] = true

		// VK001: Dimension mismatch
		if len(r.Vector) != bestDim || len(r.Vector) == 0 {
			rep.DimMismatches++
			add("VK001", "HIGH", r.ID,
				fmt.Sprintf("vector dimension %d does not match dominant index dimension %d.", len(r.Vector), bestDim),
				"Re-embed with a single consistent embedding model before indexing.")
			continue
		}

		// VK002: NaN / Inf / Zero-norm dead vector
		norm, badFloat := l2Norm(r.Vector)
		if badFloat || norm < 1e-9 {
			rep.ZeroOrNaNVectors++
			add("VK002", "HIGH", r.ID,
				fmt.Sprintf("vector %q is zero-norm or contains NaN/Inf (norm=%.6f).", r.ID, norm),
				"Filter empty chunks and retry failed embedding API calls.")
			continue
		}

		rep.ValidVectors++
		if norm < minNorm {
			minNorm = norm
		}
		if norm > maxNorm {
			maxNorm = norm
		}
		normSum += norm

		// VK003: Unnormalized vector (L2 norm deviates from 1.0 by > 0.02)
		if math.Abs(norm-1.0) > 0.02 {
			rep.Unnormalized++
		}

		unit := make([]float64, bestDim)
		for i, x := range r.Vector {
			u := x / norm
			unit[i] = u
			centroid[i] += u
		}
		validUnits = append(validUnits, unitVec{id: r.ID, v: unit})
	}

	if rep.ValidVectors > 0 {
		rep.MinNorm = round4(minNorm)
		rep.MaxNorm = round4(maxNorm)
		rep.MeanNorm = round4(normSum / float64(rep.ValidVectors))
		for i := range centroid {
			centroid[i] /= float64(rep.ValidVectors)
		}
	}
	if rep.Unnormalized > 0 {
		add("VK003", "LOW", "",
			fmt.Sprintf("%d/%d vectors are not L2 unit-normalized (norm range %.4f..%.4f).", rep.Unnormalized, rep.ValidVectors, rep.MinNorm, rep.MaxNorm),
			"L2-normalize vectors before indexing if using inner-product (DOT) similarity.")
	}

	// Pairwise cosine similarity check (exact up to 500 vectors, deterministic stride sample if larger)
	sample := validUnits
	if len(sample) > 400 {
		step := len(sample) / 400
		var sub []unitVec
		for i := 0; i < len(sample) && len(sub) < 400; i += step {
			sub = append(sub, sample[i])
		}
		sample = sub
	}
	pairCount := 0
	cosSum := 0.0
	for i := 0; i < len(sample); i++ {
		for j := i + 1; j < len(sample); j++ {
			c := dot(sample[i].v, sample[j].v)
			cosSum += c
			pairCount++
			if c >= opts.DupCosineThreshold {
				rep.DuplicatePairs++
				if rep.DuplicatePairs <= 5 {
					add("VK004", "MEDIUM", sample[j].id,
						fmt.Sprintf("near-duplicate embedding pair (%s <-> %s, cosine=%.4f >= %.3f).", sample[i].id, sample[j].id, c, opts.DupCosineThreshold),
						"Deduplicate redundant chunks so top-K RAG retrieval stays diverse.")
				}
			}
		}
	}
	if pairCount > 0 {
		rep.AvgPairCosine = round4(cosSum / float64(pairCount))
		if rep.AvgPairCosine >= opts.AnisotropyWarn && len(sample) >= 5 {
			add("VK006", "HIGH", "",
				fmt.Sprintf("severe embedding anisotropy / cone collapse detected (avg pairwise cosine=%.4f >= %.2f).", rep.AvgPairCosine, opts.AnisotropyWarn),
				"Inspect embedding model/normalization or apply mean-centering (whitening); collapsed embeddings ruin top-K precision.")
		}
	}

	// Optional drift comparison against baseline file
	if opts.ComparePath != "" {
		baseRecs, _, err := LoadRecords(opts.ComparePath)
		if err != nil {
			return nil, fmt.Errorf("load baseline %s: %w", opts.ComparePath, err)
		}
		baseCentroid := make([]float64, bestDim)
		baseValid := 0
		baseNormSum := 0.0
		dimMatch := true
		for _, br := range baseRecs {
			if len(br.Vector) != bestDim {
				dimMatch = false
				continue
			}
			n, bad := l2Norm(br.Vector)
			if bad || n < 1e-9 {
				continue
			}
			baseValid++
			baseNormSum += n
			for i, x := range br.Vector {
				baseCentroid[i] += x / n
			}
		}
		ds := &DriftSummary{
			BaselinePath:   opts.ComparePath,
			BaselineCount:  baseValid,
			DimensionMatch: dimMatch,
		}
		if baseValid > 0 && rep.ValidVectors > 0 && dimMatch {
			for i := range baseCentroid {
				baseCentroid[i] /= float64(baseValid)
			}
			cNorm, _ := l2Norm(centroid)
			bNorm, _ := l2Norm(baseCentroid)
			cos := 0.0
			if cNorm > 1e-9 && bNorm > 1e-9 {
				cos = dot(centroid, baseCentroid) / (cNorm * bNorm)
			}
			ds.CentroidCosine = round4(cos)
			ds.CentroidDriftPct = round2((1.0 - cos) * 100.0)
			ds.MeanNormDelta = round4(rep.MeanNorm - baseNormSum/float64(baseValid))
			if ds.CentroidDriftPct >= 15.0 {
				add("VK006", "HIGH", "",
					fmt.Sprintf("major embedding distribution drift vs baseline (centroid cosine=%.4f, drift=%.2f%%).", ds.CentroidCosine, ds.CentroidDriftPct),
					"Verify embedding model version did not change silently; mixed-model indexes corrupt retrieval.")
			}
		} else if !dimMatch {
			add("VK001", "HIGH", "",
				"baseline and candidate embedding files have incompatible vector dimensions.",
				"Re-index the full corpus before switching embedding models.")
		}
		rep.Drift = ds
	}

	score := 100 - rep.HighCount*18 - rep.MediumCount*8 - rep.LowCount*3
	if score < 0 {
		score = 0
	}
	rep.Score = score
	switch {
	case score >= 90:
		rep.Grade = "A"
	case score >= 80:
		rep.Grade = "B"
	case score >= 70:
		rep.Grade = "C"
	case score >= 55:
		rep.Grade = "D"
	default:
		rep.Grade = "F"
	}
	return rep, nil
}

// TopKMatch stores a nearest-neighbor cosine search result.
type TopKMatch struct {
	ID     string  `json:"id"`
	Cosine float64 `json:"cosine"`
	Text   string  `json:"text,omitempty"`
}

// SearchTopK returns the top-K nearest valid vectors by cosine similarity to queryID.
func SearchTopK(recs []Record, queryID string, k int) ([]TopKMatch, error) {
	if k <= 0 {
		k = 5
	}
	var qv []float64
	for _, r := range recs {
		if r.ID == queryID {
			qv = r.Vector
			break
		}
	}
	if len(qv) == 0 {
		return nil, fmt.Errorf("query ID %q not found", queryID)
	}
	qn, bad := l2Norm(qv)
	if bad || qn < 1e-9 {
		return nil, fmt.Errorf("query vector %q has zero/invalid norm", queryID)
	}
	var matches []TopKMatch
	for _, r := range recs {
		if r.ID == queryID || len(r.Vector) != len(qv) {
			continue
		}
		rn, rbad := l2Norm(r.Vector)
		if rbad || rn < 1e-9 {
			continue
		}
		matches = append(matches, TopKMatch{
			ID:     r.ID,
			Cosine: round4(dot(qv, r.Vector) / (qn * rn)),
			Text:   r.Text,
		})
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].Cosine > matches[j].Cosine })
	if len(matches) > k {
		matches = matches[:k]
	}
	return matches, nil
}

func l2Norm(v []float64) (float64, bool) {
	sum := 0.0
	for _, x := range v {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, true
		}
		sum += x * x
	}
	return math.Sqrt(sum), false
}

func dot(a, b []float64) float64 {
	sum := 0.0
	for i := range a {
		sum += a[i] * b[i]
	}
	return sum
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
