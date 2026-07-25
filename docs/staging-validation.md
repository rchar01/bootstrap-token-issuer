# Staging Validation Contract

## Ownership

`bootstrap-token-issuer` owns the application contract, the Helm chart, and the
reference validator in `hack/staging-validate.sh`. `platform-config` owns the
Ansible workflow that deploys candidates, supplies real cluster values and
credentials, runs the staging checks, and rolls the deployment back.

Real inventories, API endpoints, source CIDRs, kubeconfigs, and registry
credentials must remain in the private configuration and secret stores used by
`platform-config`. They must not be copied into this repository or returned in
release evidence.

Candidate execution belongs in an operator-triggered maintenance workflow, not
routine `site.yml` convergence. Public Ansible orchestration belongs in
`platform-config`; inventory values remain in `platform-private`, and
kubeconfigs and credentials remain in the outside-Git secret store.

The platform-config workflow is not implemented at the time this contract is
introduced. Publishing v0.3.0 may proceed from the repository's local release
gates, but production rollout remains blocked until platform-config implements
the workflow and returns conforming evidence for the public artifacts.

## Artifact Inputs

The release operator provides these non-secret final-release inputs to the
platform workflow:

- exact `bootstrap-token-issuer` source commit
- public image reference `codeberg.org/rch/bootstrap-token-issuer:0.3.0`
- immutable public image digest
- image `org.opencontainers.image.revision` label
- public OCI chart reference and immutable chart digest
- chart version and tagged source commit
- expected Kubernetes minor, which must be one of the tested 1.29 or 1.35 lanes

The evidence schema calls this object `candidate` because the final public
release is still the artifact being evaluated for production rollout.

The workflow supplies environment-specific values from its private sources:

- staging inventory and administrative kubeconfig
- Kubernetes context and namespace
- bastion-reachable bootstrap API server URL
- API server destination and service-proxy source CIDRs
- any registry pull credentials required by the staging cluster

The workflow must select an execution environment with Helm, `jq`, `timeout`,
and a kubectl client matching the tested cluster lane. It must have an explicit
way to obtain the exact application source commit. It must not assume the sibling
checkout is mounted into the platform-config development container or that the
chart supports `imagePullSecrets`; use the public release artifacts or existing node-level
registry configuration.

## Platform Validation Workflow

The `platform-config` workflow must perform these steps before production
rollout:

1. Check out the exact application source commit and reject a dirty checkout.
2. Resolve the public image tag to its registry digest and verify the image's
   `org.opencontainers.image.revision` label equals the full source commit.
3. Record whether the Helm release exists and, when it does, its current revision
   and running image digest as the rollback target.
4. Resolve the public OCI chart version to its registry digest, verify its
   `version` and `appVersion`, and confirm the release manifest records the same
   chart digest and tagged source release.
5. Apply that verified public chart with the environment's existing private
   values.
6. Wait for the Deployment rollout and confirm the running container image ID
   matches the supplied digest.
7. Parse the issuer startup log under `no_log: true` and verify its `git_commit`
   field equals the full source commit; emit only the boolean result.
8. Run separate Ansible assertions for every stable assertion ID below. The
   workflow may also run `hack/staging-validate.sh` from the verified source as
   a defense-in-depth aggregate check.
9. Write a redacted result matching `staging-validation-result.schema.json`.
10. On a failure after staging state changed, execute the rollback contract and
   report the candidate as rejected. A failure before mutation is a rejection
   with rollback marked `not_required`.

The final image must be built by the release-tools and GoReleaser publication
path so the revision label and embedded runtime commit are available. The
workflow must not use a mutable branch checkout as evidence. The source commit,
image tag, image digest, revision label, runtime commit, chart reference, chart
digest, release manifest, and chart metadata must identify the same release.

JSON Schema consumers must also compare `sourceCommit`, `imageRevision`,
`runtimeCommit`, and `chartSourceCommit` directly. Draft 2020-12 does not
portably express equality between arbitrary instance properties; the
`image_revision_matches`, `runtime_commit_matches`, and `chart_source_matches`
assertions record those comparisons.

## Required Assertions

The workflow passes only when every assertion ID below has status `pass`:

- `kubernetes_minor_supported`: server minor is 1.29 or 1.35
- `source_checkout_exact`: checkout equals the full supplied commit and is clean
- `image_digest_resolved`: public image tag resolves to the supplied digest
- `image_revision_matches`: OCI revision label equals the supplied source commit
- `runtime_commit_matches`: startup `git_commit` equals the source commit
- `chart_digest_resolved`: public chart version resolves to the supplied digest
- `chart_source_matches`: chart version, appVersion, release manifest, and tagged
  source equal the supplied release
- `deployment_available`: release Deployment rollout succeeds
- `running_image_matches`: running container image ID equals the public image digest
- `service_contract`: Service is `bastion-token-issuer` with port name `http`
- `service_endpoints_ready`: Service has ready endpoints
- `network_policy_enabled`: candidate values enable NetworkPolicy
- `network_policy_present`: expected NetworkPolicy exists
- `network_policy_positive_path`: issuer API egress and API-server service-proxy
  ingress succeed under the staging CNI
- `network_policy_negative_path`: a test Pod outside every allowed namespace and
  source range cannot reach the issuer Service `/healthz` endpoint directly
- `health_proxy`: `/healthz` succeeds through the exact service proxy path
- `ready_proxy`: `/readyz` succeeds through the exact service proxy path
- `issue_contract`: an allowed request returns a six-character lowercase
  `tokenId` identifier without the secret component, plus a bootstrap kubeconfig
  containing the exact configured API server URL
- `bootstrap_identity`: kubeconfig authenticates as
  `system:bootstrap:<tokenId>`
- `bootstrap_group`: identity includes
  `system:bootstrappers:platform-users`
- `token_secret_present`: matching bootstrap token Secret exists before revoke
- `revoke_contract`: response is valid JSON with `.revoked == true`
- `token_secret_absent`: matching Secret is absent after revoke
- `credential_rejected`: bootstrap kubeconfig receives an expected
  authentication rejection after propagation
- `admin_auth_healthy`: administrative kubeconfig still authenticates
- `redaction_enforced`: workflow output contains none of the prohibited values

The reference validator creates one short-lived bootstrap token and attempts to
revoke it during cleanup when validation fails before confirmed deletion.

## Secret Handling

Each Ansible task that handles issue or revoke response bodies, generated
kubeconfigs, bearer tokens, token IDs, Secret names, private endpoints, or raw
application logs must use `no_log: true`. A following task may derive and emit
only the stable assertion ID and its `pass`, `fail`, or `not_run` status.
Workflow output must never include:

- full issue responses
- bootstrap kubeconfigs or bearer tokens
- raw token IDs or bootstrap Secret names containing token IDs
- kubeconfig contents, registry credentials, or private API endpoints

Diagnostics may include the assertion name, sanitized environment label,
candidate source commit, public image reference, image digest, Kubernetes minor,
workflow commit, timestamps, and pass or fail status.

## Rollback Contract

Before applying a candidate, the workflow records under `no_log: true` whether a
Helm release exists, its revision, and its running image digest.

Provenance failures before any apply reject the candidate without rollback. Any
failure after Helm changes staging state triggers rollback:

- for an existing release, run Helm rollback to the recorded revision, wait for
  a healthy rollout, and verify the running image digest equals the recorded
  digest
- for a first install, uninstall the release under test, verify the Helm release
  is absent, and verify every resource from the rendered release manifest is
  absent; this includes the Deployment, Service, ConfigMap, ServiceAccount,
  NetworkPolicy, PodDisruptionBudget, optional ServiceMonitor, and the Role and
  RoleBinding installed in `kube-system`
- in all cases, compare bootstrap token Secret state captured before and after
  the workflow under `no_log: true` and fail cleanup if a release-created
  Secret remains
- if cleanup or rollback fails, stop automatic retries, mark the workflow failed,
  and require operator intervention before another rollout attempt or production
  promotion

Rollback evidence separately records whether the rollout became healthy, the
running image matched the recorded target, or first-install release resources
were absent. A single aggregate rollback exit status is insufficient.

Successful validation leaves the public release deployed in staging until
production rollout or an explicit operator rollback.

## Required Evidence

The platform workflow returns a redacted JSON result conforming to
`staging-validation-result.schema.json`. A sanitized example is provided in
`staging-validation-result.example.json`. It contains:

- workflow repository commit and run identifier
- application source commit
- public image reference and immutable digest
- public OCI chart reference, immutable digest, version, and source commit
- Kubernetes server minor
- rollout result and digest-match result
- one `pass`, `fail`, or `not_run` result for every stable assertion ID
- credential cleanup result
- rollback target, trigger, strategy, and verified result without private values
- start and completion timestamps

Production rollout may proceed only when the result identifies the exact tagged
source commit and public artifact digests, reports overall outcome `pass`,
reports every assertion as `pass`, confirms credential cleanup, and requires no
rollback.

## Production Gate Outcome

After publication, `platform-config` upgrades staging to the public `0.3.0`
image and OCI chart, verifies their resolved digests, and runs this validation
before production rollout. A failure does not permit moving the published tag;
it requires rollback and a patch release.
