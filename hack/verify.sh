#!/usr/bin/env bash
set -euo pipefail

mkdir -p .tmp/go-build
unformatted="$(gofmt -l ./cmd ./internal ./test)"
if [[ -n "$unformatted" ]]; then
	printf 'gofmt check failed for:\n%s\n' "$unformatted"
	exit 1
fi
GOTMPDIR="$PWD/.tmp/go-build" go test ./...
./hack/docker-podman-test.sh
./hack/auth-revocation-test.sh
./hack/kind-e2e-test.sh
./hack/staging-validate-test.sh

platformctl_bin="${PLATFORMCTL_BIN:-}"
if [[ -z "$platformctl_bin" ]]; then
	if command -v platformctl >/dev/null 2>&1; then
		platformctl_bin="platformctl"
	elif [[ -x "$PWD/.tmp/bin/platformctl" ]]; then
		platformctl_bin="$PWD/.tmp/bin/platformctl"
	else
		printf 'platformctl is required\n' >&2
		exit 1
	fi
fi

values_common="$PWD/deployments/bootstrap-token-issuer/values-common.yaml"
values_test="$PWD/deployments/bootstrap-token-issuer/values-test.yaml"

"$platformctl_bin" --repo-root "$PWD" --config "$PWD/platformctl.yaml" verify-values

rendered_chart="$(helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system -f "$values_common" -f "$values_test")"
if ! printf '%s' "$rendered_chart" | grep -Fq 'verbs: ["create", "delete"]'; then
	printf 'chart render missing expected secret verbs create/delete\n' >&2
	exit 1
fi
helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system -f "$values_common" -f "$values_test" --set serviceAccount.create=false --set serviceAccount.name=bastion-token-issuer --set rbac.create=false >/dev/null

if helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system -f "$values_common" -f "$values_test" --set serviceMonitor.enabled=true >/dev/null 2>&1; then
	printf 'chart render unexpectedly succeeded with serviceMonitor.enabled before Phase 2 metrics Service wiring\n' >&2
	exit 1
fi

if helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system --set bootstrap.apiServer='' --set networkPolicy.apiServerCIDRs[0]=10.0.0.1/32 --set networkPolicy.apiServerProxyCIDRs[0]=10.0.0.2/32 >/dev/null 2>&1; then
	printf 'chart render unexpectedly succeeded with empty bootstrap.apiServer\n' >&2
	exit 1
fi

if helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system --set bootstrap.apiServer=http://10.0.0.1:6443 --set networkPolicy.apiServerCIDRs[0]=10.0.0.1/32 --set networkPolicy.apiServerProxyCIDRs[0]=10.0.0.2/32 >/dev/null 2>&1; then
	printf 'chart render unexpectedly succeeded with http bootstrap.apiServer\n' >&2
	exit 1
fi

if helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system --set bootstrap.apiServer=https://:6443 --set networkPolicy.apiServerCIDRs[0]=10.0.0.1/32 --set networkPolicy.apiServerProxyCIDRs[0]=10.0.0.2/32 >/dev/null 2>&1; then
	printf 'chart render unexpectedly succeeded with hostless bootstrap.apiServer\n' >&2
	exit 1
fi

if helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system --set bootstrap.apiServer=https://10.0.0.1:99999 --set networkPolicy.apiServerCIDRs[0]=10.0.0.1/32 --set networkPolicy.apiServerProxyCIDRs[0]=10.0.0.2/32 >/dev/null 2>&1; then
	printf 'chart render unexpectedly succeeded with out-of-range bootstrap.apiServer port\n' >&2
	exit 1
fi

if helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system --set bootstrap.apiServer=https://10.0.0.1:6443/ --set networkPolicy.apiServerCIDRs[0]=10.0.0.1/32 --set networkPolicy.apiServerProxyCIDRs[0]=10.0.0.2/32 >/dev/null 2>&1; then
	printf 'chart render unexpectedly succeeded with path-like bootstrap.apiServer\n' >&2
	exit 1
fi

if helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system --set bootstrap.apiServer=https://10.0.0.1:6443 --set networkPolicy.apiServerCIDRs=[] --set networkPolicy.apiServerProxyCIDRs[0]=10.0.0.2/32 >/dev/null 2>&1; then
	printf 'chart render unexpectedly succeeded without networkPolicy.apiServerCIDRs\n' >&2
	exit 1
fi

if helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system --set bootstrap.apiServer=https://10.0.0.1:6443 --set networkPolicy.apiServerCIDRs[0]=10.0.0.1/32 --set networkPolicy.apiServerProxyCIDRs=[] >/dev/null 2>&1; then
	printf 'chart render unexpectedly succeeded without networkPolicy.apiServerProxyCIDRs\n' >&2
	exit 1
fi

if helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system --set networkPolicy.apiServerCIDRs[0]=10.0.0.1/32 >/dev/null 2>&1; then
	printf 'chart render unexpectedly succeeded with placeholder bootstrap.apiServer\n' >&2
	exit 1
fi

if helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system --set bootstrap.apiServer=https://10.0.0.1:6443 --set networkPolicy.apiServerProxyCIDRs[0]=10.0.0.2/32 >/dev/null 2>&1; then
	printf 'chart render unexpectedly succeeded with placeholder networkPolicy.apiServerCIDRs\n' >&2
	exit 1
fi

if helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system --set bootstrap.apiServer=https://10.0.0.1:6443 --set networkPolicy.apiServerCIDRs[0]=10.0.0.1/32 >/dev/null 2>&1; then
	printf 'chart render unexpectedly succeeded with placeholder networkPolicy.apiServerProxyCIDRs\n' >&2
	exit 1
fi

if helm template bastion-token-issuer ./charts/bootstrap-token-issuer --namespace bastion-system --set bootstrap.apiServer=https://10.0.0.1:6443 --set networkPolicy.apiServerCIDRs[0]=10.0.0.1/32 --set networkPolicy.apiServerProxyCIDRs[0]=10.0.0.2/32 --set service.type=LoadBalancer >/dev/null 2>&1; then
	printf 'chart render unexpectedly succeeded with service.type=LoadBalancer\n' >&2
	exit 1
fi
