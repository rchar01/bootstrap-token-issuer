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
5. issuer stores the bootstrap token Secret in `kube-system`
6. issuer renders a bootstrap kubeconfig using the configured bootstrap API server URL
7. response returns `tokenId`, `expiresAt`, and `bootstrapKubeconfig`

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
