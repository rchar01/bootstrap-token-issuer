#!/usr/bin/env bash
set -euo pipefail

KIND_FACTORY_BIN="${KIND_FACTORY_BIN:-kind-factory}"
KIND_FACTORY_PROFILE="${KIND_FACTORY_PROFILE:-bootstrap-token-issuer-it}"
KIND_FACTORY_MODE="${KIND_FACTORY_MODE:-reuse}"
KIND_FACTORY_PROFILES_DIR="${KIND_FACTORY_PROFILES_DIR:-$PWD/profiles}"
NAMESPACE="${KIND_NAMESPACE:-bastion-system}"
RELEASE_NAME="${KIND_RELEASE_NAME:-bastion-token-issuer}"
IMAGE_REPOSITORY="${KIND_IMAGE_REPOSITORY:-localhost/bootstrap-token-issuer}"
IMAGE_TAG="${KIND_IMAGE_TAG:-e2e}"
BOOTSTRAP_API_SERVER="${KIND_BOOTSTRAP_API_SERVER:-}"
NETWORK_POLICY_ENABLED="${KIND_NETWORK_POLICY_ENABLED:-false}"
KEEP_CLUSTER="${KEEP_KIND_CLUSTER:-false}"

export KIND_FACTORY_PROFILES_DIR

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

need_cmd "$KIND_FACTORY_BIN"
need_cmd kubectl
need_cmd helm
need_cmd podman
need_cmd timeout

kctl() {
	kubectl --kubeconfig "$KIND_FACTORY_KUBECONFIG" --context "$KIND_FACTORY_CONTEXT" "$@"
}

helmf() {
	helm --kubeconfig "$KIND_FACTORY_KUBECONFIG" --kube-context "$KIND_FACTORY_CONTEXT" "$@"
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
		if response="$(timeout "${request_timeout}s" kubectl --kubeconfig "$KIND_FACTORY_KUBECONFIG" --context "$KIND_FACTORY_CONTEXT" create --raw "$path" -f "$body_file" 2>/dev/null)"; then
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
	printf 'release blocked: bastion contract is authoritative for Kubernetes 1.29+\n' >&2
	exit 1
}

tmpdir="$(mktemp -d)"

cleanup() {
	if [[ "$KEEP_CLUSTER" != "true" ]]; then
		"$KIND_FACTORY_BIN" down --profile "$KIND_FACTORY_PROFILE" >/dev/null 2>&1 || true
	fi
	rm -rf "$tmpdir"
}
trap cleanup EXIT

"$KIND_FACTORY_BIN" up --profile "$KIND_FACTORY_PROFILE" --mode "$KIND_FACTORY_MODE" >/dev/null
eval "$("$KIND_FACTORY_BIN" env --profile "$KIND_FACTORY_PROFILE")"

if [[ -z "${KIND_FACTORY_KUBECONFIG:-}" || -z "${KIND_FACTORY_CONTEXT:-}" ]]; then
	printf 'kind-factory did not export KIND_FACTORY_KUBECONFIG and KIND_FACTORY_CONTEXT\n' >&2
	exit 1
fi

if [[ -z "$BOOTSTRAP_API_SERVER" ]]; then
	BOOTSTRAP_API_SERVER="$(kctl config view --minify -o jsonpath='{.clusters[0].cluster.server}')"
	printf 'KIND_BOOTSTRAP_API_SERVER not set; using discovered kind API server %s\n' "$BOOTSTRAP_API_SERVER" >&2
fi
if [[ -z "$BOOTSTRAP_API_SERVER" ]]; then
	printf 'failed to determine bootstrap API server URL\n' >&2
	exit 1
fi

podman build --platform linux/amd64 --target source-runtime -t "$IMAGE_REPOSITORY:$IMAGE_TAG" .
"$KIND_FACTORY_BIN" image load --profile "$KIND_FACTORY_PROFILE" --image "$IMAGE_REPOSITORY:$IMAGE_TAG" >/dev/null

kctl create namespace "$NAMESPACE" --dry-run=client -o yaml | kctl apply -f - >/dev/null

helmf upgrade --install "$RELEASE_NAME" ./charts/bootstrap-token-issuer \
	--namespace "$NAMESPACE" \
	--set image.repository="$IMAGE_REPOSITORY" \
	--set image.tag="$IMAGE_TAG" \
	--set image.pullPolicy=IfNotPresent \
	--set bootstrap.apiServer="$BOOTSTRAP_API_SERVER" \
	--set networkPolicy.enabled="$NETWORK_POLICY_ENABLED" >/dev/null

kctl -n "$NAMESPACE" rollout status deployment/bastion-token-issuer --timeout=180s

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
printf 'healthz: %s\n' "$health_response"

if ! create_response="$(raw_post "${SERVICE_PROXY_PATH}/v1/bootstrap-token/issue" '{"user":"alice","reason":"initial-enrollment","ttlSeconds":600}')"; then
	contract_fail "${SERVICE_PROXY_PATH}/v1/bootstrap-token/issue"
fi

token_id="$(printf '%s' "$create_response" | tr -d '\n' | sed -n 's/.*"tokenId":"\([^"]*\)".*/\1/p')"
if [[ -z "$token_id" ]]; then
	printf 'failed to parse tokenId from issue response\n' >&2
	exit 1
fi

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
bootstrap_username="$(kubectl --kubeconfig "$bootstrap_kubeconfig_file" auth whoami -o jsonpath='{.status.userInfo.username}')"
if [[ "$bootstrap_username" != "system:bootstrap:$token_id" ]]; then
	printf 'bootstrap kubeconfig authenticated as %s, want system:bootstrap:%s\n' "$bootstrap_username" "$token_id" >&2
	exit 1
fi

kctl -n kube-system get secret "bootstrap-token-$token_id" >/dev/null

if ! delete_response="$(raw_post "${SERVICE_PROXY_PATH}/v1/bootstrap-token/revoke" "{\"tokenId\":\"$token_id\"}")"; then
	contract_fail "${SERVICE_PROXY_PATH}/v1/bootstrap-token/revoke"
fi
if ! printf '%s' "$delete_response" | grep -q '"revoked":'; then
	printf 'revoke response missing revoked field for token %s\n' "$token_id" >&2
	exit 1
fi

if kctl -n kube-system get secret "bootstrap-token-$token_id" >/dev/null 2>&1; then
	printf 'bootstrap token secret still exists after revoke\n' >&2
	exit 1
fi

for attempt in 1 2 3 4 5 6 7 8 9 10 11 12; do
	if ! kubectl --kubeconfig "$bootstrap_kubeconfig_file" auth whoami >/dev/null 2>&1; then
		printf 'kind-factory-backed API server proxy smoke flow completed successfully for token %s\n' "$token_id"
		exit 0
	fi
	if [[ "$attempt" -lt 12 ]]; then
		sleep 5
	fi
done

printf 'bootstrap kubeconfig still authenticated after revoke propagation wait for token %s\n' "$token_id" >&2
exit 1
