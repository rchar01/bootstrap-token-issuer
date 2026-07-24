SHELL := /bin/sh
.DEFAULT_GOAL := help

APP_NAME := bootstrap-token-issuer
BINARY := issuer
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || printf dev)
IMAGE_REPOSITORY ?= codeberg.org/rch/bootstrap-token-issuer
IMAGE_TAG ?= $(VERSION)
IMAGE ?= $(IMAGE_REPOSITORY):$(IMAGE_TAG)
GIT_COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || printf unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
HELM_BOOTSTRAP_API_SERVER ?= https://10.0.0.1:6443
HELM_API_SERVER_CIDR ?= 10.0.0.1/32
HELM_API_SERVER_PROXY_CIDR ?= 10.0.0.2/32
DEV_CONTAINER_IMAGE ?= $(APP_NAME)-dev:go1.26
DEV_CONTAINER_PLATFORM ?= linux/amd64
USER_RUNTIME_DIR ?= $(if $(XDG_RUNTIME_DIR),$(XDG_RUNTIME_DIR),/run/user/$(shell id -u))
PODMAN_SOCKET ?= $(USER_RUNTIME_DIR)/podman/podman.sock
PODMAN_URL ?= unix://$(PODMAN_SOCKET)
PODMAN ?= podman --url $(PODMAN_URL)
CHART_DIR := ./charts/bootstrap-token-issuer
VALUES_DIR := ./deployments/bootstrap-token-issuer
COMMON_VALUES := $(VALUES_DIR)/values-common.yaml
TEST_VALUES := $(VALUES_DIR)/values-test.yaml
PLATFORMCTL_VERSION ?= v2.1.0
PLATFORMCTL_RELEASE_BASE_URL ?= https://codeberg.org/rch/platformctl/releases/download
PLATFORMCTL_BIN ?= $(shell command -v platformctl 2>/dev/null || printf '%s' '$(CURDIR)/.tmp/bin/platformctl')
PLATFORMCTL := $(PLATFORMCTL_BIN) --repo-root $(CURDIR) --config $(CURDIR)/platformctl.yaml
RELEASE_TOOLS_VERSION ?= v3.5.0
RELEASE_TOOLS_RELEASE_BASE_URL ?= https://codeberg.org/rch/release-tools/releases/download
RELEASE_TOOLS_BIN ?= $(shell command -v release-tools 2>/dev/null || printf '%s' '$(CURDIR)/.tmp/bin/release-tools')
KIND_FACTORY_PODMAN_SOCKET ?= /run/podman/podman.sock
KIND_BIN ?= $(CURDIR)/.tmp/bin/kind-v0.32.0
KUBECTL_1_29_BIN ?= $(CURDIR)/.tmp/bin/kubectl-v1.29.15
KUBECTL_1_35_BIN ?= $(CURDIR)/.tmp/bin/kubectl-v1.35.7
GO_TEST_ENV := GOTMPDIR=$(CURDIR)/.tmp/go-build
LDFLAGS := -s -w \
	-X codeberg.org/rch/bootstrap-token-issuer/internal/version.Version=$(VERSION) \
	-X codeberg.org/rch/bootstrap-token-issuer/internal/version.GitCommit=$(GIT_COMMIT) \
	-X codeberg.org/rch/bootstrap-token-issuer/internal/version.BuildDate=$(BUILD_DATE)

.PHONY: help fmt lint test test-unit test-integration check-podman-socket platformctl-install release-tools-install kind-tools-install chart-docs check-chart-docs check-chart-schema helm-lint verify-values helm-template render-test e2e-kind e2e-kind-1.29 e2e-kind-1.35 staging-validate build container-build container-push container-dev-build shell in-container verify release-check clean

.NOTPARALLEL: e2e-kind e2e-kind-1.29 e2e-kind-1.35

## Show available commands
help:
	@printf '%s\n' 'Available targets:'
	@awk '\
		/^[a-zA-Z0-9_.-]+:.*## / { \
			target = $$1; \
			sub(/:.*/, "", target); \
			help = $$0; \
			sub(/^[^#]*##[[:space:]]*/, "", help); \
			printf "  %-24s %s\n", target, help; \
			help = ""; \
			next; \
		} \
		/^## / { help = substr($$0, 4); next } \
		/^[a-zA-Z0-9_.-]+:/ { \
			if (help != "") { \
				target = $$1; \
				sub(/:.*/, "", target); \
				printf "  %-24s %s\n", target, help; \
				help = ""; \
			} \
		} \
	' $(MAKEFILE_LIST) | sort

fmt: ## Format Go source files
	gofmt -w ./cmd ./internal ./test

lint: ## Check Go formatting
	./hack/lint.sh

test: ## Run all Go tests
	mkdir -p .tmp/go-build
	$(GO_TEST_ENV) go test ./...

test-unit: ## Run unit tests only
	mkdir -p .tmp/go-build
	$(GO_TEST_ENV) go test ./cmd/... ./internal/...

test-integration: ## Run integration tests only
	mkdir -p .tmp/go-build
	$(GO_TEST_ENV) go test ./test/integration/...

platformctl-install: ## Install pinned platformctl release into .tmp/bin
	@set -e; \
	expected="$(PLATFORMCTL_VERSION)"; expected="$${expected#v}"; \
	if [ -x "$(PLATFORMCTL_BIN)" ]; then \
		actual="$$($(PLATFORMCTL_BIN) version 2>/dev/null || true)"; \
		actual="$${actual#v}"; \
		if [ "$$actual" = "$$expected" ]; then exit 0; fi; \
		case "$(PLATFORMCTL_BIN)" in \
			"$(CURDIR)/.tmp/bin/platformctl") ;; \
			*) printf 'platformctl version mismatch at %s: expected %s, got %s\n' "$(PLATFORMCTL_BIN)" "$$expected" "$$actual" >&2; exit 1 ;; \
		esac; \
	fi; \
	case "$$(uname -s)" in \
		Linux) os=linux ;; \
		Darwin) os=darwin ;; \
		*) printf 'unsupported platformctl OS: %s\n' "$$(uname -s)" >&2; exit 1 ;; \
	esac; \
	case "$$(uname -m)" in \
		x86_64|amd64) arch=amd64 ;; \
		aarch64|arm64) arch=arm64 ;; \
		*) printf 'unsupported platformctl architecture: %s\n' "$$(uname -m)" >&2; exit 1 ;; \
	esac; \
	archive="platformctl_$${os}_$${arch}.tar.gz"; \
	checksums="platformctl_checksums.txt"; \
	tmp_dir="$$(mktemp -d "$${TMPDIR:-/tmp}/platformctl.XXXXXX")"; \
	trap 'rm -rf "'"'"$$tmp_dir"'"'"' EXIT; \
	base_url="$(PLATFORMCTL_RELEASE_BASE_URL)/$(PLATFORMCTL_VERSION)"; \
	curl -fsSL "$${base_url}/$${archive}" -o "$${tmp_dir}/$${archive}"; \
	curl -fsSL "$${base_url}/$${checksums}" -o "$${tmp_dir}/$${checksums}"; \
	grep "  $${archive}$$" "$${tmp_dir}/$${checksums}" > "$${tmp_dir}/$${archive}.sha256sum"; \
	(cd "$${tmp_dir}" && sha256sum -c "$${archive}.sha256sum"); \
	tar -xzf "$${tmp_dir}/$${archive}" -C "$${tmp_dir}"; \
	mkdir -p "$$(dirname "$(PLATFORMCTL_BIN)")"; \
	install -m 0755 "$${tmp_dir}/platformctl" "$(PLATFORMCTL_BIN)"; \
	printf '%s\n' '$(PLATFORMCTL_VERSION)' > .tmp/platformctl-version

release-tools-install: ## Install pinned release-tools CLI into .tmp/bin
	@set -e; \
	plain_version="$(RELEASE_TOOLS_VERSION)"; plain_version="$${plain_version#v}"; \
	if [ -x "$(RELEASE_TOOLS_BIN)" ]; then \
		actual="$$($(RELEASE_TOOLS_BIN) version 2>/dev/null || true)"; \
		if [ "$$actual" = "release-tools $$plain_version" ] || [ "$$actual" = "release-tools v$$plain_version" ]; then exit 0; fi; \
		case "$(RELEASE_TOOLS_BIN)" in \
			"$(CURDIR)/.tmp/bin/release-tools") ;; \
			*) printf 'release-tools version mismatch at %s: expected %s, got %s\n' "$(RELEASE_TOOLS_BIN)" "$$plain_version" "$$actual" >&2; exit 1 ;; \
		esac; \
	fi; \
	case "$$(uname -s)" in \
		Linux) os=linux ;; \
		*) printf 'unsupported release-tools OS: %s\n' "$$(uname -s)" >&2; exit 1 ;; \
	esac; \
	case "$$(uname -m)" in \
		x86_64|amd64) arch=amd64 ;; \
		*) printf 'unsupported release-tools architecture: %s\n' "$$(uname -m)" >&2; exit 1 ;; \
	esac; \
	version="$${RELEASE_TOOLS_VERSION:-$(RELEASE_TOOLS_VERSION)}"; \
	plain_version="$${version#v}"; \
	asset="release-tools_$${plain_version}_$${os}_$${arch}"; \
	checksums=checksums.txt; \
	tmp_dir="$$(mktemp -d "$${TMPDIR:-/tmp}/release-tools.XXXXXX")"; \
	trap 'rm -rf "'"'"$$tmp_dir"'"'"' EXIT; \
	base_url="$(RELEASE_TOOLS_RELEASE_BASE_URL)/$${version}"; \
	curl -fsSL "$${base_url}/$${asset}" -o "$${tmp_dir}/$${asset}"; \
	curl -fsSL "$${base_url}/$${checksums}" -o "$${tmp_dir}/$${checksums}"; \
	grep "  $${asset}$$" "$${tmp_dir}/$${checksums}" > "$${tmp_dir}/$${asset}.sha256sum"; \
	(cd "$${tmp_dir}" && sha256sum -c "$${asset}.sha256sum"); \
	mkdir -p "$$(dirname "$(RELEASE_TOOLS_BIN)")"; \
	install -m 0755 "$${tmp_dir}/$${asset}" "$(RELEASE_TOOLS_BIN)"; \
	printf '%s\n' "$${version}" > .tmp/release-tools-version

kind-tools-install: ## Install pinned host Kind and kubectl clients into .tmp/bin
	INSTALL_DIR=$(CURDIR)/.tmp/bin ./hack/install-kind-tools.sh

chart-docs: platformctl-install ## Regenerate chart README with platformctl
	$(PLATFORMCTL) docs

check-chart-docs: platformctl-install ## Regenerate chart docs and verify they are committed
	$(PLATFORMCTL) check-docs

check-chart-schema: ## Validate chart values schema via helm lint
	helm lint $(CHART_DIR) --set bootstrap.apiServer=$(HELM_BOOTSTRAP_API_SERVER) --set networkPolicy.apiServerCIDRs[0]=$(HELM_API_SERVER_CIDR) --set networkPolicy.apiServerProxyCIDRs[0]=$(HELM_API_SERVER_PROXY_CIDR)

helm-lint: verify-values ## Compatibility alias for verify-values

verify-values: platformctl-install ## Verify deployment values overlays with platformctl
	$(PLATFORMCTL) verify-values

e2e-kind: e2e-kind-1.29 e2e-kind-1.35 ## Run all supported Kubernetes end-to-end tests

e2e-kind-1.29: kind-tools-install container-dev-build ## Run Kubernetes 1.29 end-to-end tests
	CONTAINER_HOST=unix://$(KIND_FACTORY_PODMAN_SOCKET) \
	DOCKER_HOST=unix://$(KIND_FACTORY_PODMAN_SOCKET) \
	KIND_FACTORY_PODMAN_SOCKET=$(KIND_FACTORY_PODMAN_SOCKET) \
	KIND_FACTORY_KIND_BIN=$(KIND_BIN) \
	KIND_FACTORY_KUBECTL_BIN=$(KUBECTL_1_29_BIN) \
	KIND_FACTORY_PROFILE=bootstrap-token-issuer-it \
	TOOLBOX_KUBECTL_BIN=/usr/local/bin/kubectl-1.29 \
	./hack/kind-e2e.sh

e2e-kind-1.35: kind-tools-install container-dev-build ## Run Kubernetes 1.35 end-to-end tests
	CONTAINER_HOST=unix://$(KIND_FACTORY_PODMAN_SOCKET) \
	DOCKER_HOST=unix://$(KIND_FACTORY_PODMAN_SOCKET) \
	KIND_FACTORY_PODMAN_SOCKET=$(KIND_FACTORY_PODMAN_SOCKET) \
	KIND_FACTORY_KIND_BIN=$(KIND_BIN) \
	KIND_FACTORY_KUBECTL_BIN=$(KUBECTL_1_35_BIN) \
	KIND_FACTORY_PROFILE=bootstrap-token-issuer-it-1-35 \
	TOOLBOX_KUBECTL_BIN=/usr/local/bin/kubectl-1.35 \
	./hack/kind-e2e.sh

staging-validate: ## Validate an installed issuer against a real cluster
	./hack/staging-validate.sh

build: ## Build the issuer binary
	mkdir -p bin
	go build -trimpath -ldflags '$(LDFLAGS)' -o bin/$(BINARY) ./cmd/issuer

check-podman-socket:
	@test -S "$(PODMAN_SOCKET)" || { printf 'rootless Podman socket is unavailable: %s\n' "$(PODMAN_SOCKET)" >&2; printf '%s\n' 'start it with: systemctl --user enable --now podman.socket' >&2; exit 1; }

container-build: check-podman-socket ## Build the container image
	$(PODMAN) build --platform linux/amd64 --target source-runtime -t $(IMAGE) -f Containerfile --build-arg VERSION=$(VERSION) --build-arg GIT_COMMIT=$(GIT_COMMIT) --build-arg BUILD_DATE=$(BUILD_DATE) .

container-push: container-build ## Build and push the container image
	$(PODMAN) push $(IMAGE)

container-dev-build: check-podman-socket ## Build the development toolbox image
	$(PODMAN) build --platform $(DEV_CONTAINER_PLATFORM) -t $(DEV_CONTAINER_IMAGE) -f Containerfile.dev .

shell: container-dev-build ## Open a shell in the development container
	PODMAN_SOCKET="$(PODMAN_SOCKET)" DEV_CONTAINER_IMAGE=$(DEV_CONTAINER_IMAGE) DEV_CONTAINER_SKIP_BUILD=1 ./scripts/devshell

in-container: container-dev-build ## Run COMMAND in the development container
	@test -n "$(strip $(COMMAND))" || { printf 'COMMAND is required, for example: make in-container COMMAND="make verify"\n' >&2; exit 1; }
	PODMAN_SOCKET="$(PODMAN_SOCKET)" DEV_CONTAINER_IMAGE=$(DEV_CONTAINER_IMAGE) DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container $(COMMAND)

helm-template: ## Render the Helm chart locally
	helm template bastion-token-issuer $(CHART_DIR) --namespace bastion-system -f $(COMMON_VALUES) -f $(TEST_VALUES)

render-test: platformctl-install ## Render chart with deployment test overlay via platformctl
	$(PLATFORMCTL) render --chart platform/bootstrap-token-issuer --overlay values-test.yaml

verify: platformctl-install ## Run repository verification checks
	./hack/verify.sh

release-check: ## Run full release verification including e2e
	./hack/release-check.sh

clean: ## Remove build artifacts
	rm -rf bin .tmp/go-build .tmp/go-mod .tmp/goreleaser .tmp/platformctl-src .tmp/platformctl-ref .tmp/platformctl-version .tmp/release-tools-version .tmp/bin/platformctl .tmp/bin/release-tools .tmp/bin/kind-v0.32.0 .tmp/bin/kubectl-v1.29.15 .tmp/bin/kubectl-v1.35.7
