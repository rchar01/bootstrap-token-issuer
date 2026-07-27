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
		case "$args" in
		*" -o json")
			case "$FAKE_WHOAMI_MODE" in
			success)
				printf '%s' '{"apiVersion":"authentication.k8s.io/v1","kind":"SelfSubjectReview","metadata":{},"status":{"userInfo":{"username":"system:bootstrap:abc123","groups":["system:authenticated","system:bootstrappers:platform-users"]}}}'
				;;
			reordered)
				printf '%s' '{"apiVersion":"authentication.k8s.io/v1","kind":"SelfSubjectReview","metadata":{},"status":{"userInfo":{"username":"system:bootstrap:abc123","groups":["system:bootstrappers:platform-users","system:authenticated"]}}}'
				;;
			missing-group)
				printf '%s' '{"apiVersion":"authentication.k8s.io/v1","kind":"SelfSubjectReview","metadata":{},"status":{"userInfo":{"username":"system:bootstrap:abc123","groups":["system:authenticated"]}}}'
				;;
			similar-group)
				printf '%s' '{"apiVersion":"authentication.k8s.io/v1","kind":"SelfSubjectReview","metadata":{},"status":{"userInfo":{"username":"system:bootstrap:abc123","groups":["system:authenticated","system:bootstrappers:platform-users-extra"]}}}'
				;;
			groups-absent)
				printf '%s' '{"apiVersion":"authentication.k8s.io/v1","kind":"SelfSubjectReview","metadata":{},"status":{"userInfo":{"username":"system:bootstrap:abc123"}}}'
				;;
			groups-null)
				printf '%s' '{"apiVersion":"authentication.k8s.io/v1","kind":"SelfSubjectReview","metadata":{},"status":{"userInfo":{"username":"system:bootstrap:abc123","groups":null}}}'
				;;
			groups-string)
				printf '%s' '{"apiVersion":"authentication.k8s.io/v1","kind":"SelfSubjectReview","metadata":{},"status":{"userInfo":{"username":"system:bootstrap:abc123","groups":"system:bootstrappers:platform-users"}}}'
				;;
			groups-object)
				printf '%s' '{"apiVersion":"authentication.k8s.io/v1","kind":"SelfSubjectReview","metadata":{},"status":{"userInfo":{"username":"system:bootstrap:abc123","groups":{"name":"system:bootstrappers:platform-users"}}}}'
				;;
			groups-mixed)
				printf '%s' '{"apiVersion":"authentication.k8s.io/v1","kind":"SelfSubjectReview","metadata":{},"status":{"userInfo":{"username":"system:bootstrap:abc123","groups":[7,"system:bootstrappers:platform-users"]}}}'
				;;
			wrong-username)
				printf '%s' '{"apiVersion":"authentication.k8s.io/v1","kind":"SelfSubjectReview","metadata":{},"status":{"userInfo":{"username":"system:bootstrap:wrong1","groups":["system:bootstrappers:platform-users"]}}}'
				;;
			missing-username)
				printf '%s' '{"apiVersion":"authentication.k8s.io/v1","kind":"SelfSubjectReview","metadata":{},"status":{"userInfo":{"groups":["system:bootstrappers:platform-users"]}}}'
				;;
			malformed-json)
				printf '%s' '{"status":{"userInfo":'
				;;
			command-failure)
				printf 'unable to inspect bootstrap identity\n' >&2
				exit 1
				;;
			*)
				printf 'unexpected fake whoami mode: %s\n' "$FAKE_WHOAMI_MODE" >&2
				exit 1
				;;
			esac
			;;
		*" -o jsonpath={.status.userInfo.username}")
			printf 'system:bootstrap:abc123'
			;;
		*" -o jsonpath={range "*)
			# Match the empty output observed from the v0.3.0 ranged expression.
			;;
		*)
			printf 'unexpected bootstrap whoami invocation: %s\n' "$args" >&2
			exit 1
			;;
		esac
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
	local whoami_mode="$3"
	local actual_status=0

	rm -f "$fake_state/revoked" "$fake_state/revoke-count"
	: >"$fake_log"
	: >"$output_file"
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
		FAKE_WHOAMI_MODE="$whoami_mode" \
		"$repo_root/hack/staging-validate.sh" >"$output_file" 2>&1
	actual_status=$?
	set -e

	if [[ "$actual_status" -ne "$expected_status" ]]; then
		printf 'expected staging status %s, got %s\n%s\n' \
			"$expected_status" "$actual_status" "$(<"$output_file")" >&2
		exit 1
	fi
}

assert_revoke_count() {
	local expected_count="$1"
	local label="$2"
	local actual_count=0

	if [[ -f "$fake_state/revoke-count" ]]; then
		actual_count="$(<"$fake_state/revoke-count")"
	fi
	if [[ "$actual_count" -ne "$expected_count" ]]; then
		printf '%s revoked %s times, expected %s\n' "$label" "$actual_count" "$expected_count" >&2
		exit 1
	fi
}

assert_redacted_output() {
	local label="$1"
	local prohibited

	for prohibited in \
		'abc123' \
		'system:bootstrap:' \
		'bootstrap-token-abc123' \
		'bootstrapKubeconfig' \
		'https://staging.example:6443'; do
		if grep -Fq "$prohibited" "$output_file"; then
			printf '%s exposed prohibited output\n' "$label" >&2
			exit 1
		fi
	done
}

assert_json_whoami_call() {
	local label="$1"
	local json_call_count=0

	if grep -Fq ' auth whoami -o jsonpath=' "$fake_log"; then
		printf '%s used JSONPath for bootstrap identity validation\n' "$label" >&2
		exit 1
	fi
	json_call_count="$(grep -Fc ' auth whoami -o json' "$fake_log" || true)"
	if [[ "$json_call_count" -ne 1 ]]; then
		printf '%s made %s formatted bootstrap whoami calls, expected 1\n' \
			"$label" "$json_call_count" >&2
		exit 1
	fi
}

output_file="$tmpdir/staging-output"

for mode in success reordered; do
	run_staging 0 0 "$mode"
	assert_revoke_count 1 "$mode staging validation"
	assert_redacted_output "$mode staging validation"
	assert_json_whoami_call "$mode staging validation"
done

failure_modes=(
	missing-group
	similar-group
	groups-absent
	groups-null
	groups-string
	groups-object
	groups-mixed
	wrong-username
	missing-username
	malformed-json
	command-failure
)
for mode in "${failure_modes[@]}"; do
	run_staging 1 0 "$mode"
	assert_revoke_count 1 "$mode staging validation"
	assert_redacted_output "$mode staging validation"
	assert_json_whoami_call "$mode staging validation"
done

run_staging 1 1 success
assert_revoke_count 2 'persistent Secret staging validation'
assert_redacted_output 'persistent Secret staging validation'
assert_json_whoami_call 'persistent Secret staging validation'

printf 'staging validation tests passed\n'
