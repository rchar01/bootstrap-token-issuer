# Helm Chart Contract

## Purpose

The chart exists to deploy the bastion-facing `bootstrap-token-issuer` service into Kubernetes so bastion can reach it through the Kubernetes API server service proxy.

It packages the issuer as an in-cluster service only. It should not define alternate public exposure patterns or alternate auth contracts.

## What The Chart Should Have

1. Bastion service identity

- release should target namespace `bastion-system`
- service name must be `bastion-token-issuer`
- ServiceAccount name must be `bastion-token-issuer`
- standalone RBAC Role should default to `capability-k8s-bootstrap-token-issuer`
- standalone RBAC RoleBinding should default to `rb-bootstrap-token-issuer-kube-system`
- service port name must be `http`
- Service must have ready endpoints

2. Required config wiring

- `bootstrap.apiServer` must be required
- placeholder `bootstrap.apiServer` must fail rendering
- chart must pass `bootstrap.apiServer` into `ISSUER_BOOTSTRAP_API_SERVER`
- chart should pass `bootstrap.clusterName` into `ISSUER_BOOTSTRAP_CLUSTER_NAME`
- chart should pass `bootstrap.caFile` into `ISSUER_BOOTSTRAP_CA_FILE`
- chart should pass TTL settings into issuer env/config

3. Runtime shape

- Deployment for a single Go service binary
- plain HTTP container port for in-cluster service use
- liveness, readiness, and startup probes
- non-root container security context
- read-only root filesystem
- dropped capabilities
- resource requests and limits
- optional `ServiceMonitor`

4. Kubernetes permissions

- ServiceAccount in release namespace
- capability-style Role in `kube-system`
- RoleBinding in `kube-system`
- Secret verbs limited to:
	- `create`
	- `delete`

5. Network intent

- ClusterIP Service
- render must fail if `service.type` is not `ClusterIP`
- optional NetworkPolicy
- ingress allowed from configured API-server proxy source CIDRs
- optional direct namespace ingress for controlled test and development flows
- egress sufficient for Kubernetes API access through explicit API server CIDRs
- no dependency on direct external networking

6. Operational outputs

- Helm lint must pass when `bootstrap.apiServer` is provided
- `helm template` must render the full deployable manifest set
- rendered manifests must preserve the bastion contract

## What The Chart Should Not Have

1. No alternate deployment surface

- no duplicate raw manifest tree
- no second maintained Kubernetes packaging format

2. No public exposure features as part of this contract

- no required Ingress
- no required external LoadBalancer exposure
- no bastion dependency on external DNS or public entrypoints

3. No issuer-specific auth features for bastion

- no chart-managed mTLS mode for bastion integration
- no chart-managed JWT mode for bastion integration
- no client CA secret wiring for bastion callers
- no JWT secret injection for bastion callers

4. No serving TLS feature set as a required part of this contract

- no cert-manager dependency
- no serving certificate templates
- no existing serving TLS secret mode
- no TLS-specific probe assumptions

5. No contract drift from bastion expectations

- no service name other than `bastion-token-issuer`
- no service port name other than `http`
- no omitted `bootstrap.apiServer`
- no placeholder `bootstrap.apiServer` or API server CIDR values in deployable renders
- no changed request path assumptions at chart docs level

## Values Contract

The chart should expose only values that matter to this deployment model, such as:

- `image.repository`
- `image.tag`
- `image.pullPolicy`
- `replicaCount`
- `service.port`
- `service.portName`
- `serviceAccount.*`
- `rbac.*`
- `serviceAccount.automountServiceAccountToken`
- `bootstrap.apiServer`
- `bootstrap.clusterName`
- `bootstrap.caFile`
- `issuer.minTTLSeconds`
- `issuer.defaultTTLSeconds`
- `issuer.maxTTLSeconds`
- `resources`
- `podSecurityContext`
- `containerSecurityContext`
- `networkPolicy.*`
- `serviceMonitor.*`
- `podDisruptionBudget.*`

The chart should document that `networkPolicy.apiServerCIDRs` must be set to the actual Kubernetes API server destination CIDR ranges for the target environment, and that `networkPolicy.apiServerProxyCIDRs` must be set to the API-server or control-plane source CIDR ranges used for service proxy ingress.

During Phase 1, `serviceMonitor.enabled` must remain `false`. The application metrics listener is separate, but the chart intentionally rejects enabling the ServiceMonitor until Phase 2 provides a dedicated metrics Service.

It should not expose values for removed contracts like:

- `auth.mode`
- `auth.mtls.*`
- `auth.jwt.*`
- `tls.*`
- `ingress.*`

## Behavioral Guarantee

If installed with the required `bootstrap.apiServer` value, the chart should render a workload that:

- starts successfully
- serves:
  - `/v1/bootstrap-token/issue`
  - `/v1/bootstrap-token/revoke`
  - `/healthz`
  - `/readyz`
- is reachable as:
  - `bastion-system` / `bastion-token-issuer`
- can be used through:
  - `/api/v1/namespaces/bastion-system/services/bastion-token-issuer:http/proxy/...`

## One-Sentence Policy

The Helm chart should deploy only the bastion-service-proxy contract for `bastion-token-issuer`, with required explicit bootstrap API server config, least-privilege RBAC, and no alternate auth or public exposure features.
