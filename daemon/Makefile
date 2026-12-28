.PHONY: build test lint fmt fmt-check clean cross-compile

BINARY_DAEMON=aelion-daemon
BINARY_CTL=daemonctl
OUT_DIR=bin
GO=go
BUILD_VERSION ?=
RELEASE_PUBKEY ?= $(or $(AELION_RELEASE_PUBKEY),$(AELION_RELEASE_PUBLIC_KEY),$(RELEASE_PUBLIC_KEY))
LDFLAGS_VALUES := -s -w
ifneq ($(strip $(RELEASE_PUBKEY)),)
LDFLAGS_VALUES += -X github.com/Aelion-Solutions/aelion-cloud/pkg/updater.ReleasePublicKeyBase64=$(RELEASE_PUBKEY)
endif
ifneq ($(strip $(BUILD_VERSION)),)
LDFLAGS_VALUES += -X github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version.BuildVersion=$(BUILD_VERSION)
endif
LDFLAGS := -trimpath -ldflags "$(LDFLAGS_VALUES)"

build:
	mkdir -p $(OUT_DIR)
	$(GO) build $(LDFLAGS) -o $(OUT_DIR)/$(BINARY_DAEMON)$(EXE) ./cmd/aelion-daemon
	$(GO) build $(LDFLAGS) -o $(OUT_DIR)/$(BINARY_CTL)$(EXE) ./cmd/daemonctl

test:
	$(GO) test ./...

test-coverage:
	$(GO) test -coverprofile=coverage.out -covermode=atomic ./...
	-$(GO) tool cover -func=coverage.out

lint:
	node ../scripts/daemon-lint.mjs golangci

fmt:
	node ../scripts/daemon-lint.mjs fmt

fmt-check:
	node ../scripts/daemon-lint.mjs fmt-check

clean:
	rm -rf $(OUT_DIR)

cross-compile:
	mkdir -p $(OUT_DIR)
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o $(OUT_DIR)/$(BINARY_DAEMON)-linux-amd64 ./cmd/aelion-daemon
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o $(OUT_DIR)/$(BINARY_CTL)-linux-amd64 ./cmd/daemonctl
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o $(OUT_DIR)/$(BINARY_DAEMON)-linux-arm64 ./cmd/aelion-daemon
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o $(OUT_DIR)/$(BINARY_CTL)-linux-arm64 ./cmd/daemonctl
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o $(OUT_DIR)/$(BINARY_DAEMON)-windows-amd64.exe ./cmd/aelion-daemon
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o $(OUT_DIR)/$(BINARY_CTL)-windows-amd64.exe ./cmd/daemonctl

# Windows-friendly empty EXE suffix when not set
ifeq ($(OS),Windows_NT)
EXE=.exe
else
EXE=
endif
