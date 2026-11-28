BUILD_DIR = builds
BINARY_NAME = barnacle
MODULE = github.com/soerenschneider/$(BINARY_NAME)
CHECKSUM_FILE = checksum.sha256
SIGNATURE_KEYFILE = ~/.signify/github.sec

# Default fuzz time
FUZZTIME ?= 10s

# Reproducible builds: pin the compiler to the toolchain declared in go.mod, strip
# local paths and VCS metadata, and clear the build ID so identical sources yield
# identical binaries regardless of where they're built. -s -w strip the symbol table
# and DWARF data, which stack traces do not need.
export GOTOOLCHAIN = $(shell awk '/^toolchain/ {print $$2}' go.mod)
export CGO_ENABLED = 0
export GOFLAGS =
BUILD_FLAGS = -trimpath -buildvcs=false
LDFLAGS = -s -w -buildid= -X '$(MODULE)/internal.BuildVersion=$(VERSION)' -X '$(MODULE)/internal.CommitHash=$(COMMIT_HASH)'
GO_BUILD = go build $(BUILD_FLAGS) -ldflags="$(LDFLAGS)"

build: version-info
	$(GO_BUILD) -o $(BINARY_NAME) .

install: build
	cp $(BINARY_NAME) ~/bin/

generate:
	go generate ./...

# the race detector requires cgo
tests: export CGO_ENABLED = 1
tests:
	go test ./... -race -covermode=atomic -coverprofile=coverage.out
	go tool cover -html=coverage.out -o=coverage.html
	go tool cover -func=coverage.out -o=coverage.out

# Run all fuzz tests individually
fuzz:
	@echo "Discovering fuzz tests..."
	@go list -f '{{.ImportPath}}' ./... | while read pkg; do \
		tests=$$(go test -list=Fuzz $$pkg 2>/dev/null | grep '^Fuzz' || true); \
		if [ -n "$$tests" ]; then \
			echo "$$tests" | while read test; do \
				echo "Running $$test in $$pkg"; \
				go test -fuzz=^$$test$$ -fuzztime=$(FUZZTIME) $$pkg || echo "Failed: $$test"; \
			done; \
		fi; \
	done

# List all available fuzz tests
fuzz-list:
	@echo "Available fuzz tests:"
	@go list -f '{{.ImportPath}}' ./... | while read pkg; do \
		tests=$$(go test -list=Fuzz $$pkg 2>/dev/null | grep '^Fuzz' || true); \
		if [ -n "$$tests" ]; then \
			echo "$$pkg:"; \
			echo "$$tests" | sed 's/^/  - /'; \
		fi; \
	done

check: fmt-check vet tests

vet:
	go vet ./...

fmt:
	gofmt -l -w .

fmt-check:
	@out=$$(gofmt -l .); \
	if [ -n "$$out" ]; then echo "Not gofmt'ed:"; echo "$$out"; false; fi

lint:
	golangci-lint run

tidy:
	go mod tidy

clean:
	rm -rf ./$(BUILD_DIR) $(BINARY_NAME) coverage.out coverage.html

release: check-tree clean version-info cross-build checksums

# The checksums list bare file names, so "sha256sum -c" works in the download directory.
checksums:
	cd $(BUILD_DIR) && LC_ALL=C sha256sum $(BINARY_NAME)-* > $(CHECKSUM_FILE)

# Signs keyless and writes $(CHECKSUM_FILE).sigstore.json. The signature is only
# trusted when made by the release workflow, so this only runs in CI.
sign:
	@if [ "$$CI" != "true" ]; then \
		echo "keyless signatures are only trusted from the release workflow"; false; \
	fi
	cosign sign-blob --yes --bundle $(BUILD_DIR)/$(CHECKSUM_FILE).sigstore.json $(BUILD_DIR)/$(CHECKSUM_FILE)

# Optional. Run on the release tag after the release workflow has published it:
# rebuilds the release, checks that it is byte-identical to the published one, and
# adds a signify signature of the published checksums. Nothing the workflow uploaded
# is replaced, so its cosign signature stays valid.
signed-release: check-tag release
	gh release download "$(VERSION)" --pattern $(CHECKSUM_FILE) --output $(BUILD_DIR)/$(CHECKSUM_FILE).published --clobber
	cmp $(BUILD_DIR)/$(CHECKSUM_FILE) $(BUILD_DIR)/$(CHECKSUM_FILE).published || \
		{ echo 'Local build differs from the published release'; false; }
	pass keys/signify/github | signify -S -s $(SIGNATURE_KEYFILE) -m $(BUILD_DIR)/$(CHECKSUM_FILE)
	gh release upload "$(VERSION)" $(BUILD_DIR)/$(CHECKSUM_FILE).sig --clobber

check-tree:
	@test -z "$$(git status --porcelain)" || { echo 'Dirty work tree'; false; }

check-tag:
	@git describe --tags --exact-match >/dev/null || { echo 'HEAD is not a release tag'; false; }

# No cgo, so every target cross-compiles from any host.
cross-build: build-linux build-darwin

build-darwin: version-info
	GOOS=darwin GOARCH=arm64                $(GO_BUILD) -o $(BUILD_DIR)/$(BINARY_NAME)-darwin-arm64   .

build-linux: version-info
	GOOS=linux GOARCH=amd64 GOAMD64=v1      $(GO_BUILD) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64    .
	GOOS=linux GOARCH=arm GOARM=6           $(GO_BUILD) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-armv6    .
	GOOS=linux GOARCH=arm GOARM=7           $(GO_BUILD) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-armv7    .
	GOOS=linux GOARCH=arm64 GOARM64=v8.0    $(GO_BUILD) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-aarch64  .

version-info:
	$(eval VERSION ?= $(shell git describe --tags --abbrev=0 2>/dev/null || echo "dev"))
	$(eval COMMIT_HASH ?= $(shell git rev-parse HEAD 2>/dev/null || echo "unknown"))

pre-commit-init:
	pre-commit install

pre-commit-update:
	pre-commit autoupdate

.PHONY: build install generate tests fuzz fuzz-list check vet fmt fmt-check lint tidy clean release checksums sign signed-release check-tree check-tag cross-build build-darwin build-linux version-info pre-commit-init pre-commit-update
