#!/usr/bin/env bash
set -euo pipefail

printf 'building self-contained development toolbox\n'
make container-dev-build

printf 'running repository verification in development toolbox\n'
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container make verify

printf 'running make build in development toolbox\n'
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container make build

printf 'running direct go build in development toolbox\n'
mkdir -p bin
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container go build -trimpath -o bin/issuer-direct ./cmd/issuer

printf 'running make container-build in development toolbox\n'
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container make container-build

printf 'checking release-tools prerequisites in development toolbox\n'
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container release-tools doctor

printf 'checking GoReleaser configuration in development toolbox\n'
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container goreleaser check --config .goreleaser.yaml

printf 'building release snapshot in development toolbox\n'
DEV_CONTAINER_SKIP_BUILD=1 ./scripts/in-container env VERSION=0.0.0-test release-tools snapshot

printf 'running kind-factory-backed end-to-end smoke test\n'
kind_factory_podman_socket="${KIND_FACTORY_PODMAN_SOCKET:-/run/podman/podman.sock}"
if [[ ! -S "$kind_factory_podman_socket" ]]; then
	printf 'rootful Podman socket is unavailable: %s\n' "$kind_factory_podman_socket" >&2
	exit 1
fi
CONTAINER_HOST="unix://$kind_factory_podman_socket" \
	DOCKER_HOST="unix://$kind_factory_podman_socket" \
	KIND_FACTORY_PODMAN_SOCKET="$kind_factory_podman_socket" \
	./hack/kind-e2e.sh

printf 'release-check completed successfully\n'
