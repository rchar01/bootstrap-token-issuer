# Plan: Toolchain And Container Modernization

## Goal

Use one pinned Linux amd64 toolbox for development and release work, share one
production runtime definition between source and GoReleaser builds, and
strengthen release verification while preserving Kubernetes 1.29 as the client
baseline and adding an explicit Kubernetes 1.35 runtime lane.

## Scope

- Harden Make and release checks before changing image definitions.
- Keep `Containerfile.dev` as the combined development and release toolbox.
- Consolidate source and GoReleaser runtime packaging in `Containerfile`.
- Upgrade Go, Helm, GoReleaser, and eligible Go dependencies with immutable
  image digests and verified download checksums.
- Test Kubernetes 1.29 and 1.35 with matching kubectl clients and pinned Kind
  node images.
- Update documentation and release notes to match verified behavior.

## Non-Goals

- Do not merge development tools into the deployed issuer image.
- Do not claim support for Kubernetes 1.30 through 1.34 without test lanes.
- Do not upgrade Kubernetes Go modules beyond the 1.29 baseline.
- Do not migrate to GoReleaser `dockers_v2` while release builds use Podman's
  incomplete Buildx compatibility command.
- Do not publish a release as part of this work.

## Decisions

- Kubernetes Go modules remain at `v0.29.15`.
- Kubernetes 1.29 and 1.35 are the only claimed runtime minors.
- Helm moves to the latest verified Helm 4 release.
- Changes are implemented and committed in independently verified phases.
- Optional host-side platformctl and release-tools installers remain for now;
  the toolbox is still the canonical development and release environment.

## Phase 1: Verification Gates

- [x] Make `make lint` fail when Go files need formatting.
- [x] Propagate the selected rootless Podman socket into nested toolbox commands.
- [x] Extend `make release-check` to exercise release-tools, GoReleaser, and a
  complete snapshot in addition to source builds and runtime tests.
- [x] Clarify duplicate Make targets and generated-artifact cleanup without
  removing documented public workflows.
- [x] Run targeted shell, Make, and repository verification.
- [x] Commit the verified gate hardening.

## Phase 2: Runtime Packaging

- [x] Refactor `Containerfile` into source-build, shared runtime-base,
  GoReleaser-runtime, and source-runtime targets.
- [x] Pin the Go builder and distroless runtime by immutable digest.
- [x] Select explicit targets from Make, Kind, and GoReleaser callers.
- [x] Remove `Containerfile.release` after both runtime paths build.
- [x] Compare runtime image user, entrypoint, port, base, and binary behavior.
- [x] Commit the verified runtime consolidation.

## Phase 3: Pinned Toolbox Upgrade

- [x] Upgrade the toolbox and source builder to the latest verified Go 1.26
  patch release.
- [x] Upgrade to Helm 4 and the latest GoReleaser 2 release while retaining the
  supported legacy `dockers` pipe.
- [x] Install checksum-verified `kubectl-1.29` and `kubectl-1.35` binaries, with
  `kubectl` defaulting to the 1.29 baseline.
- [x] Keep current latest pins for helm-docs, platformctl, release-tools, and
  Debian Trixie's Podman package.
- [x] Assert every installed tool version during the toolbox build.
- [x] Commit the verified toolchain upgrade.

## Phase 4: Kubernetes Runtime Matrix

- [x] Keep the existing profile as the Kubernetes 1.29 baseline and pin its
  official Kind node image by digest.
- [x] Add a Kubernetes 1.35 profile pinned to its official Kind node image.
- [x] Split host-owned Kind lifecycle/image loading from toolbox-owned Helm and
  API contract validation.
- [x] Add `e2e-kind-1.29`, `e2e-kind-1.35`, and aggregate `e2e-kind` targets.
- [x] Select the matching kubectl binary in each lane.
- [x] Run both runtime lanes.
- [x] Commit the verified runtime matrix.

## Phase 5: Go Dependencies And Documentation

- [x] Update the Go language/toolchain declaration for Go 1.26.
- [x] Review and update the Prometheus client separately; do not run a broad
  `go get -u all`.
- [x] Run `go mod tidy` and review every module change.
- [x] Document the toolbox/runtime split, exact tool versions, Kubernetes 1.29
  and 1.35 support contract, Helm 4 workflow, and accepted GoReleaser
  deprecation.
- [x] Update `NEWS.md` and `CHANGELOG.md` without preparing or publishing a
  release tag.
- [x] Commit the verified dependency and documentation changes.

## Final Validation

- [x] Run formatting, lint, unit, integration, and repository verification.
- [x] Build the toolbox and assert all pinned versions.
- [x] Build both production image paths and compare their runtime contract.
- [x] Run GoReleaser config validation and a complete release-tools snapshot.
- [x] Run Helm 4 chart lint, template, package, and disposable OCI push checks.
- [x] Run Kubernetes 1.29 and 1.35 Kind lanes.
- [x] Run the complete ambient-free `make release-check`.
- [x] Run real-cluster staging validation when suitable access is available, or
  record it as an explicit remaining release risk.
- [x] Review the full commit series and final worktree.

## Progress Log

| Date | Update | Evidence |
| --- | --- | --- |
| 2026-07-24 | Plan created and implementation authorized. | User requested one-pass implementation, verification, and phased commits. |
| 2026-07-24 | Hardened current verification gates. | Shell syntax, lint success/failure paths, socket propagation, and `make release-check` passed, including snapshot and Kind E2E. |
| 2026-07-24 | Consolidated source and GoReleaser runtime packaging. | Source build, release snapshot, image metadata/history comparison, and Kind E2E passed against the shared distroless runtime. |
| 2026-07-24 | Upgraded the pinned development and release toolbox. | Go 1.26.5, Helm 4.2.3, kubectl 1.29.15/1.35.7, GoReleaser 2.17.0, and retained tool pins were asserted; verify, image build, and snapshot passed. |
| 2026-07-24 | Added Kubernetes 1.29 and 1.35 runtime lanes. | Both lane-specific tests and the ambient-free aggregate matrix passed; temporary Kind clusters and uniquely tagged host images were removed. |
| 2026-07-24 | Updated Go metadata and Prometheus dependencies. | Go now declares 1.26.0 with toolchain 1.26.5; Prometheus moved to 1.24.1; Kubernetes modules remained at 0.29.15; module changes were reviewed after tidy. |
| 2026-07-24 | Completed local modernization validation. | The ambient-free release check passed, Helm 4.2.3 pushed and pulled the packaged chart through a disposable OCI registry with matching digests, and staging validation remains unrun because no suitable kubeconfig was available. |
| 2026-07-24 | Corrected cleanup ownership and revoke validation after final review. | Generated clusters now use caller-unique names, explicit reuse clusters are preserved, repository tests cover lifecycle ownership, revoke requires `.revoked == true` plus an expected authentication rejection while administrative access remains healthy, and the ambient-free release check passed again across both runtime lanes with no leftover Kind clusters or temporary images. |
| 2026-07-24 | Completed final series review. | Independent patch review reported no remaining findings; real-cluster staging validation remains the documented operational risk. |

## Decision Log

| Date | Decision | Reason |
| --- | --- | --- |
| 2026-07-24 | Keep Kubernetes Go dependencies on 1.29 and test 1.29 plus 1.35 only. | Preserve the existing baseline while adding explicit modern-cluster evidence. |
| 2026-07-24 | Keep one development/release toolbox and a separate minimal runtime. | Avoid shipping compilers and release tools in the production image. |
| 2026-07-24 | Retain GoReleaser `dockers` on v2. | Podman 5.4 does not implement the Buildx interface required by `dockers_v2`. |
