# Plan: Bastion Compatibility and Security Hardening

## Goal

Make `bootstrap-token-issuer` safe and compatible with the current bastion
runtime contract for per-user bootstrap and recovery
flows.

The target outcome is a simple Kubernetes-side service that can be reached only
through the Kubernetes API server service proxy, issues short-lived bootstrap
tokens with the required bastion bootstrap group, revokes them reliably, avoids
token leakage, and ships a least-privilege Helm deployment.

## Source Contract

Use the public bastion Kubernetes application requirements as the external
contract to satisfy.

Critical required values from that contract:

- issuer namespace: `bastion-system`
- Service: `bastion-token-issuer`
- Service port name: `http`
- ServiceAccount: `bastion-token-issuer`
- bootstrap token Secret namespace: `kube-system`
- bootstrap auth group: `system:bootstrappers:platform-users`
- issue endpoint: `POST /v1/bootstrap-token/issue`
- revoke endpoint: `POST /v1/bootstrap-token/revoke`

## Scope

- Runtime Go code in `internal/api`, `internal/app`, `internal/audit`,
  `internal/config`, `internal/issuer`, and `internal/kube`.
- Helm chart under `charts/bootstrap-token-issuer`.
- Validation scripts under `hack/` and tests under `internal/**` and `test/**`.
- Operator docs, chart docs, release notes, and runbooks that describe the
  issuer behavior.

## Non-Goals

- Do not add issuer-specific mTLS, JWT, Basic Auth, or separate app-layer
  credentials. Bastion authorization is through Kubernetes authn/authz on the
  API-server proxy path.
- Do not add Ingress, LoadBalancer, NodePort, or direct external exposure.
- Do not reintroduce old APIs such as `/v1/tokens`.
- Do not implement CSR approval or certificate signing here. That belongs to
  `bootstrap-cert-controller`.
- Do not broaden Secret RBAC beyond the minimum needed for issue and revoke.

## Current Context

- The project is a real Go service with Helm packaging and tests.
- The service already exposes the expected issue/revoke paths.
- The chart pins the expected Service name and port name through helpers.
- The service creates Kubernetes bootstrap token Secrets in `kube-system`.
- The live issue path passes `system:bootstrappers:platform-users` through
  `auth-extra-groups`.
- Audit logging redacts raw token IDs and emits `token_id_redacted=true`.
- Chart NetworkPolicy separates API server egress CIDRs from API-server proxy
  ingress source CIDRs. Direct namespace-based ingress is optional.
- Chart RBAC grants only `create` and `delete` on Secrets in `kube-system`.
- `ISSUER_BOOTSTRAP_API_SERVER` is required and validated as an HTTPS API
  server URL before startup.
- Bootstrap kubeconfig rendering uses typed client-go kubeconfig serialization.
- Durable security guidance lives in `docs/security.md`.

## Assumptions

- `platform-config` will deploy the chart into namespace `bastion-system` and
  provide real cluster values.
- Production clusters enable Kubernetes bootstrap token authentication on the
  API server.
- Production clusters enable `tokencleaner` or equivalent cleanup for expired
  bootstrap token Secrets.
- Kubernetes Secret encryption at rest is handled by cluster operators.
- Returning only the six-character token ID in `tokenId` is acceptable and safer
  than returning the full bearer token, because the bootstrap kubeconfig already
  contains the full `id.secret` token.

## Open Questions

- [x] Confirm whether `usage-bootstrap-signing=true` is needed. Recommendation:
  remove it unless kubeadm-style discovery signing is explicitly required.
- [ ] Confirm the production source ranges for API-server service proxy ingress
  into the issuer Service.
- [x] Decide whether direct same-namespace ingress should remain as an optional
  test/development mode. Recommendation: default production mode should allow
  only API-server proxy source ranges.
- [x] Confirm whether any operator workflow truly needs `get` on bootstrap token
  Secrets. Recommendation: remove `get` from runtime RBAC.

## Phase 1: Required Bootstrap Group

Goal: Ensure issued tokens authenticate with the bastion-specific bootstrap
group required by CSR approval.

Tasks:

- [x] Add a constant for `system:bootstrappers:platform-users` in the most local
  package that keeps the implementation simple.
- [x] Pass that group into `kube.RenderBootstrapSecret` from the live issue path
  in `internal/issuer/issuer.go`.
- [x] Add or update unit tests proving issued Secrets contain
  `auth-extra-groups: system:bootstrappers:platform-users`.
- [x] Update staging or kind validation to check `kubectl auth whoami` returns a
  group list containing `system:bootstrappers:platform-users`, if the Kubernetes
  version and command support group output reliably.

Acceptance criteria:

- [x] Every token issued by `POST /v1/bootstrap-token/issue` includes the
  required bastion bootstrap group.
- [x] No test-only path can issue a token that omits the group unless explicitly
  named as a negative test.

## Phase 2: Token Leakage Reduction

Goal: Prevent audit and operational logs from exposing raw bootstrap token IDs,
full tokens, token secrets, or returned kubeconfigs.

Tasks:

- [x] Change `internal/audit` so audit events do not emit raw `token_id`.
- [x] Prefer request ID, action, user, result, and a boolean such as
  `token_id_redacted=true` for correlation.
- [x] Ensure issue success logs do not include the full bootstrap token or
  `bootstrapKubeconfig`.
- [x] Ensure revoke logs do not include raw token IDs supplied by clients.
- [x] Add tests for audit output redaction if the logger can be tested cleanly.
- [x] Update `docs/security.md`, `docs/operations.md`, and `docs/runbook.md` to
  say raw token IDs are not logged.

Acceptance criteria:

- [x] Unit tests or reviewable test fixtures prove audit logs do not contain raw
  token IDs.
- [x] `grep` or equivalent review confirms no production log path writes the
  full bootstrap token, token secret, bootstrap kubeconfig, or raw token ID.

## Phase 3: Least-Privilege Secret RBAC

Goal: Remove unnecessary Secret read capability from the issuer runtime.

Tasks:

- [x] Remove `get` from Secret verbs in
  `charts/bootstrap-token-issuer/templates/role.yaml`, unless an explicit
  approved use case is recorded in the Decision Log.
- [x] Remove or stop using `SecretStore.GetSecret` in `internal/kube/client.go`
  if it becomes dead code.
- [x] Update readiness checks to verify only the verbs the runtime actually
  needs, likely `create` and `delete`.
- [x] Update unit tests for readiness behavior.
- [x] Update `hack/verify.sh` rendered RBAC expectations.
- [x] Update chart docs and security docs that currently mention `get`.

Acceptance criteria:

- [x] Rendered production chart grants only required verbs on Secrets in
  `kube-system`.
- [x] `/readyz` still fails when required `create` or `delete` permission is
  missing.
- [x] `/readyz` does not require broader permissions than runtime behavior.

## Phase 4: NetworkPolicy for API-Server Proxy Traffic

Goal: Make the chart NetworkPolicy match the actual service-proxy traffic path.

Tasks:

- [x] Add a value such as `networkPolicy.apiServerProxyCIDRs` for ingress source
  ranges used by API-server proxy traffic.
- [x] Make `networkPolicy.apiServerProxyCIDRs` required when
  `networkPolicy.enabled=true`.
- [x] Add placeholder guardrails for proxy CIDRs, similar to existing API server
  egress CIDR guardrails.
- [x] Update `templates/networkpolicy.yaml` to allow ingress from API server
  proxy CIDRs to the issuer service port.
- [x] Make direct namespace-based ingress optional if it remains useful for
  tests.
- [x] Update `values.yaml`, `values.schema.json`, chart README, chart template
  docs, and operations docs.
- [x] Update Helm lint/render verification commands to include proxy CIDRs.

Acceptance criteria:

- [x] Rendering fails when NetworkPolicy is enabled and proxy CIDRs are missing
  or placeholder values.
- [x] Rendering succeeds with real API server URL, egress CIDRs, and proxy
  ingress CIDRs.
- [x] The generated NetworkPolicy allows the API server proxy path and does not
  require direct external access to the Service.

## Phase 5: Bootstrap API Server URL Validation

Goal: Prevent generated kubeconfigs from embedding unsafe or malformed API
server endpoints.

Tasks:

- [x] Validate `ISSUER_BOOTSTRAP_API_SERVER` in `internal/config/config.go`.
- [x] Require `https` scheme.
- [x] Require non-empty host.
- [x] Reject URL userinfo.
- [x] Reject fragments.
- [x] Reject query strings unless a concrete cluster requirement is documented.
- [x] Reject paths unless a concrete cluster requirement is documented.
- [x] Add config unit tests for accepted and rejected values.
- [x] Add Helm schema or guardrail checks for obvious invalid values such as
  `http://...`.
- [x] Preserve the contract that the accepted URL string is written exactly into
  the generated bootstrap kubeconfig.

Acceptance criteria:

- [x] The service refuses to start with unsafe API server URLs.
- [x] Valid `https://host[:port]` values continue to work.
- [x] Generated kubeconfigs still contain the configured API server value.

## Phase 6: Safe Bootstrap Kubeconfig Rendering

Goal: Avoid YAML injection or malformed kubeconfigs from operator-controlled
fields.

Tasks:

- [x] Replace raw `fmt.Sprintf` YAML in `internal/issuer/kubeconfig.go` with
  typed kubeconfig structures and YAML marshaling, or enforce strict validation
  that makes current rendering safe.
- [x] Prefer a small implementation over pulling in unnecessary dependencies.
- [x] Add tests for cluster names and API server values that would break raw
  YAML if not handled safely.
- [x] Confirm the full bootstrap token appears only in the returned kubeconfig
  and not in logs.

Acceptance criteria:

- [x] Generated kubeconfig is valid YAML for accepted config values.
- [x] Tests cover newline, colon, quote, and comment-like input where relevant.
- [ ] Existing issue and staging validation flows still authenticate.

## Phase 7: Client-Facing Error Sanitization

Goal: Avoid leaking backend details while preserving useful validation errors.

Tasks:

- [x] Keep specific non-sensitive `400` validation errors.
- [x] Return generic messages for `5xx` dependency/internal errors, such as
  `dependency unavailable` or `internal error`.
- [x] Avoid echoing raw backend errors into API responses when they may contain
  Kubernetes object names, token IDs, or infrastructure details.
- [x] Keep detailed internal reasons in structured logs only after redaction.
- [x] Update API handler tests for response body expectations.

Acceptance criteria:

- [x] Client responses never include bootstrap kubeconfig, full token, token
  secret, or raw token ID.
- [x] Operators can still correlate failures with request IDs and redacted audit
  entries.

## Phase 8: Optional Token Secret Tightening

Goal: Reduce bootstrap token capabilities to the minimum needed for bastion CSR
submission.

Tasks:

- [x] Review whether `usage-bootstrap-signing=true` is needed for this design.
- [x] If not needed, remove `usage-bootstrap-signing` from rendered Secrets.
- [x] Keep `usage-bootstrap-authentication=true`.
- [x] Update tests and docs to describe the intended Secret fields.

Acceptance criteria:

- [ ] Tokens authenticate for CSR submission.
- [x] Tokens do not carry discovery-signing usage unless explicitly required.

Decision point resolved: `usage-bootstrap-signing` is omitted. This issuer uses
Kubernetes bootstrap-token bearer authentication for CSR submission and does not
depend on kubeadm discovery or `cluster-info` signing.

## Phase 9: Validation Scripts and Smoke Tests

Goal: Lock the bastion contract with repeatable local and staging checks.

Tasks:

- [x] Update `hack/staging-validate.sh` to assert the authenticated username is
  `system:bootstrap:<token-id>`.
- [x] Extend staging validation to assert the authenticated groups include
  `system:bootstrappers:platform-users`, if reliable with target `kubectl`.
- [ ] Confirm revoke deletes `kube-system/bootstrap-token-<id>` and that the
  kubeconfig stops authenticating after propagation.
- [x] Ensure scripts never print full issue responses or returned kubeconfigs.
- [x] Update `hack/verify.sh` for chart guardrails, RBAC, and NetworkPolicy
  expectations.

Acceptance criteria:

- [ ] `make staging-validate` proves issue, auth identity, required group,
  revoke, and post-revoke auth failure against a real non-production cluster.
- [x] Local verification catches chart regressions without needing production
  access.

## Phase 10: Documentation and Release Notes

Goal: Make the new behavior clear for platform operators and future agents.

Tasks:

- [x] Update `README.md` with the required bootstrap group and production
  NetworkPolicy values.
- [x] Update `docs/api.md` if response or error wording changes.
- [x] Update `docs/bootstrap-token-issuer-contract.md` to state that issued
  tokens include `system:bootstrappers:platform-users`.
- [x] Update `docs/security.md` with redaction, RBAC, Secret usage, and URL
  validation behavior.
- [x] Update `docs/operations.md` and `docs/runbook.md` with deployment and
  troubleshooting steps.
- [x] Regenerate chart docs if the repo workflow requires it.
- [x] Update `CHANGELOG.md` and `NEWS.md` if present for the release.

Acceptance criteria:

- [x] Docs match runtime behavior and rendered chart behavior.
- [x] A new operator can identify required control-plane flags, chart values,
  RBAC, and validation commands from docs alone.

## Final Verification

Run these before considering the issuer ready for bastion integration:

- [x] `make fmt`
- [x] `make test-unit`
- [x] `make test-integration`
- [x] `make test`
- [x] `make verify`
- [x] `make helm-lint`
- [x] `make helm-template`
- [x] `make check-chart-schema`
- [ ] `make check-chart-docs`
- [x] `git diff --check`
- [ ] `make staging-validate` against a real non-production cluster

If local dependencies are unavailable, record exactly which commands were not
run and why in the Progress Log.

## Readiness Gate

The project is bastion-ready only when all of these are true:

- [x] Issued tokens include `system:bootstrappers:platform-users`.
- [x] Audit and access logs do not expose raw token IDs, full tokens, token
  secrets, or bootstrap kubeconfigs.
- [x] Runtime RBAC is least privilege for Secret creation and deletion.
- [x] NetworkPolicy supports API-server service proxy ingress.
- [x] Unsafe bootstrap API server URLs are rejected.
- [x] Generated kubeconfig rendering is safe for accepted config values.
- [ ] Staging validation proves issue, auth, revoke, and post-revoke failure.
- [x] Documentation and release notes match the implemented behavior.

## Suggested Implementation Order

- [x] Phase 1 first: missing `auth-extra-groups` is the primary functional
  blocker for the bastion flow.
- [x] Phase 2 next: remove raw token ID logging before expanding validation.
- [x] Phase 3 and Phase 4 next: tighten deployment security before rollout.
- [x] Phase 5 and Phase 6 next: protect generated kubeconfigs.
- [x] Phase 7 through Phase 10 after core behavior is correct.
- [ ] Final verification and staging validation last.

## Progress Log

| Date | Update | Evidence |
| --- | --- | --- |
| 2026-06-20 | Plan created for coding-agent handoff. | User requested a root-level plan for `bootstrap-token-issuer`. |
| 2026-06-20 | Implemented remaining local bastion compatibility gaps. | Issued tokens include required bootstrap group; audit logs redact token IDs; Secrets omit kubeadm discovery signing usage; staging validation checks group membership. |
| 2026-06-20 | Local verification completed. | `make fmt`, `make test-unit`, `make test-integration`, `make test`, `make verify`, `make helm-lint`, `make helm-template`, `make check-chart-schema`, and `git diff --check` passed. `make check-chart-docs` reports the current generated README diff until committed; `make staging-validate` still requires a real non-production cluster. |
| 2026-06-21 | Closed locally proven plan items. | Direct namespace ingress remains optional for test/development only; `hack/verify.sh`, docs, chart docs, changelog, and news items are complete. Live-cluster source CIDR, CSR authentication, revoke propagation, and staging validation items remain open. |

## Decision Log

| Date | Decision | Reason |
| --- | --- | --- |
| 2026-06-20 | Keep issuer contract limited to Kubernetes API-server proxy access. | Matches the bastion runtime contract and avoids extra app-layer auth complexity. |
| 2026-06-20 | Omit `usage-bootstrap-signing` from issued Secrets. | Bastion CSR bootstrap only needs Kubernetes bootstrap-token bearer authentication and should not depend on kubeadm discovery behavior; this keeps the issuer portable across Kubernetes distributions such as RKE2. |
| 2026-06-21 | Keep direct namespace ingress as optional test/development mode. | Production defaults remain API-server proxy CIDR ingress only; direct same-namespace access is useful for controlled Helm tests and local validation without changing the bastion contract. |
