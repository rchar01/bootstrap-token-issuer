# Bootstrap Token Issuer Contract

## Purpose

This document defines the contract the Kubernetes-side bootstrap token issuer must satisfy for this bastion repository to work.

This is a bastion-facing integration contract.
It describes only what the bastion depends on.
It does not define issuer internal implementation details.

## Scope

In scope:

- required Kubernetes objects and naming
- issuer reachability from bastion
- API paths used by bastion
- request and response schema expected by bastion
- RBAC and control plane prerequisites visible from bastion behavior

Out of scope:

- chart internals
- pod/container implementation details
- ingress or external exposure patterns not required by bastion
- issuer-side auth modes unless they change bastion request requirements

## Network And Reachability Contract

- Bastion must be able to reach the Kubernetes API server.
- Bastion reaches the issuer through the Kubernetes API server service proxy.
- Bastion does not require a Kubernetes `Ingress` for the issuer.
- Bastion does not require direct external access to the issuer Service.

The issuer must be reachable through this Kubernetes service proxy shape:

```text
/api/v1/namespaces/bastion-system/services/bastion-token-issuer:http/proxy
```

## Required Kubernetes Objects

The Kubernetes side must provide:

- Namespace `bastion-system`
- ServiceAccount `bastion-token-issuer` in namespace `bastion-system`
- Service `bastion-token-issuer` in namespace `bastion-system`
- A backing workload for that Service with ready endpoints

The Service must expose a port named `http`.

Required stable values:

- controller namespace: `bastion-system`
- issuer ServiceAccount: `bastion-token-issuer`
- issuer Service name: `bastion-token-issuer`
- issuer Service port name: `http`
- bootstrap token Secret namespace: `kube-system`

If any of these values change, bastion-side integration must be updated in lockstep.

## Authentication Model Used By Bastion

- Bastion authenticates to Kubernetes using `/etc/bastion/admin.kubeconfig`.
- Bastion relies on Kubernetes API server authn/authz for access to the proxied issuer endpoint.
- Bastion does not send a separate issuer JWT today.
- Bastion does not provide issuer-specific mTLS client material today.

If the issuer requires additional application-layer credentials beyond the Kubernetes admin kubeconfig path used by bastion, that is a breaking integration change.

## API Contract

The bastion calls the issuer through the Kubernetes API server service proxy using `kubectl create --raw`.

### Issue Bootstrap Token

Proxy path:

```text
/api/v1/namespaces/bastion-system/services/bastion-token-issuer:http/proxy/v1/bootstrap-token/issue
```

Request method:

- POST

Request body JSON:

```json
{
  "user": "alice",
  "reason": "initial-enrollment",
  "ttlSeconds": 900
}
```

Request fields:

- `user`: target Linux username on the bastion host
- `reason`: one of:
  - `initial-enrollment`
  - `login-recovery`
  - `manual-recovery`
- `ttlSeconds`: integer TTL requested by bastion within bastion policy bounds

Required successful response JSON:

```json
{
  "tokenId": "abcdef",
  "expiresAt": "2026-04-03T12:34:56Z",
  "bootstrapKubeconfig": "apiVersion: v1\n..."
}
```

Required response fields:

- `tokenId`
- `expiresAt`
- `bootstrapKubeconfig`

Bastion treats the response as invalid if any of these fields are missing or empty.

`tokenId` is the six-character public bootstrap token ID. The token secret is present only inside `bootstrapKubeconfig`.

### Revoke Bootstrap Token

Proxy path:

```text
/api/v1/namespaces/bastion-system/services/bastion-token-issuer:http/proxy/v1/bootstrap-token/revoke
```

Request method:

- POST

Request body JSON:

```json
{
  "tokenId": "abcdef"
}
```

Request fields:

- `tokenId`: token identifier previously returned by the issue endpoint

Response contract:

- Bastion only requires success/failure for revoke.
- Bastion does not currently depend on a specific revoke response body.

## Bootstrap Kubeconfig Contract

The issuer response includes `bootstrapKubeconfig` content.

Requirements:

- It must be a valid kubeconfig usable by a bastion user outside the cluster.
- It must embed the correct Kubernetes API server endpoint reachable from the bastion host.
- The API server endpoint must not be derived from in-cluster DNS such as `kubernetes.default.svc` unless that endpoint is intentionally reachable from the bastion host.
- The API server endpoint should come from explicit issuer configuration.
- It must authenticate as `system:bootstrap:<tokenId>`.
- It must include the group `system:bootstrappers:platform-users`.

The issuer uses Kubernetes bootstrap-token bearer authentication. It does not depend on kubeadm discovery or `cluster-info` signing.

Recommended rule:

- require an explicit configured Kubernetes API server URL for generated bootstrap kubeconfigs
- fail fast if it is unset

## Kubernetes RBAC Contract

The issuer identity must have a namespaced Secret-management capability in `kube-system`.

Required model:

- `Role` in namespace `kube-system`
- Secret verbs limited to:
  - `create`
  - `delete`
- `RoleBinding` in namespace `kube-system`
- Subject: `ServiceAccount` `bastion-system/bastion-token-issuer`

Do not require cluster-wide Secret access for this integration.

## Control Plane Prerequisites

The Kubernetes control plane must provide:

- bootstrap-token authenticator enabled on the API server
- bootstrap token cleanup controller (`tokencleaner`) enabled so expired token Secrets are removed

## Behavioral Expectations

- Issued bootstrap credentials are short-lived.
- Issued bootstrap credentials are for bastion access and recovery workflows only.
- Revocation prevents future bootstrap-token use.
- Issuer errors must surface as normal API failures so bastion can report them.
- The issuer must be safe for repeated bastion automation calls.

## Bastion Compatibility Rules

The following are breaking changes unless bastion is updated at the same time:

- changing namespace, Service name, or Service port name
- changing issue or revoke API paths
- changing request field names
- omitting `tokenId`, `expiresAt`, or `bootstrapKubeconfig` from successful issue responses
- requiring additional auth material beyond bastion's Kubernetes admin kubeconfig path
- generating bootstrap kubeconfigs with an API server endpoint not reachable from the bastion host

## Related Documentation

- `docs/bastion-bootstrap-components.md`
- `docs/k8s-users-management.md`
- `docs/rbac-hardening.md`
- `docs/rbac-agent-contract.md`
