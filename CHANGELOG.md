# Changelog

All notable changes to `bootstrap-token-issuer` are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/)
and adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.3.1] - 2026-07-27

### Fixed

- fixed real-cluster staging validation with kubectl 1.35 by parsing one `auth whoami` JSON response and requiring typed, exact bootstrap group membership
- fixed release publication with the Podman-backed development toolbox by returning the pushed image digest in the format required by GoReleaser

## [0.3.0] - 2026-07-25

### Changed

- upgraded the digest-pinned Linux amd64 development and release toolbox to Go 1.26.5, Helm 4.2.3, GoReleaser 2.17.0, and matching Kubernetes 1.29 and 1.35 clients
- raised the Go module language requirement to 1.26.0 and set the preferred toolchain to Go 1.26.5
- consolidated source and GoReleaser production images on one digest-pinned distroless runtime definition
- added pinned Kubernetes 1.29 and 1.35 Kind lanes while retaining `v0.29.15` Kubernetes Go modules as the compatibility baseline
- upgraded `github.com/prometheus/client_golang` to `v1.24.1` and refreshed its required transitive dependencies

### Fixed

- routed outer and inner development-container image operations through the same rootless Podman socket and replaced the incompatible Bookworm client with Trixie's packaged Podman
- expanded `make release-check` to validate release-tools, GoReleaser snapshot packaging, and both supported Kubernetes lanes
- hardened Kind and staging revoke validation to require an explicit successful response and distinguish credential rejection from API or administrative access failures

## [0.2.0] - 2026-07-18

### Added

- added pinned `release-tools` and GoReleaser integration for Codeberg image and OCI Helm chart releases
- added secure external token mounting and ephemeral Podman registry authentication to the development container workflow
- added GoReleaser configuration for amd64 release images without standalone binary attachments

## [0.1.0] - 2026-04-13

### Added

- bastion-facing bootstrap token issue and revoke API with health, readiness, and optional metrics endpoints
- Helm chart for in-cluster bastion deployment in `bastion-system`
- runtime-backed smoke test using `kind-factory`
- example Forgejo Actions workflows for future CI and release automation
- `container-push` target in `Makefile`

### Changed

- bootstrap token generation now always uses the Kubernetes-required `[a-z0-9]{6}\.[a-z0-9]{16}` format
- readiness now verifies only required Secret `create` and `delete` permissions through `SelfSubjectAccessReview`
- kind-factory smoke now authenticates with the returned bootstrap kubeconfig before revoke and expects authentication failure after revoke
- added `make staging-validate` for real-cluster pre-production contract validation
- NetworkPolicy configuration now separates API server egress CIDRs from API-server proxy ingress source CIDRs
- generated bootstrap kubeconfigs are rendered through typed client-go kubeconfig serialization
- issued tokens now include the bastion bootstrap group `system:bootstrappers:platform-users`
- bootstrap token Secrets now omit kubeadm discovery signing usage and keep only bearer authentication usage
- audit events now redact raw token IDs and emit `token_id_redacted=true` instead
- platformctl workflow now uses `platformctl/v1beta1` config and installs pinned `v2.1.0` release artifacts instead of building from source
- added a separate `Containerfile.dev` toolbox image with `make shell` and `make in-container` while keeping `Containerfile` as the minimal runtime image
- Forgejo workflow files are example-only under `docs/examples/forgejo/`; no active `.forgejo/workflows/` automation is configured
- standardized on Kubernetes API server service proxy access path `services/bastion-token-issuer:http/proxy/...`
- aligned runtime smoke and docs to bastion access and recovery workflows instead of broader enrollment framing
- chart image defaults now use `codeberg.org/rch/bootstrap-token-issuer`
- chart render now falls back to `.Chart.AppVersion` when `image.tag` is empty
- release verification now covers `./hack/verify.sh`, maintained build paths, container builds, and `kind-factory` smoke
- CI planning switched from Woodpecker to Forgejo Actions examples

### Fixed

- chart rendering now fails for placeholder production values and non-`ClusterIP` service types
- chart rendering now rejects unsafe non-HTTPS bootstrap API server URLs
- client-facing internal service errors are sanitized while detailed reasons remain in audit logs
- staging validation now verifies the required bootstrap group and avoids printing raw token IDs
- corrected bastion proxy contract documentation to match live Kubernetes behavior
- fixed `hack/kind-e2e.sh` POST path execution by avoiding `timeout` on shell function `kctl`
- added failure-path test coverage for invalid request bodies, missing issuer wiring, TTL validation, collision exhaustion, and revoke of absent secrets
