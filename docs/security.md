# Security

## Security Model

This service issues bastion access and recovery credentials, so it should be treated as security-sensitive.

## Trust Boundary

The bastion-facing trust boundary is the Kubernetes API server.

- bastion authenticates to Kubernetes using its kubeconfig
- bastion reaches the issuer through the API server service proxy
- issuer does not require a separate bastion JWT or client certificate

Any change that adds issuer-specific request credentials is a bastion integration change.

## Secret Handling

Bootstrap tokens are stored as Secrets in `kube-system`.

Kubernetes bootstrap tokens have a fixed upstream format: `[a-z0-9]{6}\.[a-z0-9]{16}`. The first six characters are the public token ID and the sixteen characters after the dot are the secret component.

The service:

- creates correctly typed bootstrap-token Secrets
- sets `usage-bootstrap-authentication=true`
- sets `auth-extra-groups=system:bootstrappers:platform-users`
- omits `usage-bootstrap-signing` because bastion CSR bootstrap does not use kubeadm discovery or `cluster-info` signing
- annotates them with user, reason, and timestamps
- returns the full bootstrap token only inside the generated bootstrap kubeconfig on issue
- does not expose the token secret again after creation

## Generated Kubeconfig

The returned bootstrap kubeconfig embeds:

- the exact configured `ISSUER_BOOTSTRAP_API_SERVER`
- cluster CA data loaded from `ISSUER_BOOTSTRAP_CA_FILE`
- the issued bootstrap token

Because the kubeconfig contains the active bootstrap token, callers should treat it as a secret.

`ISSUER_BOOTSTRAP_API_SERVER` is validated before startup. It must be an HTTPS URL with a host and optional numeric port. It must not contain user info, a path, query string, or fragment. This prevents generated kubeconfigs from sending bootstrap bearer tokens to malformed or unintended endpoints.

## Logging Rules

Never log:

- the full bootstrap token
- the bootstrap kubeconfig
- the token secret
- full issue API responses, because they contain the bootstrap kubeconfig

Use request IDs and `token_id_redacted=true` audit markers for correlation. Raw token IDs are not logged.

Client-facing internal errors are intentionally generic. Detailed backend reasons are kept in audit logs so operators can debug dependency failures without exposing Kubernetes internals to callers.

## Credential Commit Boundary

The issuer renders the kubeconfig and serializes the complete issue response before creating the Secret. Deterministic local response-construction failures therefore cannot orphan a valid credential. Secret creation commits the issue operation; the subsequent HTTP write has ambiguous delivery semantics and is never treated as proof that the client did not receive the credential.

Conditional compensation, if required by a future deterministic post-create step, must use both the created Secret UID and resource version. A stale cleanup attempt must preserve a changed or replacement Secret, and cleanup failures must remain observable through sanitized errors. The current issue path performs no fallible local construction after create.

Kubernetes create transport errors are not proof of non-creation. If the API response is lost, the issuer has neither a trustworthy UID/resource version nor permission to read the candidate Secret. It reports a redacted uncertain outcome and neither retries that token ID nor performs an unconditional delete. This can leave an undisclosed credential until TTL expiry, but avoids disclosing a collision or deleting another writer's replacement.

## Pod Hardening

The deployment and chart use a restricted-style baseline:

- non-root execution
- dropped Linux capabilities
- read-only root filesystem
- `allowPrivilegeEscalation: false`
- `seccompProfile: RuntimeDefault`

The Helm test pod is also hardened and does not mount a ServiceAccount token. Because the default NetworkPolicy only allows API-server proxy ingress, the direct-Service Helm test pod is rendered only when direct ingress from the release namespace is explicitly enabled through `networkPolicy.allowedIngressNamespaces`.

## RBAC

The issuer runtime RBAC remains least privilege:

- `create`
- `delete`

on `secrets` in `kube-system`.

UID/resourceVersion preconditions are part of the existing Kubernetes Secret `delete` operation and do not require `get`, `list`, `watch`, `update`, or `patch` permission for the issuer identity.

Readiness uses `SelfSubjectAccessReview` to verify that these Secret permissions are usable. This does not create or delete bootstrap token Secrets.

The standalone chart names this capability `capability-k8s-bootstrap-token-issuer` and labels it using the same capability conventions used by downstream platform RBAC charts.

## Network Policy

The chart defaults to explicit API server egress CIDRs rather than broad outbound HTTPS. Because bastion reaches this service through the Kubernetes API server service proxy, ingress policy must allow the API server or control-plane source CIDRs, not just the bastion namespace.

Operators must set:

- `networkPolicy.apiServerCIDRs` to the real API server destination ranges used by the issuer for Kubernetes API calls
- `networkPolicy.apiServerProxyCIDRs` to the real API server or control-plane source ranges used for proxied service ingress

`networkPolicy.allowedIngressNamespaces` is optional and defaults to empty. Use it only when direct pod-to-Service access is intentionally supported, such as a controlled Helm test or local validation flow.

## Supply Chain

The Linux amd64 development toolbox installs pinned Helm, helm-docs, kubectl, GoReleaser, platformctl, and release-tools artifacts with checksum verification. Release credentials remain outside the image and repository. Image operations use the host's rootless Podman socket, which must be exposed only to trusted toolbox code because it grants control over the user's Podman service.

Keep third-party tooling pins reviewed during releases and do not reintroduce unused request-auth dependencies such as issuer-specific JWT handling.

## Control Plane Prerequisites

Production clusters must enable Kubernetes bootstrap token authentication on the API server and should enable `tokencleaner` or equivalent cleanup so expired bootstrap token Secrets are removed.

Secret encryption at rest is strongly recommended because active bootstrap token secrets are stored as Kubernetes Secrets.

The required `platform-config` workflow defined by `staging-validation.md` blocks production rollout until it passes against the public release artifacts; it does not block release publication. `make staging-validate` is the reference application validator, while platform-config owns artifact provenance, deployment, NetworkPolicy enforcement checks, redacted evidence, cleanup, and rollback. Kind-based validation covers chart rendering, service proxy behavior, RBAC, and bootstrap token authentication, but real clusters are still needed to validate CNI NetworkPolicy behavior and API-server/control-plane source ranges.
