# Plan: Production Readiness Fixes

## Goal

Make `bootstrap-token-issuer` production-ready for the narrow bastion service-proxy contract by fixing bootstrap token correctness, preventing unsafe chart installs, strengthening readiness, and expanding runtime verification.

## Scope

- Fix Kubernetes bootstrap token generation and validation.
- Harden Helm chart values and guardrails.
- Improve readiness checks for Kubernetes API/RBAC dependency health.
- Extend kind-factory smoke testing for generated bootstrap credentials.
- Validate the service-proxy contract on a real non-production Kubernetes cluster before production rollout.
- Update operator, security, and release documentation.

## Non-Goals

- Do not add issuer-specific mTLS or JWT request authentication.
- Do not reintroduce the old `/v1/tokens` API.
- Do not add Ingress or public exposure patterns.
- Do not broaden issuer RBAC beyond required Secret operations in `kube-system` unless required for safe readiness checks.

## Current Context

- Kubernetes bootstrap tokens must match `[a-z0-9]{6}\.[a-z0-9]{16}`.
- Current code exposes token ID and token secret lengths through environment configuration.
- Chart defaults include placeholder API server and NetworkPolicy CIDR values.
- `/readyz` currently checks only loaded config and client initialization.
- `hack/kind-e2e.sh` already tests issue/revoke through the Kubernetes API server service proxy.

## Assumptions

- `kind-factory` remains the supported local runtime smoke-test owner.
- Production callers reach this service only through the Kubernetes API server service proxy.
- Production clusters use bootstrap token authentication and appropriate bootstrap RBAC.
- Secret encryption at rest is handled by cluster operators, not this service.

## Open Questions

- [ ] Confirm whether production should require `replicaCount >= 2` or only document it as a recommended override.
- [ ] Decide how production deploys the chart: published chart artifact, vendored chart package, or platform deployment repository checkout.
- [ ] Decide whether image references are pinned by immutable digest for production environments.

## Tasks

### Token Correctness

- [x] Remove external token length configurability from runtime config and chart-facing behavior.
- [x] Generate only 6-character token IDs and 16-character token secrets.
- [x] Validate revoke token IDs as exactly `[a-z0-9]{6}`.
- [x] Update tests that currently bless custom token lengths.
- [x] Add tests for full bootstrap token format.

### Helm Safety Rails

- [x] Fail chart rendering when `bootstrap.apiServer` is empty or left as the placeholder value.
- [x] Fail chart rendering when NetworkPolicy API server CIDRs are empty or left as placeholder values.
- [x] Restrict `service.type` to `ClusterIP` in the chart schema.
- [x] Update verification script to cover placeholder failures and service type guardrails.

### Readiness

- [x] Add a Kubernetes dependency readiness check that verifies issuer Secret permissions without creating real token Secrets.
- [x] Wire the dependency check into `/readyz`.
- [x] Add tests for ready, dependency unavailable, and permission denied cases.

### kind-factory E2E

- [x] Keep issue/revoke service-proxy smoke coverage.
- [x] Add an authentication check using the returned bootstrap kubeconfig when possible.
- [ ] Add temporary test-only bootstrap RBAC in the e2e script if needed for a harmless API check. Not needed: `kubectl auth whoami` verifies the authenticated user identity without extra bootstrap RBAC.
- [x] Verify the generated credential no longer works after revoke if the check is reliable.

### Real Cluster Staging

- [x] Build a test image and push it to a non-production registry.
- [x] Deploy the chart to a real non-production Kubernetes cluster through the Kubernetes API server service proxy path.
- [x] Verify the Helm release creates the expected Deployment, Service, ServiceAccount, and kube-system Role/RoleBinding.
- [x] Verify `/readyz` through the API server service proxy.
- [x] Verify issue/revoke through the bastion runtime without logging token or kubeconfig contents.
- [x] Verify issued bootstrap token Secrets include `system:bootstrappers:platform-users`.
- [x] Verify a bootstrap kubeconfig can complete bastion user enrollment when paired with external bootstrap CSR RBAC and an external CSR approver.
- [ ] Promote staging bootstrap CSR RBAC into the platform deployment repository instead of leaving it as manual cluster state.
- [ ] Promote chart deployment into the platform deployment repository instead of using a manual Helm command.
- [ ] Add a platform smoke check for issue/revoke through the API server service proxy.
- [ ] Fix or parameterize NetworkPolicy egress for clusters whose API server uses a non-443 port.
- [ ] Run one more clean real-cluster validation from a fresh install after managed deployment exists.

### Documentation

- [x] Document Kubernetes bootstrap token auth prerequisites.
- [x] Document `tokencleaner` or equivalent cleanup expectations.
- [x] Document real production Helm values and placeholder guardrails.
- [x] Document kind-factory coverage and when a real staging cluster is still needed.
- [x] Document the real-cluster staging validation flow without sensitive deployment details such as private hostnames, IP addresses, kubeconfigs, tokens, or registry access material.
- [ ] Document uninstall/rollback expectations for the Helm release and bootstrap CSR RBAC.

### Verification

- [x] Run `make fmt`.
- [x] Run `make test`.
- [x] Run `./hack/verify.sh`.
- [x] Run `make build`.
- [x] Run `make container-build` when local container tooling is available.
- [x] Run `./hack/kind-e2e.sh` when `kind-factory`, `kubectl`, `helm`, and `podman` are available.
- [x] Run a real non-production Kubernetes validation for issue/revoke and bastion enrollment.
- [ ] Run the real non-production Kubernetes validation from managed platform deployment automation.

## Progress Log

| Date | Update | Evidence |
| --- | --- | --- |
| 2026-05-27 | Plan created. | User requested implementation plan and start. |
| 2026-05-27 | Token format, Helm guardrails, readiness checks, kind-factory smoke, and docs updated. | `internal/issuer`, `internal/config`, `internal/kube`, `charts/bootstrap-token-issuer`, `hack/kind-e2e.sh`, `docs`; `make test-unit` passed. |
| 2026-05-27 | Verification completed. | `make fmt`, `make test`, `./hack/verify.sh`, `make build`, `make container-build`, `./hack/kind-e2e.sh`, and `git diff --check` passed. |
| 2026-05-27 | Added real-cluster staging validation path. | `hack/staging-validate.sh`, `make staging-validate`, staging docs; `bash -n hack/staging-validate.sh`, `make help`, `./hack/verify.sh`, and `git diff --check` passed. |
| 2026-07-07 | Real non-production Kubernetes validation passed for the service-proxy issuer path. | Built and pushed a dev image to a non-production registry, deployed the chart with Helm, verified service-proxy readiness, issue/revoke, bootstrap token group projection, and bastion user enrollment with an external CSR approver. |
| 2026-07-25 | Documented the managed staging handoff contract. | `docs/staging-validation.md` defines platform-config ownership, candidate provenance, assertion IDs, redacted evidence, and required cleanup and rollback behavior without claiming that the external workflow is implemented. |

## Decision Log

| Date | Decision | Reason |
| --- | --- | --- |
| 2026-05-27 | Use `kind-factory` for primary runtime smoke coverage and require real staging validation before production rollout. | kind covers chart/service/RBAC/proxy behavior; real clusters validate CNI, endpoint, and control-plane differences. |
| 2026-07-07 | Treat the real non-production result as dev integration evidence, not a product release. | The service path works, but production still needs managed deployment, immutable version/digest pinning, NetworkPolicy hardening, automated platform smoke checks, and rollback documentation. |
