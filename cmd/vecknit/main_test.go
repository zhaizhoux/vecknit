package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIVersionDemoAuditAndSearch(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"version"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "vecknit v") {
		t.Fatalf("version failed: %d %s", code, out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"demo"}, &out, &errBuf); code != 0 {
		t.Fatalf("demo failed: %d %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "VK001") || !strings.Contains(out.String(), "VK002") || !strings.Contains(out.String(), "VK006") {
		t.Fatalf("unexpected demo output:\n%s", out.String())
	}

	p := filepath.Join(t.TempDir(), "v.jsonl")
	_ = os.WriteFile(p, []byte("{\"id\":\"a\",\"vector\":[1,0]}\n{\"id\":\"b\",\"vector\":[0.9,0.1]}\n{\"id\":\"c\",\"vector\":[0,1]}\n"), 0o644)
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"search", p, "--id", "a", "--k", "2"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "1. b") {
		t.Fatalf("search failed: %d out=%s err=%s", code, out.String(), errBuf.String())
	}
}
