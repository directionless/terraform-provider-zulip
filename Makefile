# Build and test terraform-provider-zulip. `make help` lists the targets.

# The version baked into the binary: the nearest tag, how many commits past
# it, the commit, and "-dirty" with uncommitted changes. "dev" before the
# first commit.
VERSION ?= $(or $(shell git describe --tags --always --dirty 2>/dev/null),dev)

BINARY := terraform-provider-zulip
LDFLAGS := -s -w -X main.version=$(VERSION)

# Static, path-free binaries, the same wherever they're built.
export CGO_ENABLED := 0
GOBUILD := go build -trimpath -ldflags '$(LDFLAGS)'

# Pinned; to move it, `go list -m golang.org/x/vuln@latest` and write that
# version here, never @latest.
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.10.0

# The golangci-lint version CI installs. Locally it comes from Homebrew, which
# doesn't pin, so `make lint` warns when yours differs. To move it, change it
# here and in .github/workflows/test.yml.
GOLANGCI_LINT_VERSION := 2.15.0

# Release builds, as GOOS/GOARCH: what the provider registry serves.
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 freebsd/amd64
DIST := dist
# The registry wants the version without its "v".
REL_VERSION = $(patsubst v%,%,$(VERSION))

# `make oci` stages the provider for an OpenTofu oci_mirror here: an OCI
# image layout, tagged with the version (OCI tags can't hold "+", so build
# metadata takes "_"). Not in $(DIST), whose files all go on the release.
OCI_LAYOUT := oci-layout
OCI_TAG = $(subst +,_,$(REL_VERSION))

# The CLI the acceptance tests drive.
TOFU ?= $(shell command -v tofu)

.PHONY: help hooks build install test testacc testserver-up testserver-down lint guard vuln check dist oci clean release-major release-minor release-patch

help:
	@echo "make hooks            use .githooks/ in this clone (once per clone)"
	@echo "make build            build ./$(BINARY) for this machine"
	@echo "make install          go install it, for a dev_overrides block in ~/.tofurc"
	@echo "make test             unit tests with the race detector"
	@echo "make testacc          start a Zulip server in containers and run the acceptance tests"
	@echo "make testserver-down  remove that Zulip server"
	@echo "make lint             golangci-lint (gofmt, vet, staticcheck, ...) and go mod tidy"
	@echo "make guard            no secrets, home paths or big files in git"
	@echo "make vuln             govulncheck (needs the network)"
	@echo "make check            lint, guard, test and vuln: what CI runs"
	@echo "make dist             registry-format zips, SHA256SUMS and manifest in $(DIST)/"
	@echo "make oci              those zips as an OpenTofu OCI provider artifact in $(OCI_LAYOUT)/ (needs oras)"
	@echo "make release-patch|minor|major   tag the next version and push the tag"
	@echo "version: $(VERSION)"

# Git then runs .githooks/pre-commit (make lint guard) and .githooks/pre-push
# (make test vuln).
hooks:
	git config core.hooksPath .githooks

build:
	$(GOBUILD) -o $(BINARY) .

install:
	go install -trimpath -ldflags '$(LDFLAGS)' .

# The race detector needs cgo everywhere but macOS.
test:
	CGO_ENABLED=1 go test -race ./...

# The acceptance tests create real bots on a real Zulip server, which
# scripts/zulip-test-server runs in containers (Docker or Apple's container).
# The server stays up between runs, since it takes minutes to start; remove
# it with `make testserver-down`.
#
# TF_ACC_PROVIDER_HOST: the test harness names providers registry.terraform.io/...
# by default, which OpenTofu rejects for the reattached test providers.
testacc: testserver-up
	@[ -n "$(TOFU)" ] || { echo "tofu not found: brew install opentofu"; exit 1; }
	. ./.testserver/env && TF_ACC=1 TF_ACC_TERRAFORM_PATH="$(TOFU)" \
		TF_ACC_PROVIDER_HOST=registry.opentofu.org TF_ACC_PROVIDER_NAMESPACE=hashicorp \
		go test ./internal/provider -run 'TestAcc' -v -count=1 -timeout 30m

testserver-up:
	scripts/zulip-test-server up

testserver-down:
	scripts/zulip-test-server down

lint:
	@command -v golangci-lint >/dev/null || { echo "golangci-lint not found: brew install golangci-lint"; exit 1; }
	@v=$$(golangci-lint version --short); [ "$$v" = "$(GOLANGCI_LINT_VERSION)" ] || \
		echo "warning: golangci-lint $$v here, CI uses $(GOLANGCI_LINT_VERSION)"
	golangci-lint run ./...
	go mod tidy -diff

guard:
	scripts/guard

vuln:
	go run $(GOVULNCHECK) ./...

check: lint guard test vuln

# The layout OpenTofu's and Terraform's registries expect: one zip per
# platform holding terraform-provider-zulip_v<version>, a SHA256SUMS of the
# zips and manifest, and the manifest saying which plugin protocol the
# provider speaks. The release workflow signs SHA256SUMS with GPG when it
# has a key.
dist:
	rm -rf ./$(DIST)
	@set -e; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=""; [ $$os = windows ] && ext=.exe; \
		dir=$(DIST)/build/$${os}_$${arch}; \
		echo "building $$os/$$arch"; \
		GOOS=$$os GOARCH=$$arch $(GOBUILD) -o $$dir/$(BINARY)_v$(REL_VERSION)$$ext .; \
		(cd $$dir && zip -q -X ../../$(BINARY)_$(REL_VERSION)_$${os}_$${arch}.zip *); \
	done
	rm -rf ./$(DIST)/build
	printf '{"version":1,"metadata":{"protocol_versions":["6.0"]}}\n' > $(DIST)/$(BINARY)_$(REL_VERSION)_manifest.json
	cd $(DIST) && shasum -a 256 *.zip $(BINARY)_$(REL_VERSION)_manifest.json > $(BINARY)_$(REL_VERSION)_SHA256SUMS
	@cat $(DIST)/$(BINARY)_$(REL_VERSION)_SHA256SUMS

# The layout OpenTofu's oci_mirror installs from
# (https://opentofu.org/docs/cli/oci_registries/provider-mirror/): an image
# index with artifactType application/vnd.opentofu.provider, pointing at one
# manifest per platform with artifactType
# application/vnd.opentofu.provider-target, whose only layer is that
# platform's release zip as archive/zip. Docker can't build this: it always
# packs layers as tars. Built from $(DIST), so run `make dist` first. The
# release workflow copies it to GHCR with `oras cp`.
oci:
	@command -v oras >/dev/null || { echo "oras not found: brew install oras"; exit 1; }
	@ls $(DIST)/$(BINARY)_$(REL_VERSION)_*.zip >/dev/null 2>&1 || { echo "no $(REL_VERSION) zips in $(DIST)/: make dist first"; exit 1; }
	rm -rf ./$(OCI_LAYOUT)
	@set -e; tags=""; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; \
		(cd $(DIST) && oras push \
			--artifact-type application/vnd.opentofu.provider-target \
			--artifact-platform $$os/$$arch \
			--oci-layout ../$(OCI_LAYOUT):$${os}_$${arch} \
			$(BINARY)_$(REL_VERSION)_$${os}_$${arch}.zip:archive/zip); \
		tags="$$tags $${os}_$${arch}"; \
	done; \
	oras manifest index create \
		--artifact-type application/vnd.opentofu.provider \
		--oci-layout $(OCI_LAYOUT):$(OCI_TAG) $$tags

clean:
	rm -rf ./$(BINARY) ./$(DIST) ./$(OCI_LAYOUT)

# Cut a release: bump the newest vX.Y.Z tag, tag HEAD with it and push the
# tag, which starts .github/workflows/release.yml. Only from main, matching
# origin/main, so every tag is a commit on main.
release-major release-minor release-patch:
	@[ "$$(git rev-parse --abbrev-ref HEAD)" = main ] || { echo "releases are cut from main"; exit 1; }
	@[ -z "$$(git status --porcelain --untracked-files=no)" ] || { echo "uncommitted changes"; exit 1; }
	git fetch --tags origin main
	@[ "$$(git rev-parse HEAD)" = "$$(git rev-parse origin/main)" ] || { echo "local main doesn't match origin/main: pull or push first"; exit 1; }
	@gh api 'repos/{owner}/{repo}/immutable-releases' >/dev/null 2>&1 || \
		echo "warning: couldn't confirm immutable releases are on. Turn them on with: gh api -X PUT 'repos/{owner}/{repo}/immutable-releases'"
	@last=$$(git describe --tags --abbrev=0 --match 'v[0-9]*' 2>/dev/null || echo v0.0.0); \
	next=$$(echo "$$last" | awk -F. -v part=$(@:release-%=%) '{ \
		sub(/^v/, "", $$1); \
		if (part == "major") { $$1++; $$2 = 0; $$3 = 0 } \
		else if (part == "minor") { $$2++; $$3 = 0 } \
		else { $$3++ } \
		printf "v%d.%d.%d", $$1, $$2, $$3 }'); \
	echo "$$last -> $$next"; \
	git tag -a "$$next" -m "$$next" && git push origin "$$next"
