# slate — build and development tasks.
#
# Cross-compiled binaries are written to build/:
#   slate-linux-amd64, slate-linux-arm64
#   slate-windows-amd64.exe, slate-windows-arm64.exe
#   slate-darwin-amd64, slate-darwin-arm64
#
# `make` (or `make all`) builds all six release binaries.
# `make build` is an alias for `make all`; `make host` builds only the host.
# Run `make help` for a summary of all targets.

APP        := slate
BUILD_DIR  := build
VERSION    ?= dev
GO         ?= go
LDFLAGS    := -s -w -X main.version=$(VERSION)
SOURCE     := ./cmd/slate
GO_SOURCES := $(shell find . -type f -name '*.go' -not -path './$(BUILD_DIR)/*') go.mod go.sum
VERSION_STAMP := $(BUILD_DIR)/.version

HOST_OS    := $(shell $(GO) env GOOS)
HOST_ARCH  := $(shell $(GO) env GOARCH)
HOST_EXE   := $(if $(filter windows,$(HOST_OS)),.exe,)

LINUX_BINS  := $(BUILD_DIR)/$(APP)-linux-amd64 $(BUILD_DIR)/$(APP)-linux-arm64
WINDOWS_BINS := $(BUILD_DIR)/$(APP)-windows-amd64.exe $(BUILD_DIR)/$(APP)-windows-arm64.exe
DARWIN_BINS := $(BUILD_DIR)/$(APP)-darwin-amd64 $(BUILD_DIR)/$(APP)-darwin-arm64

.PHONY: all default build build-dir linux windows darwin host clean test vet fmt install help FORCE
.DEFAULT_GOAL := all

## all: Build all six release binaries (default target)
all: linux windows darwin

default: all

## build: Alias for `make all`
build: all

## linux: Build Linux amd64 and arm64 binaries
linux: $(LINUX_BINS)

## windows: Build Windows amd64 and arm64 binaries (.exe)
windows: $(WINDOWS_BINS)

## darwin: Build macOS amd64 and arm64 binaries
darwin: $(DARWIN_BINS)

build-dir:
	@mkdir -p $(BUILD_DIR)

$(VERSION_STAMP): FORCE | build-dir
	@if [ ! -f $@ ] || [ "$$(cat $@)" != "$(VERSION)" ]; then printf '%s\n' "$(VERSION)" > $@; fi

FORCE:

$(BUILD_DIR)/$(APP)-linux-amd64: $(GO_SOURCES) $(VERSION_STAMP) | build-dir
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $@ $(SOURCE)

$(BUILD_DIR)/$(APP)-linux-arm64: $(GO_SOURCES) $(VERSION_STAMP) | build-dir
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $@ $(SOURCE)

$(BUILD_DIR)/$(APP)-windows-amd64.exe: $(GO_SOURCES) $(VERSION_STAMP) | build-dir
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $@ $(SOURCE)

$(BUILD_DIR)/$(APP)-windows-arm64.exe: $(GO_SOURCES) $(VERSION_STAMP) | build-dir
	GOOS=windows GOARCH=arm64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $@ $(SOURCE)

$(BUILD_DIR)/$(APP)-darwin-amd64: $(GO_SOURCES) $(VERSION_STAMP) | build-dir
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $@ $(SOURCE)

$(BUILD_DIR)/$(APP)-darwin-arm64: $(GO_SOURCES) $(VERSION_STAMP) | build-dir
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $@ $(SOURCE)

# Build for the current host only.
## host: Build only the current host platform
host: | build-dir
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(APP)-$(HOST_OS)-$(HOST_ARCH)$(HOST_EXE) $(SOURCE)

## test: Run all unit tests
test:
	$(GO) test ./...

## vet: Run go vet
vet:
	$(GO) vet ./...

## fmt: Format the Go tree with gofmt
fmt:
	gofmt -w .

## install: Install the binary into GOBIN with the version stamp
install:
	$(GO) install -ldflags "$(LDFLAGS)" $(SOURCE)

## clean: Remove the build/ directory
clean:
	rm -rf $(BUILD_DIR)

## help: Show this help
help:
	@awk 'BEGIN { print "Usage: make <target> [VERSION=x.y.z]\n"; print "Targets:" } \
		/^## / { \
			line = substr($$0, 4); \
			i = index(line, ": "); \
			if (i > 0) printf "  %-10s %s\n", substr(line, 1, i - 1), substr(line, i + 2) \
		}' $(MAKEFILE_LIST)
