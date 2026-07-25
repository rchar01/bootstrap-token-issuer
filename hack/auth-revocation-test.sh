#!/usr/bin/env bash
set -euo pipefail

repo_root="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
mkdir -p "$repo_root/.tmp"
tmpdir="$(mktemp -d "$repo_root/.tmp/auth-revocation-test.XXXXXX")"
trap 'rm -rf "$tmpdir"' EXIT

# shellcheck source=auth-revocation.sh
source "$repo_root/hack/auth-revocation.sh"

fake_kubectl="$tmpdir/kubectl"
cat >"$fake_kubectl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ -n "${FAKE_CALL_COUNT_FILE:-}" ]]; then
	call_count="$(<"$FAKE_CALL_COUNT_FILE")"
	call_count=$((call_count + 1))
	printf '%s\n' "$call_count" >"$FAKE_CALL_COUNT_FILE"
	if [[ -n "${FAKE_REJECT_AFTER:-}" && "$call_count" -ge "$FAKE_REJECT_AFTER" ]]; then
		printf 'error: Unauthorized\n' >&2
		exit 1
	fi
fi
if [[ -n "${FAKE_BOOTSTRAP_ERROR:-}" ]]; then
	printf '%s\n' "$FAKE_BOOTSTRAP_ERROR" >&2
fi
exit "${FAKE_BOOTSTRAP_STATUS:-0}"
EOF
chmod 0755 "$fake_kubectl"

kctl() {
	return "${FAKE_ADMIN_STATUS:-0}"
}

assert_auth_result() {
	local expected_status="$1"
	local expected_result="$2"
	local bootstrap_status="$3"
	local bootstrap_error="$4"
	local admin_status="$5"
	local actual_status=0

	export FAKE_BOOTSTRAP_STATUS="$bootstrap_status"
	export FAKE_BOOTSTRAP_ERROR="$bootstrap_error"
	export FAKE_ADMIN_STATUS="$admin_status"
	AUTH_REJECTION_RESULT=""

	set +e
	wait_for_authentication_rejection "$fake_kubectl" "$tmpdir/bootstrap-kubeconfig" 0 1
	actual_status=$?
	set -e

	if [[ "$actual_status" -ne "$expected_status" || "$AUTH_REJECTION_RESULT" != "$expected_result" ]]; then
		printf 'expected auth status/result %s/%s, got %s/%s\n' \
			"$expected_status" "$expected_result" "$actual_status" "$AUTH_REJECTION_RESULT" >&2
		exit 1
	fi
}

assert_auth_result 0 rejected 1 'error: Unauthorized' 0
assert_auth_result 0 rejected 1 'the server has asked for the client to provide credentials' 0
assert_auth_result 1 unexpected_failure 1 'connection refused' 0
assert_auth_result 1 admin_unavailable 1 'error: Unauthorized' 1
assert_auth_result 1 authenticated 0 '' 0

unset kubectl_bin
printf '0\n' >"$tmpdir/call-count"
export FAKE_BOOTSTRAP_STATUS=0
export FAKE_BOOTSTRAP_ERROR=
export FAKE_ADMIN_STATUS=0
export FAKE_CALL_COUNT_FILE="$tmpdir/call-count"
export FAKE_REJECT_AFTER=2
start_seconds=$SECONDS
wait_for_authentication_rejection "$fake_kubectl" "$tmpdir/bootstrap-kubeconfig" 1 1
if [[ "$AUTH_REJECTION_RESULT" != "rejected" || "$(<"$tmpdir/call-count")" -ne 2 || $((SECONDS - start_seconds)) -lt 1 ]]; then
	printf 'deadline retry did not reach the expected boundary rejection\n' >&2
	exit 1
fi
unset FAKE_CALL_COUNT_FILE FAKE_REJECT_AFTER

revoke_response_is_success '{"revoked":true}'
if revoke_response_is_success '{"revoked":false}'; then
	printf 'false revoke response unexpectedly passed\n' >&2
	exit 1
fi
if revoke_response_is_success '{"status":"ok"}'; then
	printf 'missing revoke field unexpectedly passed\n' >&2
	exit 1
fi
if revoke_response_is_success 'not-json'; then
	printf 'invalid revoke response unexpectedly passed\n' >&2
	exit 1
fi

printf 'authentication revocation tests passed\n'
