# Operations

## Runtime Configuration

Key environment variables:

- `ISSUER_BIND_ADDR`
- `ISSUER_NAMESPACE`
- `ISSUER_MIN_TTL_SECONDS`
- `ISSUER_DEFAULT_TTL_SECONDS`
- `ISSUER_MAX_TTL_SECONDS`
- `ISSUER_BOOTSTRAP_API_SERVER`
- `ISSUER_BOOTSTRAP_CLUSTER_NAME`
- `ISSUER_BOOTSTRAP_CA_FILE`
- `ISSUER_METRICS_ENABLED`
- `ISSUER_AUDIT_LOG`

The service validates config on startup and exits on invalid combinations.

## Deployment

Use the Helm chart as the only maintained deployment source.

Published releases are available from the Codeberg OCI registry:

```bash
helm upgrade --install bastion-token-issuer \
  oci://codeberg.org/rch/charts/bootstrap-token-issuer \
  --version X.Y.Z \
  --namespace bastion-system \
  --create-namespace \
  --set bootstrap.apiServer=https://api.example.com:6443 \
  --set networkPolicy.apiServerCIDRs[0]=10.0.0.1/32 \
  --set networkPolicy.apiServerProxyCIDRs[0]=10.0.0.2/32
```

Expected deployment shape:

- namespace: `bastion-system`
- Service: `bastion-token-issuer`
- ServiceAccount: `bastion-token-issuer`
- capability-style Role and RoleBinding in `kube-system`

Default standalone RBAC names:

- Role: `capability-k8s-bootstrap-token-issuer`
- RoleBinding: `rb-bootstrap-token-issuer-kube-system`

If you need plain manifests, render them from Helm.

The chart intentionally fails rendering when placeholder production values are left in place:

- `bootstrap.apiServer=https://api.example.invalid:6443`
- `networkPolicy.apiServerCIDRs` containing `192.0.2.10/32`
- `networkPolicy.apiServerProxyCIDRs` containing `192.0.2.20/32`

Set these values to the real bastion-reachable Kubernetes API server URL, API server destination CIDR ranges, and API-server proxy source CIDR ranges for the target cluster.

## Service Proxy Reachability

Bastion reaches the service through the Kubernetes API server proxy.

Expected proxied paths:

- `/api/v1/namespaces/bastion-system/services/bastion-token-issuer:http/proxy/v1/bootstrap-token/issue`
- `/api/v1/namespaces/bastion-system/services/bastion-token-issuer:http/proxy/v1/bootstrap-token/revoke`

The required but not-yet-implemented `platform-config` Ansible workflow will
verify these paths against a real cluster before production rollout. See
`staging-validation.md` for the assertions and redacted evidence contract.

## Probes

The deployment uses plain HTTP probes:

- startup probe on `/healthz`
- readiness probe on `/readyz`
- liveness probe on `/healthz`

Readiness checks that config loaded, the Kubernetes client initialized, and the issuer identity can `create` and `delete` Secrets in `kube-system` according to `SelfSubjectAccessReview`.

## Metrics

When enabled, `/metrics` exposes Prometheus-format metrics.

Current metrics include:

- `issuer_requests_total`
- `issuer_request_duration_seconds`

## Logging

The service uses structured JSON logs.

Operationally important fields include:

- request ID
- method
- path
- status
- duration

Audit events record action, user, result, error reason, and `token_id_redacted=true` when a token ID was intentionally omitted. Raw token IDs are not logged.

## Cluster Requirements

- Kubernetes `1.29` or `1.35`; 1.29 is the EOL compatibility baseline and intermediate minors are not currently part of the tested contract
- bootstrap token authentication enabled on the API server
- `tokencleaner` enabled or equivalent cleanup for expired bootstrap token Secrets
- NetworkPolicy-capable CNI if policies are enabled
- correct `networkPolicy.apiServerCIDRs` for the target cluster
- correct `networkPolicy.apiServerProxyCIDRs` for API-server service proxy ingress
- Secret encryption at rest recommended
- bastion only needs reachability to the Kubernetes API server

## Staging Validation

`platform-config` owns real-cluster deployment and must implement staging
validation against an installed non-production deployment. Until that workflow
exists and passes against the public artifacts, production rollout is blocked.
For reference, the underlying validator is invoked as follows from the exact
application source commit:

```bash
KUBECONFIG=/path/to/staging.kubeconfig \
KUBE_CONTEXT=staging \
STAGING_BOOTSTRAP_API_SERVER=https://staging-api.example.com:6443 \
make staging-validate
```

This creates one short-lived bootstrap token, verifies the returned kubeconfig authenticates with `system:bootstrappers:platform-users`, revokes the token, and waits for authentication to stop. The Ansible workflow must follow the redaction, digest verification, evidence, cleanup, and rollback requirements in `staging-validation.md`. Do not run this against production as a routine check unless issuing a temporary bootstrap token is approved for that environment.
