# Architecture

## Overview

`bootstrap-token-issuer` is a stateless in-cluster HTTP service used by bastion automation through the Kubernetes API server service proxy.

The service:

- issues Kubernetes bootstrap token Secrets in `kube-system`
- returns a short-lived bootstrap kubeconfig to the caller
- revokes bootstrap tokens by deleting the corresponding Secret

## Request Flow

Issue flow:

1. bastion calls the issuer through the Kubernetes API server service proxy
2. request middleware assigns a request ID and records access metrics
3. API layer validates `user`, `reason`, and `ttlSeconds`
4. issuer layer generates a bootstrap token and expiration
5. issuer renders and validates the bootstrap kubeconfig
6. API adapter constructs and serializes the complete credential response
7. issuer atomically creates the bootstrap token Secret in `kube-system`
8. API writes the preconstructed response

Secret creation is the issue-operation commit point. Kubeconfig rendering and JSON serialization are deterministic local work and happen before it, so those failures cannot leave an undisclosed credential. Starting the HTTP response is a separate delivery boundary: response-write errors and disconnects are ambiguous because the client may have received bytes, so they do not trigger credential deletion.

The Kubernetes store retains a conditional deletion operation using both the UID and resource version returned by create. This is the only safe compensation shape if future deterministic post-create work requires cleanup: stale cleanup cannot delete a changed or replacement Secret, and cleanup errors must be surfaced. The current issue path has no deterministic local work after Secret creation, so it does not need compensation.

Secret-create errors have two classes. Explicit API rejections establish non-creation. Transport loss, cancellation, timeout, server failure, throttling, and unknown errors do not: Kubernetes may have committed the object before the response was lost. Because create/delete-only RBAC cannot read it and a lost response provides no trustworthy UID/resource version, the issuer reports an observable uncertain outcome, performs no retry for that token ID, and performs no compensating delete. A potentially committed credential remains undisclosed and bounded by its configured TTL.

The real-API conditional-delete test is deliberately low-level. It proves Kubernetes preserves changed and replacement Secrets when stale UID/resourceVersion preconditions are used; it does not claim the current issue lifecycle invokes compensation. A separate real-API transport test discards a successful create response and proves the committed Secret remains while the store reports uncertainty. Lifecycle tests cover the resulting HTTP 503 and audit event, pre-create failures, and ambiguous client response writes.

Revoke flow:

1. bastion calls the revoke endpoint through the API server proxy
2. API layer validates the JSON request body
3. issuer layer validates the token ID format
4. matching Secret is deleted from `kube-system`
5. response returns revoke status

## Package Responsibilities

- `cmd/issuer`
  - process entrypoint only
- `internal/app`
  - loads config
  - loads bootstrap CA data
  - wires HTTP handlers and server lifecycle
- `internal/api`
  - bastion HTTP request and response types
  - validation and error mapping
  - request ID, access logging, and metrics middleware
- `internal/issuer`
  - issue and revoke policy
  - token generation
  - bootstrap kubeconfig rendering
  - readiness checks
- `internal/kube`
  - in-cluster client initialization
  - Secret create/delete wrapper
  - bootstrap token Secret rendering
- `internal/config`
  - runtime config loading and validation
- `internal/observability`
  - Prometheus metrics

## Data Model

Bootstrap tokens are stored as Secrets with:

- type: `bootstrap.kubernetes.io/token`
- name: `bootstrap-token-<tokenId>`
- namespace: `kube-system`
- `usage-bootstrap-authentication=true`
- `auth-extra-groups=system:bootstrappers:platform-users`

The issuer does not set `usage-bootstrap-signing`; bastion CSR bootstrap uses Kubernetes bootstrap-token bearer authentication and does not depend on kubeadm discovery or `cluster-info` signing.

The service annotates issued Secrets with:

- `issuer.myorg.io/user`
- `issuer.myorg.io/reason`
- `issuer.myorg.io/issued-at`
- `issuer.myorg.io/expires-at`

## Deployment Model

The Helm chart under `charts/bootstrap-token-issuer/` is the only maintained deployment surface.

The bastion-facing service contract is:

- namespace: `bastion-system`
- service name: `bastion-token-issuer`
- service port name: `http`

The service is intended to be reached through the Kubernetes API server service proxy rather than through Ingress or direct external exposure.

## Listener And Replica Model

The process uses two independent HTTP listeners when metrics are enabled:

- API listener: `/healthz`, `/readyz`, issue, and revoke
- metrics listener: `/metrics` only

Both listeners share one per-process Prometheus registry. The process binds every required listener before either begins serving. A bind or runtime server failure terminates the coordinated server set, and SIGINT or SIGTERM starts the same 10-second graceful-shutdown window for both listeners. With metrics disabled, only the API listener starts.

Replica state is entirely in Kubernetes Secrets. Atomic Secret creation arbitrates issue collisions, and delete is idempotent for revoke. Racing issue responses have distinct token IDs after collision retry. Racing revoke response booleans are ordering-dependent; final Secret absence is the contract.
