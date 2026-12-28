# Contributing to vecknit

1. Keep `go.mod` strictly zero-dependency (Go 1.22+ standard library only).
2. Run `gofmt -w .`, `go vet ./...`, `go test -count=1 -race -cover ./...`, and `./scripts/smoke.sh`.
