#!/usr/bin/env bash

revoke_response_is_success() {
	local response="$1"
	printf '%s' "$response" | jq -e 'type == "object" and .revoked == true' >/dev/null 2>&1
}

wait_for_authentication_rejection() {
	local kubectl_command="$1"
	local bootstrap_kubeconfig_file="$2"
	local wait_seconds="$3"
	local interval_seconds="$4"
	local auth_error=""
	local deadline=$((SECONDS + wait_seconds))
	local sleep_seconds

	AUTH_REJECTION_RESULT=authenticated
	while true; do
		auth_error=""
		if auth_error="$("$kubectl_command" --kubeconfig "$bootstrap_kubeconfig_file" auth whoami 2>&1)"; then
			AUTH_REJECTION_RESULT=authenticated
		else
			AUTH_REJECTION_RESULT=unexpected_failure
			case "$auth_error" in
			*Unauthorized* | *"provide credentials"*)
				if kctl auth whoami >/dev/null 2>&1; then
					AUTH_REJECTION_RESULT=rejected
					return 0
				fi
				AUTH_REJECTION_RESULT=admin_unavailable
				;;
				esac
		fi
		if ((SECONDS >= deadline)); then
			break
		fi
		sleep_seconds="$interval_seconds"
		if ((sleep_seconds > deadline - SECONDS)); then
			sleep_seconds=$((deadline - SECONDS))
		fi
		sleep "$sleep_seconds"
	done

	return 1
}
