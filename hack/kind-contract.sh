#!/usr/bin/env bash
set -euo pipefail

script_dir="$(CDPATH='' cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source=auth-revocation.sh
source "$script_dir/auth-revocation.sh"

kubectl_bin="${KUBECTL_BIN:-kubectl}"
KUBE_CONTEXT="${KUBE_CONTEXT:?KUBE_CONTEXT is required}"
NAMESPACE="${KIND_NAMESPACE:-bastion-system}"
RELEASE_NAME="${KIND_RELEASE_NAME:-bastion-token-issuer}"
IMAGE_REPOSITORY="${KIND_IMAGE_REPOSITORY:-localhost/bootstrap-token-issuer}"
IMAGE_TAG="${KIND_IMAGE_TAG:-e2e}"
BOOTSTRAP_API_SERVER="${KIND_BOOTSTRAP_API_SERVER:-}"
NETWORK_POLICY_ENABLED="${KIND_NETWORK_POLICY_ENABLED:-false}"

SERVICE_NAME="bastion-token-issuer"
SERVICE_PORT_NAME="http"
SERVICE_PROXY_RESOURCE="${SERVICE_NAME}:${SERVICE_PORT_NAME}"
SERVICE_PROXY_PATH="/api/v1/namespaces/${NAMESPACE}/services/${SERVICE_PROXY_RESOURCE}/proxy"

need_cmd() {
	if ! command -v "$1" >/dev/null 2>&1; then
		printf '%s is required\n' "$1" >&2
		exit 1
	fi
}

need_cmd "$kubectl_bin"
need_cmd helm
need_cmd jq
need_cmd timeout

kctl() {
	"$kubectl_bin" --kubeconfig "$KUBECONFIG" --context "$KUBE_CONTEXT" "$@"
}

helmf() {
	helm --kubeconfig "$KUBECONFIG" --kube-context "$KUBE_CONTEXT" "$@"
}

raw_post() {
	local path="$1"
	local body="$2"
	local attempts="${3:-5}"
	local request_timeout="${RAW_REQUEST_TIMEOUT_SECONDS:-30}"
	local response=""
	local body_file=""
	local attempt

	body_file="$(mktemp "$tmpdir/raw-post.XXXXXX")"
	printf '%s' "$body" >"$body_file"
	trap 'rm -f "$body_file"' RETURN

	for attempt in $(seq 1 "$attempts"); do
		if response="$(timeout "${request_timeout}s" "$kubectl_bin" --kubeconfig "$KUBECONFIG" --context "$KUBE_CONTEXT" create --raw "$path" -f "$body_file" 2>/dev/null)"; then
			printf '%s' "$response"
			return 0
		fi
		if [[ "$attempt" -lt "$attempts" ]]; then
			sleep 2
		fi
	done

	return 1
}

contract_fail() {
	printf 'bastion contract failure: exact Kubernetes service proxy path did not work: %s\n' "$1" >&2
	printf 'release blocked: Kubernetes 1.29 and 1.35 are the tested contract targets\n' >&2
	exit 1
}

tmpdir="$(mktemp -d)"
issued_token_ids=()
cleanup() {
	local token_id
	for token_id in "${issued_token_ids[@]}"; do
		kctl -n kube-system delete secret "bootstrap-token-$token_id" --ignore-not-found >/dev/null 2>&1 || true
	done
	rm -rf "$tmpdir"
}
trap cleanup EXIT

if [[ -z "$BOOTSTRAP_API_SERVER" ]]; then
	BOOTSTRAP_API_SERVER="$(kctl config view --minify -o jsonpath='{.clusters[0].cluster.server}')"
	printf 'KIND_BOOTSTRAP_API_SERVER not set; using discovered kind API server %s\n' "$BOOTSTRAP_API_SERVER" >&2
fi
if [[ -z "$BOOTSTRAP_API_SERVER" ]]; then
	printf 'failed to determine bootstrap API server URL\n' >&2
	exit 1
fi

kctl create namespace "$NAMESPACE" --dry-run=client -o yaml | kctl apply -f - >/dev/null

helmf upgrade --install "$RELEASE_NAME" ./charts/bootstrap-token-issuer \
	--namespace "$NAMESPACE" \
	--set image.repository="$IMAGE_REPOSITORY" \
	--set image.tag="$IMAGE_TAG" \
	--set image.pullPolicy=IfNotPresent \
	--set replicaCount=2 \
	--set bootstrap.apiServer="$BOOTSTRAP_API_SERVER" \
	--set networkPolicy.enabled="$NETWORK_POLICY_ENABLED" >/dev/null

kctl -n "$NAMESPACE" rollout status deployment/bastion-token-issuer --timeout=180s

if [[ "$(kctl -n "$NAMESPACE" get deployment bastion-token-issuer -o jsonpath='{.status.availableReplicas}')" != "2" ]]; then
	printf 'issuer deployment did not make both replicas available\n' >&2
	exit 1
fi

REAL_KUBERNETES_TEST=1 REAL_KUBERNETES_NAMESPACE="$NAMESPACE" \
	go test ./test/realapi -run 'Test(CreateResponseLoss|ConditionalDelete)' -count=1

for attempt in 1 2 3 4 5 6; do
	if [[ -n "$(kctl -n "$NAMESPACE" get endpoints "$SERVICE_NAME" -o jsonpath='{.subsets[*].addresses[*].ip}' 2>/dev/null)" ]]; then
		break
	fi
	if [[ "$attempt" -eq 6 ]]; then
		printf 'service %s has no ready endpoints\n' "$SERVICE_NAME" >&2
		exit 1
	fi
	sleep 2
done

if ! health_response="$(kctl get --raw "${SERVICE_PROXY_PATH}/healthz" 2>/dev/null)"; then
	contract_fail "${SERVICE_PROXY_PATH}/healthz"
fi
if ! printf '%s' "$health_response" | jq -e '.status == "ok"' >/dev/null 2>&1; then
	printf 'health endpoint returned an invalid response\n' >&2
	exit 1
fi

if ! create_response="$(raw_post "${SERVICE_PROXY_PATH}/v1/bootstrap-token/issue" '{"user":"alice","reason":"initial-enrollment","ttlSeconds":600}')"; then
	contract_fail "${SERVICE_PROXY_PATH}/v1/bootstrap-token/issue"
fi

token_id="$(printf '%s' "$create_response" | tr -d '\n' | sed -n 's/.*"tokenId":"\([^"]*\)".*/\1/p')"
if [[ -z "$token_id" ]]; then
	printf 'failed to parse tokenId from issue response\n' >&2
	exit 1
fi
issued_token_ids+=("$token_id")

if ! printf '%s' "$create_response" | grep -q 'bootstrapKubeconfig'; then
	printf 'issue response missing bootstrapKubeconfig\n' >&2
	exit 1
fi

bootstrap_kubeconfig="$(printf '%s' "$create_response" | tr -d '\n' | sed -n 's/.*"bootstrapKubeconfig":"\([^"]*\)".*/\1/p')"
if [[ -z "$bootstrap_kubeconfig" ]]; then
	printf 'failed to parse bootstrapKubeconfig from issue response\n' >&2
	exit 1
fi

if ! printf '%s' "$bootstrap_kubeconfig" | grep -Fq "server: $BOOTSTRAP_API_SERVER"; then
	printf 'bootstrapKubeconfig missing configured bootstrap api server value\n' >&2
	exit 1
fi

bootstrap_kubeconfig_file="$tmpdir/bootstrap-kubeconfig.yaml"
printf '%b' "$bootstrap_kubeconfig" >"$bootstrap_kubeconfig_file"
bootstrap_username="$("$kubectl_bin" --kubeconfig "$bootstrap_kubeconfig_file" auth whoami -o jsonpath='{.status.userInfo.username}')"
if [[ "$bootstrap_username" != "system:bootstrap:$token_id" ]]; then
	printf 'bootstrap kubeconfig authenticated as an unexpected identity\n' >&2
	exit 1
fi

kctl -n kube-system get secret "bootstrap-token-$token_id" >/dev/null

if ! delete_response="$(raw_post "${SERVICE_PROXY_PATH}/v1/bootstrap-token/revoke" "{\"tokenId\":\"$token_id\"}")"; then
	contract_fail "${SERVICE_PROXY_PATH}/v1/bootstrap-token/revoke"
fi
if ! revoke_response_is_success "$delete_response"; then
	printf 'revoke response must be valid JSON with revoked set to true\n' >&2
	exit 1
fi

if kctl -n kube-system get secret "bootstrap-token-$token_id" >/dev/null 2>&1; then
	printf 'bootstrap token secret still exists after revoke\n' >&2
	exit 1
fi
issued_token_ids=()

mapfile -t issuer_pods < <(kctl -n "$NAMESPACE" get pods -l app.kubernetes.io/name=bastion-token-issuer -o json | jq -r '.items[] | select(.metadata.deletionTimestamp == null and .status.phase == "Running") | .metadata.name')
if [[ "${#issuer_pods[@]}" -lt 2 ]]; then
	printf 'expected at least two ready issuer pods for the multi-replica runtime test\n' >&2
	exit 1
fi
issuer_pods=("${issuer_pods[@]:0:2}")

issue_on_pod() {
	local pod="$1"
	local response token_id
	response="$(raw_post "/api/v1/namespaces/${NAMESPACE}/pods/${pod}:8080/proxy/v1/bootstrap-token/issue" '{"user":"multi-replica-test","reason":"manual-recovery","ttlSeconds":600}')" || return 1
	token_id="$(printf '%s' "$response" | jq -r 'if (.tokenId | type) == "string" and (.bootstrapKubeconfig | type) == "string" then .tokenId else empty end')"
	[[ "$token_id" =~ ^[a-z0-9]{6}$ ]] || return 1
	printf '%s' "$token_id"
}

revoke_on_pod() {
	local pod="$1"
	local token_id="$2"
	local response
	response="$(raw_post "/api/v1/namespaces/${NAMESPACE}/pods/${pod}:8080/proxy/v1/bootstrap-token/revoke" "{\"tokenId\":\"$token_id\"}")" || return 1
	revoke_response_is_success "$response"
}

first_replica_token="$(issue_on_pod "${issuer_pods[0]}")" || {
	printf 'first issuer replica could not issue a credential\n' >&2
	exit 1
}
issued_token_ids+=("$first_replica_token")
second_replica_token="$(issue_on_pod "${issuer_pods[1]}")" || {
	printf 'second issuer replica could not issue a credential\n' >&2
	exit 1
}
issued_token_ids+=("$second_replica_token")

if ! revoke_on_pod "${issuer_pods[1]}" "$first_replica_token" || ! revoke_on_pod "${issuer_pods[0]}" "$second_replica_token"; then
	printf 'cross-replica credential revocation failed\n' >&2
	exit 1
fi
if kctl -n kube-system get secret "bootstrap-token-$first_replica_token" >/dev/null 2>&1 || \
	kctl -n kube-system get secret "bootstrap-token-$second_replica_token" >/dev/null 2>&1; then
	printf 'a bootstrap token Secret remains after cross-replica revocation\n' >&2
	exit 1
fi
issued_token_ids=()

if wait_for_authentication_rejection "$kubectl_bin" "$bootstrap_kubeconfig_file" 55 5; then
	printf 'kind-factory-backed API server proxy smoke flow completed successfully\n'
	exit 0
fi

if [[ "$AUTH_REJECTION_RESULT" == "authenticated" ]]; then
	printf 'bootstrap kubeconfig still authenticated after revoke propagation wait\n' >&2
else
	printf 'bootstrap authentication did not return an expected rejection while administrative access remained healthy\n' >&2
fi
exit 1
