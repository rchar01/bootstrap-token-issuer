#!/usr/bin/env bash
set -euo pipefail

repo_root="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
mkdir -p "$repo_root/.tmp"
tmpdir="$(mktemp -d "$repo_root/.tmp/staging-validate-test.XXXXXX")"
trap 'rm -rf "$tmpdir"' EXIT
fake_bin="$tmpdir/bin"
fake_state="$tmpdir/state"
fake_log="$tmpdir/kubectl.log"
mkdir -p "$fake_bin" "$fake_state"
touch "$tmpdir/admin-kubeconfig"

cat >"$fake_bin/kubectl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

printf '%s\n' "$*" >>"$FAKE_KUBECTL_LOG"
args="$*"

case "$args" in
*"get configmap"*)
	printf 'https://staging.example:6443'
	;;
*"get endpoints"*)
	printf '10.0.0.10'
	;;
*"get service"*)
	;;
*"get --raw "*"/healthz"*)
	printf '{"status":"ok"}'
	;;
*"get --raw "*"/readyz"*)
	printf '{"status":"ready"}'
	;;
*"create --raw "*"/issue"*)
	printf '%s' '{"tokenId":"abc123","bootstrapKubeconfig":"apiVersion: v1\nclusters:\n- cluster:\n    server: https://staging.example:6443\n"}'
	;;
*"create --raw "*"/revoke"*)
	revoke_count=0
	if [[ -f "$FAKE_STATE_DIR/revoke-count" ]]; then
		revoke_count="$(<"$FAKE_STATE_DIR/revoke-count")"
	fi
	printf '%s\n' "$((revoke_count + 1))" >"$FAKE_STATE_DIR/revoke-count"
	touch "$FAKE_STATE_DIR/revoked"
	printf '{"revoked":true}'
	;;
*"get secret bootstrap-token-abc123"*)
	if [[ ! -f "$FAKE_STATE_DIR/revoked" || "${FAKE_SECRET_PERSISTS:-0}" == "1" ]]; then
		exit 0
	fi
	exit 1
	;;
*"auth whoami"*)
	if [[ "$args" == *"bootstrap-kubeconfig.yaml"* ]]; then
		if [[ -f "$FAKE_STATE_DIR/revoked" ]]; then
			printf 'error: Unauthorized\n' >&2
			exit 1
		fi
		if [[ "$args" == *"groups"* ]]; then
			printf 'system:bootstrappers:platform-users\n'
		else
			printf 'system:bootstrap:abc123'
		fi
	else
		printf 'staging-admin'
	fi
	;;
*)
	printf 'unexpected fake kubectl invocation: %s\n' "$args" >&2
	exit 1
	;;
esac
EOF
chmod 0755 "$fake_bin/kubectl"

run_staging() {
	local expected_status="$1"
	local secret_persists="$2"
	local actual_status=0
	local output_file="$tmpdir/staging-output"

	rm -f "$fake_state/revoked" "$fake_state/revoke-count"
	: >"$fake_log"
	set +e
	PATH="$fake_bin:$PATH" \
		KUBECTL_BIN="$fake_bin/kubectl" \
		KUBECONFIG="$tmpdir/admin-kubeconfig" \
		KUBE_CONTEXT=staging-test \
		STAGING_BOOTSTRAP_API_SERVER=https://staging.example:6443 \
		STAGING_REVOKE_PROPAGATION_SECONDS=1 \
		FAKE_KUBECTL_LOG="$fake_log" \
		FAKE_STATE_DIR="$fake_state" \
		FAKE_SECRET_PERSISTS="$secret_persists" \
		"$repo_root/hack/staging-validate.sh" >"$output_file" 2>&1
	actual_status=$?
	set -e

	if [[ "$actual_status" -ne "$expected_status" ]]; then
		printf 'expected staging status %s, got %s\n%s\n' \
			"$expected_status" "$actual_status" "$(<"$output_file")" >&2
		exit 1
	fi
}

run_staging 0 0
if [[ "$(<"$fake_state/revoke-count")" -ne 1 ]]; then
	printf 'successful staging validation did not revoke exactly once\n' >&2
	exit 1
fi

run_staging 1 1
if [[ "$(<"$fake_state/revoke-count")" -ne 2 ]]; then
	printf 'failed staging validation did not retry revoke during cleanup\n' >&2
	exit 1
fi

printf 'staging validation tests passed\n'
