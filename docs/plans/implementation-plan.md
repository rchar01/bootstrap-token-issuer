# Implementation Plan

This document tracks the remaining work to take `bootstrap-token-issuer` from a passing release gate to a production-ready release.

## Current Baseline

Already completed:

- bastion service-proxy contract corrected and validated against live Kubernetes behavior
- `kind-factory` adopted as the only supported runtime-backed test lifecycle owner
- `./hack/release-check.sh` runs the main build, test, chart, container, and smoke verification flow
- runtime-backed smoke test verifies the exact Kubernetes API server service-proxy path for issue and revoke
- docs and chart contract aligned to the bastion-only integration model

## Status Model

Use these states when updating this file:

- `pending`: not started yet
- `in-progress`: currently being worked on
- `done`: completed and verified
- `blocked`: waiting on an external dependency or decision

## Must Have Before Production

### 1. Automate the existing verification gate

Status: `pending`

Goal:

- run the existing verification flow automatically on pushes and pull requests instead of relying on manual local execution only

Scope:

- add repository CI configuration when Forgejo Actions or another CI target is configured
- run at least `./hack/verify.sh` in CI
- decide where `./hack/kind-e2e.sh` runs:
  - on every protected-branch change
  - on a gated/manual workflow
  - or on a scheduled workflow if runtime cost is too high

Exit criteria:

- active CI is committed to the repo
- failures in formatting, tests, chart validation, and binary build checks block merges/releases

Completed so far:

- added example Forgejo workflows under `docs/examples/forgejo/`
- documented local verification as the current supported gate

Remaining:

- configure active CI with a real runner
- decide whether runtime-backed smoke runs in CI, a gated workflow, or a scheduled workflow
- ensure failures in formatting, tests, chart validation, and binary build checks block merges/releases

### 2. Add failure-path test coverage

Status: `done`

Goal:

- increase confidence in negative paths and contract enforcement, not just happy-path behavior

Scope:

- `internal/api/handlers_test.go`
  - invalid JSON body
  - oversized request body
  - `Issuer == nil` behavior
  - service error to HTTP status mapping for `409`, `503`, and `500`
- `internal/issuer`
  - `ttlSeconds=0` uses default TTL
  - TTL below minimum is rejected
  - TTL above maximum is rejected
  - collision exhaustion returns conflict after retry limit
  - revoke of an already absent Secret returns `revoked=false`
- add or extend tests only where the current package boundaries already fit

Exit criteria:

- the new failure-path tests are committed
- `make test` still passes cleanly

Completed:

- added API handler tests for invalid JSON, oversized request bodies, missing issuer wiring, and service error mapping
- added issuer tests for default TTL behavior, min/max TTL rejection, collision exhaustion, and revoke of an absent Secret
- verified with targeted package tests and `./hack/verify.sh`

### 3. Finalize real image publishing and release inputs

Status: `in-progress`

Goal:

- replace placeholder/local-only image assumptions with a real release artifact flow

Scope:

- publish images to the intended registry
- decide final image naming and tag strategy
- update chart defaults in `charts/bootstrap-token-issuer/values.yaml`
- update install and release docs to use the real image location

Exit criteria:

- the chart points at a real published image location
- install docs describe the supported release image flow
- a clean install works without relying on local image tags

Completed so far:

- chart defaults now point to `codeberg.org/rch/bootstrap-token-issuer`
- chart render uses `.Chart.AppVersion` when `image.tag` is empty
- added `container-push` target for `make`
- added an example Forgejo release workflow under `docs/examples/forgejo/release.yml.example`
- updated README and release docs for published image flow

Remaining:

- publish first tagged image with configured registry access
- configure active release automation or keep manual publishing as the documented release path
- verify clean install against published tag instead of local image

### 4. Decide production replica and disruption posture

Status: `pending`

Goal:

- remove ambiguity around single-replica production behavior

Scope:

- decide whether the recommended production shape is:
  - single replica with a relaxed or disabled PDB
  - or multiple replicas with a stricter PDB
- reflect the decision in chart defaults and docs

Exit criteria:

- replica/PDB behavior is intentional and documented
- the recommended production shape is obvious from the chart and docs

### 5. Adopt `platformctl` chart workflow with `deployments/` values

Status: `pending`

Goal:

- make this repository a proper `platformctl` consumer by keeping the upstream chart in `charts/` and adding deployment values under `deployments/`

Target layout:

- `charts/bootstrap-token-issuer/`
- `deployments/bootstrap-token-issuer/values-common.yaml`
- `deployments/bootstrap-token-issuer/values-test.yaml`
- `platformctl.yaml`

Scope:

- add `deployments/bootstrap-token-issuer/` with shared and test overlay values
- move reusable Helm test inputs out of ad hoc script flags and into deployment values where possible
- add `platformctl.yaml` with one mirrored group:
  - `name: platform`
  - `chartRoot: charts`
  - `valuesRoot: deployments`
  - `structure: service`
- install and pin `platformctl` in local and CI workflows
- update `Makefile` chart targets to use `platformctl`:
  - `chart-docs`
  - `check-chart-docs`
  - `helm-lint`
  - add chart-value verification and test render targets as needed
- refactor `hack/verify.sh` to keep only bastion-specific assertions that are not owned by `platformctl`
- update docs to describe `charts/` plus `deployments/` as the maintained chart and values layout

Exit criteria:

- `platformctl docs` works against this repo
- `platformctl check-docs` works against this repo
- `platformctl verify-values` works against this repo
- `platformctl render --chart platform/bootstrap-token-issuer --overlay values-test.yaml` succeeds
- `./hack/verify.sh` passes using deployment values instead of duplicated inline Helm flags where practical
- CI uses pinned `platformctl` for chart docs and deployment-values verification
- docs clearly describe the new `deployments/bootstrap-token-issuer/` workflow

Recommended order:

1. Add `platformctl.yaml`
2. Add `deployments/bootstrap-token-issuer/values-common.yaml`
3. Add `deployments/bootstrap-token-issuer/values-test.yaml`
4. Wire `Makefile` chart targets to `platformctl`
5. Refactor `hack/verify.sh`
6. Update CI to install and use pinned `platformctl`
7. Update docs and release checklist

## Should Have Soon After

### 6. Expand chart verification coverage

Status: `pending`

Goal:

- make the release gate assert the main security and operational chart guarantees, not just RBAC and required values

Scope:

- extend `./hack/verify.sh` to assert rendered manifests include:
  - non-root execution
  - read-only root filesystem
  - dropped capabilities
  - `allowPrivilegeEscalation: false`
  - `seccompProfile: RuntimeDefault`
  - expected probes
  - expected Service contract
  - expected NetworkPolicy behavior when enabled

Exit criteria:

- chart regressions in the production baseline fail verification early

### 7. Expand runtime-backed smoke coverage

Status: `pending`

Goal:

- cover the remaining contract-critical runtime checks that matter in production

Scope:

- verify `/readyz`
- verify `/metrics` when metrics are enabled
- add an optional smoke mode that exercises `networkPolicy.enabled=true`
- keep the bastion service-proxy path as the release-blocking contract check

Exit criteria:

- runtime smoke covers health, readiness, issue, revoke, and optional metrics/network-policy checks

### 8. Add production-focused observability

Status: `pending`

Goal:

- expose enough signals to operate the service without inspecting logs for everything

Scope:

- add issuer-specific counters for:
  - successful issues
  - successful revokes
  - failures by action and reason/code
- document basic alert/reporting ideas in operations docs

Exit criteria:

- operators can distinguish traffic volume from issue/revoke success and failure rates

## Hardening Later

### 9. Add supply-chain release checks

Status: `pending`

Goal:

- improve trust in the published container artifact

Scope:

- generate an SBOM for release images
- run container vulnerability scanning
- decide whether to sign images and attach provenance/attestations

Exit criteria:

- the release process includes at least basic artifact inspection and scanning

### 10. Define and test the Kubernetes support matrix

Status: `done`

Goal:

- make version support explicit instead of implied

Scope:

- retain Kubernetes 1.29 as the EOL compatibility baseline
- support Kubernetes 1.35 through a separate pinned runtime lane
- make no support claim for intermediate minors without dedicated evidence

Exit criteria:

- docs state that Kubernetes 1.29 and 1.35 are the tested targets
- matching kubectl and pinned Kind lanes verify both targets

## Suggested Order

1. Automate CI for the current gate
2. Add failure-path tests
3. Finalize real image publishing and chart defaults
4. Decide replica/PDB production posture
5. Adopt `platformctl` chart workflow with `deployments/` values
6. Expand chart and smoke verification
7. Add observability improvements
8. Add supply-chain and support-matrix hardening
