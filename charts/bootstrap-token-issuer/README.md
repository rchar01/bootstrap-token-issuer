# bootstrap-token-issuer

Secure bootstrap token issuer for Kubernetes

## Purpose

This chart deploys the bastion-facing `bootstrap-token-issuer` service into Kubernetes so bastion can reach it through the Kubernetes API server service proxy.

It packages the issuer as an in-cluster service only. It does not define alternate public exposure patterns or issuer-specific auth contracts.

## Bastion Contract

- Namespace: `bastion-system`
- Service: `bastion-token-issuer`
- Service port name: `http`
- ServiceAccount: `bastion-token-issuer`
- Secret RBAC in `kube-system`
- default standalone Role: `capability-k8s-bootstrap-token-issuer`
- default standalone RoleBinding: `rb-bootstrap-token-issuer-kube-system`
- Secret verbs limited to `create` and `delete`
- Issued bootstrap group: `system:bootstrappers:platform-users`
- Bootstrap-token usage: bearer authentication only, no kubeadm discovery signing

Expected proxy paths:

- `/api/v1/namespaces/bastion-system/services/bastion-token-issuer:http/proxy/v1/bootstrap-token/issue`
- `/api/v1/namespaces/bastion-system/services/bastion-token-issuer:http/proxy/v1/bootstrap-token/revoke`

## Required Values

`bootstrap.apiServer` is required, must not be left as the placeholder value, and is passed to the issuer as `ISSUER_BOOTSTRAP_API_SERVER`.

When `networkPolicy.enabled=true`, `networkPolicy.apiServerCIDRs` must contain the real Kubernetes API server CIDR ranges allowed for egress, and `networkPolicy.apiServerProxyCIDRs` must contain the real API-server or control-plane source CIDRs used for service proxy ingress. Neither value may be left as its placeholder.

`service.type` must remain `ClusterIP`; direct external exposure is outside the bastion API server proxy contract.

`serviceMonitor.enabled` must remain `false` during Phase 1. The application metrics listener is separate, but this chart does not provide its metrics Service until Phase 2; enabling ServiceMonitor therefore fails rendering rather than targeting the privileged bastion API Service.

The chart also passes:

- `bootstrap.clusterName` -> `ISSUER_BOOTSTRAP_CLUSTER_NAME`
- `bootstrap.caFile` -> `ISSUER_BOOTSTRAP_CA_FILE`
- `issuer.*TTLSeconds` -> issuer TTL environment values

Image defaults:

- repository: `codeberg.org/rch/bootstrap-token-issuer`
- tag: chart `appVersion` when `image.tag` is empty

## Platform Overrides

The chart can create its own `ServiceAccount`, `Role`, and `RoleBinding` by default.

It can also be consumed from a distribution wrapper chart. In wrapped mode, platform-owned resources can be disabled while the wrapper supplies platform defaults and dependency pinning.

Platform-managed deployments can disable those resources explicitly:

```yaml
serviceAccount:
  create: false
  name: bastion-token-issuer

rbac:
  create: false
```

When RBAC is enabled, the chart uses capability-style defaults:

* Role: `capability-k8s-bootstrap-token-issuer`
* RoleBinding: `rb-bootstrap-token-issuer-kube-system`

Optional resource groups can also be toggled explicitly:

```yaml
deployment:
  enabled: true

configMap:
  enabled: true

service:
  enabled: true

networkPolicy:
  enabled: false

serviceMonitor:
  enabled: false
```

For chart naming and capability conventions, see `docs/charts.md`.

## Verification Matrix

Repository verification covers:

- default chart lint and render with explicit `bootstrap.apiServer`
- required `networkPolicy.apiServerCIDRs` and `networkPolicy.apiServerProxyCIDRs` when NetworkPolicy is enabled
- failure when placeholder `bootstrap.apiServer`, `networkPolicy.apiServerCIDRs`, or `networkPolicy.apiServerProxyCIDRs` values are used
- failure when `service.type` is not `ClusterIP`
- failure when `serviceMonitor.enabled=true` before Phase 2 metrics Service wiring
- platform-owned ServiceAccount and RBAC mode
- failure when `bootstrap.apiServer` is omitted

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| image.repository | string | `"codeberg.org/rch/bootstrap-token-issuer"` | Container image repository. |
| image.tag | string | `""` | Container image tag. Defaults to chart `appVersion` when empty. |
| image.pullPolicy | string | `"IfNotPresent"` | Image pull policy. |
| deployment.enabled | bool | `true` | Render the Deployment resource. |
| replicaCount | int | `1` | Number of Deployment replicas. |
| configMap.enabled | bool | `true` | Render the ConfigMap resource. |
| configMap.name | string | `""` | Existing ConfigMap name to use when disabling ConfigMap creation. |
| serviceAccount.create | bool | `true` | Render the ServiceAccount resource. |
| serviceAccount.name | string | `""` | Existing ServiceAccount name to use when disabling ServiceAccount creation. |
| serviceAccount.automountServiceAccountToken | bool | `true` | Mount the Kubernetes ServiceAccount token into the pod. |
| rbac.create | bool | `true` | Render Role and RoleBinding resources. |
| rbac.roleName | string | `"capability-k8s-bootstrap-token-issuer"` | Role name used when RBAC rendering is enabled. |
| rbac.labels."rbac.platform/type" | string | `"capability"` | Capability object type label. |
| rbac.labels."rbac.platform/domain" | string | `"k8s"` | Capability domain label. |
| rbac.labels."rbac.platform/operation" | string | `"bootstrap-token-issuer"` | Capability operation label. |
| rbac.labels."rbac.platform/risk" | string | `"high"` | Capability risk label. |
| rbac.bindingName | string | `"rb-bootstrap-token-issuer-kube-system"` | RoleBinding name used when RBAC rendering is enabled. |
| rbac.bindingLabels."rbac.platform/type" | string | `"binding"` | Binding object type label. |
| rbac.bindingLabels."rbac.platform/capability" | string | `"k8s-bootstrap-token-issuer"` | Binding capability label. |
| rbac.bindingLabels."rbac.platform/managed-by" | string | `"helm"` | Binding manager label. |
| service.enabled | bool | `true` | Render the Service resource. |
| service.type | string | `"ClusterIP"` | Kubernetes Service type. |
| service.port | int | `8080` | HTTP service port. |
| service.portName | string | `"http"` | Bastion proxy service port name. |
| service.annotations | object | `{}` | Additional Service annotations. |
| bootstrap.apiServer | string | `"https://api.example.invalid:6443"` | Kubernetes API server URL written to the bootstrap kubeconfig. |
| bootstrap.clusterName | string | `"cluster"` | Logical cluster name written to the bootstrap kubeconfig. |
| bootstrap.caFile | string | `"/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"` | CA file path used for bootstrap kubeconfig trust material. |
| issuer.minTTLSeconds | int | `60` | Minimum issued token TTL in seconds. |
| issuer.defaultTTLSeconds | int | `600` | Default issued token TTL in seconds. |
| issuer.maxTTLSeconds | int | `3600` | Maximum issued token TTL in seconds. |
| issuer.namespace | string | `"kube-system"` | Namespace where bootstrap token Secrets are created. |
| probes.startup.timeoutSeconds | int | `5` | Startup probe timeout in seconds. |
| probes.startup.failureThreshold | int | `30` | Startup probe failure threshold. |
| probes.startup.periodSeconds | int | `5` | Startup probe period in seconds. |
| probes.readiness.timeoutSeconds | int | `5` | Readiness probe timeout in seconds. |
| probes.readiness.initialDelaySeconds | int | `5` | Readiness probe initial delay in seconds. |
| probes.readiness.periodSeconds | int | `10` | Readiness probe period in seconds. |
| probes.liveness.timeoutSeconds | int | `5` | Liveness probe timeout in seconds. |
| probes.liveness.initialDelaySeconds | int | `10` | Liveness probe initial delay in seconds. |
| probes.liveness.periodSeconds | int | `10` | Liveness probe period in seconds. |
| resources.requests.cpu | string | `"50m"` | Requested CPU. |
| resources.requests.memory | string | `"64Mi"` | Requested memory. |
| resources.limits.cpu | string | `"250m"` | CPU limit. |
| resources.limits.memory | string | `"256Mi"` | Memory limit. |
| podSecurityContext.runAsNonRoot | bool | `true` | Run the pod as non-root. |
| podSecurityContext.seccompProfile.type | string | `"RuntimeDefault"` | Seccomp profile type. |
| containerSecurityContext.allowPrivilegeEscalation | bool | `false` | Disable privilege escalation in the issuer container. |
| containerSecurityContext.readOnlyRootFilesystem | bool | `true` | Use read-only root filesystem in the issuer container. |
| containerSecurityContext.capabilities.drop | list | `["ALL"]` | Linux capabilities dropped from the issuer container. |
| networkPolicy.enabled | bool | `true` | Render the NetworkPolicy resource. |
| networkPolicy.allowedIngressNamespaces | list | `[]` | Optional namespaces allowed to reach the issuer Service directly. The bastion contract uses the API server proxy, so production installs should normally leave this empty. |
| networkPolicy.apiServerProxyCIDRs | list | `["192.0.2.20/32"]` | Kubernetes API server or control-plane CIDRs allowed to reach the issuer Service through the API server proxy. |
| networkPolicy.apiServerCIDRs | list | `["192.0.2.10/32"]` | Kubernetes API server CIDRs allowed for egress. |
| networkPolicy.allowDNS | bool | `true` | Allow DNS egress from the issuer pod. |
| serviceMonitor.enabled | bool | `false` | Reserved for Phase 2 metrics Service wiring. Must remain false during Phase 1. |
| serviceMonitor.interval | string | `"30s"` | ServiceMonitor scrape interval. |
| serviceMonitor.scrapeTimeout | string | `"10s"` | ServiceMonitor scrape timeout. |
| serviceMonitor.scheme | string | `"http"` | ServiceMonitor scheme. |
| podDisruptionBudget.enabled | bool | `true` | Render the PodDisruptionBudget resource. |
| podDisruptionBudget.minAvailable | int | `1` | PodDisruptionBudget `minAvailable` value. |

----------------------------------------------
Autogenerated from chart metadata using [helm-docs v1.14.2](https://github.com/norwoodj/helm-docs/releases/v1.14.2)
