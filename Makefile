SHELL := /bin/bash
LATEST_VERSION := $(shell git describe --tags --always 2>/dev/null || echo "dev")
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILD_TIME := $(shell date +%s)
.DEFAULT_GOAL := build

INSTALL_DIR ?= $(HOME)/.local/bin
LDFLAGS_PKG = github.com/eureka-corp/aidx-cli/pkg
LDFLAGS = -X $(LDFLAGS_PKG).BuildVersion=$(LATEST_VERSION) \
          -X $(LDFLAGS_PKG).BuildCommit=$(COMMIT) \
          -X $(LDFLAGS_PKG).BuildTime=$(BUILD_TIME)

GOLANGCI_LINT_RUN = go run github.com/golangci/golangci-lint/cmd/golangci-lint@v1.63.4 run --timeout 6m

build:
	go build -ldflags '$(LDFLAGS)' -o aidx

install: build
	@mkdir -p $(INSTALL_DIR)
	cp aidx $(INSTALL_DIR)/aidx
	@echo "Installed aidx to $(INSTALL_DIR)/aidx"

lint:
	$(GOLANGCI_LINT_RUN)

lint-fix:
	$(GOLANGCI_LINT_RUN) --fix

test:
	go test -coverprofile c.out -v ./...

release-snapshot:
	go run github.com/goreleaser/goreleaser/v2@latest release --snapshot --skip=publish --clean

.PHONY: build install lint lint-fix test release-snapshot
