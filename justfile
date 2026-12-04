# Show the available recipes.
default:
    @just --list --unsorted

# Run "golangci-lint" in all packages
lint:
    GOWORK=off golangci-lint run --timeout=10m

# Run "golangci-lint" in all packages with the go.work
local-lint:
    golangci-lint run --timeout=10m

# Run "go test ./..." in all packages
test:
    #!/usr/bin/env bash
    set -euo pipefail
    export GOWORK=off GOPROXY=direct GOSUMDB=off
    if [[ -f ./scripts/pre_test.sh ]]; then bash ./scripts/pre_test.sh; fi
    go test ./... -v -race -cover

# Run "go test ./..." in all packages with the go.work
local-test:
    go test ./... -v -race -cover

# Run "go mod tidy"
mod-tidy:
    GOWORK=off GOPROXY=direct GOSUMDB=off go mod tidy

# Run "go get -u -t ./..." and tidy afterwards
mod-update:
    #!/usr/bin/env bash
    set -euo pipefail
    export GOWORK=off GOPROXY=direct GOSUMDB=off
    go get -u -t ./...
    go get -u github.com/go-orb/go-orb@latest
    go mod tidy

# Update dependencies on all changed packages to the latest git commit
deps:
    GOSUMDB=off GOPROXY="direct" ./scripts/deps.sh main all
