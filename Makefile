SHELL := bash

# Build output is ignored scratch state. The Makefile, the workflows and the
# release scripts all take this one name; change the default in all of them.
DIST ?= dist

# The describe pair excludes milestone and pre-release tags (C6.2).
# Without a release tag, stamp dev rather than a bare commit hash.
VERSION := $(shell git describe --tags --match 'v[0-9]*.[0-9]*.[0-9]*' --exclude 'v*[!0-9.]*' --dirty 2>/dev/null || echo dev)
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

# Every shell script the repo carries. The pre-commit hook checks only the
# files a commit touches; this list is what `make lint`, and so CI's lint
# job, checks in full. -x follows the `source` in contrib/promote-stable and
# contrib/publish-unstable.
SHELLCHECK_FILES := .envrc contrib/check-commit-msg contrib/check-gofumpt contrib/lib/binary-flake.sh contrib/promote-stable contrib/publish-unstable contrib/release contrib/update-vendor-hash scripts/install.sh

.PHONY: fmt lint test race check docs-check hooks deps build cross-compile changelog release-notes

fmt:
	gofumpt -w .

lint:
	shellcheck -x $(SHELLCHECK_FILES)
	golangci-lint run

test:
	go test ./...

# -race needs cgo, so set it here: CI may export CGO_ENABLED=0 for every job.
race:
	CGO_ENABLED=1 go test -race ./...

check: lint test

# lds documents itself with LDS (brief, decision 10): check its own docs
# with the binary built from this checkout. An error finding exits 1;
# advisory findings never fail the run. CI runs it as its own step.
# The second line fails unless `lds init` reports "already current", so the
# committed READMEs and .lds/manifest.yaml match what init renders. It
# compares init's output, not `git status`, so other uncommitted work in a
# developer's tree does not fail it. When it fails, init has created the
# missing files: review them and commit them.
docs-check:
	CGO_ENABLED=0 go run ./cmd/lds check
	@out=$$(CGO_ENABLED=0 go run ./cmd/lds init) && test "$$out" = "lds init: already current" \
		|| { echo "$$out"; echo "docs-check: lds init is not current" >&2; exit 1; }

# Both hook types on purpose (C6.6): the commit-msg hook does not install
# with the default stage.
hooks:
	pre-commit install --hook-type pre-commit --hook-type commit-msg

# Exit 1 means the helper refreshed flake.nix. Other failures stop the target.
deps:
	go mod tidy
	contrib/update-vendor-hash || [ $$? -eq 1 ]

# CGO_ENABLED=0 everywhere in this file (and in CI, and in the Nix package)
# is load-bearing, not a default we happened to keep (C1.1): it's what
# makes the single-static-binary/cross-compile promise hold regardless of
# later dependency choices. In particular it constrains any future SQLite
# dependency to a pure-Go driver (modernc.org/sqlite), never
# mattn/go-sqlite3.
build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/lds ./cmd/lds

cross-compile:
	@mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/lds-darwin-arm64 ./cmd/lds
	CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/lds-linux-amd64  ./cmd/lds

# CHANGELOG.md is generated per-release, never committed (C6.3): the tag is
# the only human action, and git-cliff derives everything else from the
# conventional-commit history. `changelog` writes the full history for
# attachment as a release asset; `release-notes` writes just the slice
# belonging to TAG, header-stripped, for the GitHub release body.
changelog:
	@mkdir -p $(DIST)
	git-cliff --output $(DIST)/CHANGELOG.md

# TAG may name a tag that already exists (CI, where the push of the tag is
# what started us) or one about to be cut (a local dry run before tagging).
# Those need different git-cliff selections, so probe for the ref first.
release-notes:
	@test -n "$(TAG)" || { echo "error: TAG is required, e.g. make release-notes TAG=v0.1.0" >&2; exit 1; }
	@mkdir -p $(DIST)
	@if git rev-parse -q --verify "refs/tags/$(TAG)" >/dev/null; then \
		git-cliff --current --strip header --output $(DIST)/RELEASE_NOTES.md; \
	else \
		git-cliff --unreleased --tag "$(TAG)" --strip header --output $(DIST)/RELEASE_NOTES.md; \
	fi
