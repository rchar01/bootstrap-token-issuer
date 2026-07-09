#!/usr/bin/env bash
set -euo pipefail

printf 'installing pinned platformctl\n'
make platformctl-install

printf 'running repository verification\n'
./hack/verify.sh

printf 'running make build\n'
make build

printf 'running direct go build\n'
mkdir -p bin
go build -trimpath -o bin/issuer-direct ./cmd/issuer

printf 'running make container-build\n'
make container-build

printf 'running kind-factory-backed end-to-end smoke test\n'
./hack/kind-e2e.sh

printf 'release-check completed successfully\n'
