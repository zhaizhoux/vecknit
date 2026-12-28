package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zhaizhoux/vecknit/internal/vec"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "audit":
		return runAudit(args[1:], stdout, stderr)
	case "search":
		return runSearch(args[1:], stdout, stderr)
	case "demo":
		return runDemo(stdout, stderr)
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "vecknit v%s\n", version)
		return 0
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "vecknit: unknown command %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `vecknit — Zero-Dependency Embedding & Vector-DB Health, Collapse & Drift Auditor

Usage:
  vecknit audit <vectors.jsonl> [flags]               Audit dimensions, zero/NaN, norms, dups, collapse & drift
  vecknit search <vectors.jsonl> --id <id> [--k 5]    Inspect exact top-K cosine nearest neighbors
  vecknit demo                                        Run 100% offline embedding health & model-drift demo
  vecknit version                                     Print version

Audit flags:
  --compare <baseline.jsonl>   Measure centroid cosine drift vs baseline snapshot
  --dup-threshold <float>      Near-duplicate cosine threshold (default: 0.985)
  --format table|md|json       Output format (default: table)
  --fail-on-high               Exit code 1 if HIGH findings > 0`)
}

func splitFlagsAndPositional(args []string, boolFlags map[string]bool) ([]string, []string) {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && !boolFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			pos = append(pos, a)
		}
	}
	return flags, pos
}

func runAudit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	compare := fs.String("compare", "", "baseline JSONL for drift comparison")
	dupThresh := fs.Float64("dup-threshold", 0.985, "near-duplicate cosine threshold")
	format := fs.String("format", "table", "table|md|json")
	failHigh := fs.Bool("fail-on-high", false, "exit 1 if HIGH findings > 0")

	flagArgs, posArgs := splitFlagsAndPositional(args, map[string]bool{"fail-on-high": true, "h": true, "help": true})
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}
	if len(posArgs) == 0 {
		fmt.Fprintln(stderr, "vecknit audit: vectors JSONL path is required")
		return 2
	}

	rep, err := vec.Audit(posArgs[0], vec.Options{
		DupCosineThreshold: *dupThresh,
		ComparePath:        *compare,
	})
	if err != nil {
		fmt.Fprintf(stderr, "vecknit: %v\n", err)
		return 2
	}
	switch strings.ToLower(*format) {
	case "table", "text":
		fmt.Fprint(stdout, vec.FormatTable(rep))
	case "md", "markdown":
		fmt.Fprint(stdout, vec.FormatMarkdown(rep))
	case "json":
		b, _ := vec.FormatJSON(rep)
		fmt.Fprintln(stdout, string(b))
	default:
		fmt.Fprintf(stderr, "vecknit: unsupported format %q\n", *format)
		return 2
	}
	if *failHigh && rep.HighCount > 0 {
		return 1
	}
	return 0
}

func runSearch(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	fs.SetOutput(stderr)
	id := fs.String("id", "", "query vector ID (required)")
	k := fs.Int("k", 5, "number of nearest neighbors")

	flagArgs, posArgs := splitFlagsAndPositional(args, map[string]bool{"h": true, "help": true})
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}
	if len(posArgs) == 0 || *id == "" {
		fmt.Fprintln(stderr, "vecknit search: vectors path and --id are required")
		return 2
	}
	recs, _, err := vec.LoadRecords(posArgs[0])
	if err != nil {
		fmt.Fprintf(stderr, "vecknit: %v\n", err)
		return 2
	}
	matches, err := vec.SearchTopK(recs, *id, *k)
	if err != nil {
		fmt.Fprintf(stderr, "vecknit: %v\n", err)
		return 2
	}
	for i, m := range matches {
		fmt.Fprintf(stdout, "%d. %-16s cosine=%.4f  %s\n", i+1, m.ID, m.Cosine, m.Text)
	}
	return 0
}

func runDemo(stdout, stderr io.Writer) int {
	tmp, err := os.MkdirTemp("", "vecknit-demo-*")
	if err != nil {
		fmt.Fprintf(stderr, "vecknit: %v\n", err)
		return 2
	}
	defer os.RemoveAll(tmp)

	basePath := filepath.Join(tmp, "v1-embeddings.jsonl")
	newPath := filepath.Join(tmp, "v2-embeddings.jsonl")
	_ = os.WriteFile(basePath, []byte(strings.Join([]string{
		`{"id":"doc-01","vector":[0.92,0.38,0.05,0.08],"text":"Authentication guide"}`,
		`{"id":"doc-02","vector":[0.85,0.50,0.12,0.10],"text":"Rate limit headers"}`,
		`{"id":"doc-03","vector":[0.70,0.68,0.15,0.14],"text":"Webhook retries"}`,
	}, "\n")+"\n"), 0o644)

	_ = os.WriteFile(newPath, []byte(strings.Join([]string{
		`{"id":"doc-01","vector":[0.05,0.95,0.28,0.12],"text":"Authentication guide"}`,
		`{"id":"doc-02","vector":[0.04,0.96,0.27,0.10],"text":"Authentication guide (duplicate)"}`,
		`{"id":"doc-03","vector":[0.10,1.85,0.40,0.20],"text":"Unnormalized chunk"}`,
		`{"id":"doc-04","vector":[0.08,0.94,0.31,0.11],"text":"Collapsed cone chunk"}`,
		`{"id":"doc-05","vector":[0.06,0.93,0.33,0.15],"text":"Collapsed cone chunk 2"}`,
		`{"id":"doc-dead","vector":[0.0,0.0,0.0,0.0],"text":"Empty chunk"}`,
		`{"id":"doc-wrong-model","vector":[0.5,0.5],"text":"Wrong embedding model dim"}`,
	}, "\n")+"\n"), 0o644)

	rep, err := vec.Audit(newPath, vec.Options{ComparePath: basePath})
	if err != nil {
		fmt.Fprintf(stderr, "vecknit demo: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, vec.FormatTable(rep))
	return 0
}
