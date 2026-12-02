# ROSAENG-65153: Image Digest Mirror Sets (IDMS) Implementation Plan

- **Status:** Partially implemented — validation, persistence, handler, render, config/chart wiring, and API documentation complete; Phase 0 decisions, live-cluster verification, and consumer compatibility remain
- **Jira:** [ROSAENG-65153](https://redhat.atlassian.net/browse/ROSAENG-65153)
- **Parent:** ROSA-1127
- **Epic:** Image Digest Mirror Sets (IDMS)
- **Acceptance test:** `[id:84761]`, `openshift/rosa/tests/e2e/test_rosacli_image_mirror.go#L50`
- **Last updated:** 2026-11-03

> **Scope caveat:** The Jira Requirements and Out of Scope sections still say "to be filled in by Product Manager". This plan therefore separates confirmed code facts from proposed product behavior and marks decisions that must be confirmed before implementation.

> **Implementation path note:** The work below was implemented in the existing `api/`, `seaplane-api/`, and `seaplane-operator/` modules. The `platform-api/` and `hyperfleet-operator/` paths referenced in the original plan are not the active implementations in this worktree.

## Summary

Customers need to configure image mirrors on ROSA hosted clusters so image pulls can be redirected by digest from public registries such as Quay to private registries such as ECR. The configuration must not expose Red Hat entitled builds or conflict with service-owned zero-egress mirror configuration.

The important finding is that the API plumbing already exists:

- The public field `spec.hostedCluster.imageContentSources` is visible and mutable.
- The field is in the generated field registry, public OpenAPI schema, CRD, and pathbind draft.
- The platform API conversion and HyperShift operator passthrough preserve the field.
- HyperShift converts the field into an `ImageDigestMirrorSet` on the guest cluster and rolls NodePools when it changes.

This is therefore not a new passthrough-field project. The missing work is the product contract and hardening around it:

- input validation and canonicalization rules;
- protection of Red Hat/service-owned registry namespaces;
- separation of customer and service-owned mirror entries;
- deterministic merge behavior so customers cannot remove service entries;
- explicit create/update/clear semantics;
- lifecycle, rollout, and E2E coverage;
- downstream ROSA CLI/Terraform and legacy `rosa image-mirror` compatibility work.

## Goals

1. Allow a customer to configure image mirrors for a hosted cluster at creation and on day 2.
2. Persist and return the customer configuration through the existing public API field.
3. Propagate the effective, merged mirror list to `HostedCluster.spec.imageContentSources` without dropping or overwriting service-owned entries.
4. Reject malformed, duplicate, protected, or conflicting entries with the existing structured HTTP 422 validation response.
5. Make update behavior explicit: omitted preserves, a supplied list replaces the customer list, and an empty list clears it.
6. Cover the behavior with unit, handler, conversion, render, and E2E tests.
7. Preserve a path to the v1 E2E scenarios in test `84761` without pretending the existing legacy CLI commands already target HyperFleet.

## Non-Goals

Unless Product Management explicitly expands the scope, this work does not include:

- mirroring or replicating image content into ECR;
- creating registry credentials or modifying pull secrets;
- registry reachability checks during API requests;
- management-cluster IDMS/ICSP configuration for control-plane images;
- a new customer-managed ConfigMap API for IDMS;
- per-entry CRUD resource IDs in the raw `imageContentSources` API;
- structured CLI/Terraform support in the `openshift/rosa` or Terraform provider repositories;
- support for image-name wildcards or `mirrorSourcePolicy` unless confirmed as required.

The current HyperShift field applies to the guest cluster data plane. Pulls made by control-plane pods require a different mechanism and should not be implied by this API.

## Current Implementation State

### Implementation status (2026-11-03)

Implemented and covered by unit, handler, persistence, or render tests:

- Shared reference validation and service-config parsing in `api/v1alpha1/imagecontent/`.
- Cluster create/update validation with indexed HTTP 422 field errors in `seaplane-api/pkg/validation/image_content_sources.go` and the field-validator hook.
- Handler create, replace, omitted-preserve, clear, duplicate, protected, service-conflict, and invalid-reference coverage.
- Public-to-internal round-trip and `MergeSpecJSON` replace/preserve/clear coverage in `seaplane-api/pkg/clients/seaplanedb/image_content_sources_test.go`.
- Service/customer merge, deterministic ordering, collision rejection, protected-namespace defense, effective-size enforcement, and input cloning in `seaplane-operator/internal/render/image_content_sources.go`.
- `SERVICE_IMAGE_CONTENT_SOURCES` parsing for the API and operator, the operator Helm value/environment wiring, and API documentation in `docs/api/image-content-sources.md`.

Not implemented or not verified:

- Phase 0 product, Security, HyperShift, and zero-egress ownership decisions remain open.
- No live-cluster E2E, guest IDMS inspection, NodePool rollout, or registry-pull verification was run.
- The CLI, Terraform provider, and legacy test `84761` compatibility work remains outside this change.
- No authoritative service-owned registry values were added. Both deployments default to an empty service list until the owner supplies values.
- No `+kubebuilder:validation:MaxItems` marker was added; limits are enforced at request validation and render time.
- A release note was not added.

| Area | Evidence | Status | Required action |
|---|---|---|---|
| Public field | `api/v1alpha1/public/hostedclusterspecpassthrough_types.go:61-65` | `imageContentSources` is public and `mutable` | Keep the field unless the product contract requires a different shape |
| Curated passthrough source | `api/v1alpha1/zz_generated.passthrough.go:129-133` | Field and markers exist | Edit this file only if additional schema markers are required |
| Field registry | `hack/api-codegen/pkg/registry/field_metadata.go:566` and `.json:541` | Registered as mutable | No registry change needed for basic behavior |
| Public OpenAPI | `api/v1alpha1/public/openapi.yaml:10158` and `:3532` | Field and item schema exist | Regenerate only if schema markers change |
| Cluster CRD | `hyperfleet-operator/config/crd/bases/hyperfleet.io_clusters.yaml:3136` | Field exists | Validate cross-field and count rules in the platform API |
| Pathbind draft | `clientset/pathbind/pathbind-draft.yaml:221` | `array(object)` on create and update | Consumers still need a structured representation |
| API conversion | `platform-api/pkg/conversion/v1alpha1/cluster.go` | JSON round-trip preserves visible fields | Add explicit regression tests |
| Update merge | `platform-api/pkg/clients/hyperfleetdb/convert.go:20` | Supplied slices are replaced; omitted fields are preserved | Document and test full-list replacement semantics |
| Operator passthrough | `hyperfleet-operator/internal/render/convert.go` | JSON round-trip preserves the field | Add a render regression test |
| Operator HostedCluster rendering | `hyperfleet-operator/internal/render/cluster.go` | No IDMS-specific handling | Add service/customer merge and collision defense |
| Platform API validation | `platform-api/pkg/validation/` | No image-content-source validation | Implement dedicated validation and hook |
| Zero-egress policy | Repository-wide search | No service-owned mirror source or protected-registry policy exists | Resolve the authoritative source and ownership model |
| ROSA CLI | `/Users/emathias/Github/rosa/pkg/hyperfleet/pathbind/cluster_create_gen.go` | Exposes a single JSON string flag, not structured mirror flags | Follow-up or compatibility layer |
| Terraform provider | `/Users/emathias/Github/terraform-provider-rhcs/provider/hyperfleet/pathbind-overrides.yaml` | Exposes a string attribute | Follow-up or compatibility layer |
| Legacy image-mirror E2E | `openshift/rosa` test `84761` | Exercises OCM-era create/list/edit/delete commands and IDs | Map to cloud API tests or build a compatibility adapter |

**Implementation implication:** a request containing `imageContentSources` may already reach HyperShift today, but it is not production-ready because there is no validation, no protected-registry enforcement, and no defense against replacing service-owned entries.

## Proposed API Contract

Use the existing field:

```yaml
spec:
  hostedCluster:
    imageContentSources:
      - source: quay.io/example/application
        mirrors:
          - 123456789012.dkr.ecr.us-east-1.amazonaws.com/example/application
```

### Field semantics

- `source` is the repository referenced by a pull specification.
- `mirrors` is a non-empty list of repositories that may contain the same images. Its order expresses mirror preference, but OpenShift does not guarantee strict runtime contact order.
- The API exposes only `source` and `mirrors`, matching the pinned HyperShift `ImageContentSource` type.
- The customer does not create an IDMS object directly; HyperShift creates the guest-cluster IDMS.
- The customer is responsible for ensuring the pull secret can authenticate to private mirrors.
- A custom registry CA can be supplied through the existing `spec.additionalTrustBundle` field.

### Create semantics

- Omitted or `null`: no customer mirror entries.
- Empty array: accepted as no customer mirror entries.
- Duplicate or protected entries: rejected with HTTP 422 and structured field errors.

### Update semantics

The platform API update is a partial-spec update, but `imageContentSources` is a full-list field:

- Omitted field: preserve the existing customer list.
- Supplied non-empty list: replace the complete customer list.
- Supplied empty list: clear all customer mirror entries.
- `null`: reject as ambiguous; use `[]` to clear.

There are no IDs or per-entry edit/delete operations in this API. A client that wants to edit one source must read the current list, modify it, and submit the complete resulting list. This differs from legacy `rosa image-mirror` behavior and must be handled by the consumer.

### Effective rendered list

The operator should write the effective list to the `HostedCluster` as:

```text
deterministically ordered service-owned entries + validated customer entries
```

Service-owned entries must not be stored only in the mutable customer list. If they are, a full-list customer update can delete them. The recommended model is:

1. Keep `spec.hostedCluster.imageContentSources` customer-owned.
2. Source service-owned zero-egress entries from an operator regional configuration or a separate hidden/service-set field.
3. Merge at render time on every reconciliation.
4. Treat any duplicate source or prohibited overlap as a hard render error rather than silently preferring one side.

The merge should be deterministic. A recommended rule is to sort effective entries by `source` while preserving each entry's mirror order, so equivalent updates do not cause spurious machine-config changes and NodePool rollouts.

## Validation and Security

Add dedicated validation rather than relying only on the generated OpenAPI schema. The API server does not validate requests against the published OpenAPI document at runtime, and absence of `source` in an update can deserialize to an empty string.

### Hook point

- Add `platform-api/pkg/validation/image_content_sources.go`.
- Add table-driven tests in `platform-api/pkg/validation/image_content_sources_test.go`.
- Call the validator from `FieldValidator.validate` when `v.resourceType == "Cluster"`, beside `validateAdditionalTrustBundle` in `platform-api/pkg/validation/field_validator.go`.
- Validate the flattened path `spec.hostedCluster.imageContentSources`.
- Return errors using indexed paths such as `spec.hostedCluster.imageContentSources[0].source` and `...mirrors[1]`.
- Do not validate or reject the field when it is omitted from an update.

Existing handler paths already convert these errors to `CLUSTERS-MGMT-VALIDATION-001` / HTTP 422:

- create: `platform-api/pkg/handlers/cluster.go:163`;
- update: `platform-api/pkg/handlers/cluster.go:392`.

### Proposed rules

| Check | Proposed behavior |
|---|---|
| Value shape | Require an array of objects with a `source` string and `mirrors` array of strings |
| Count | At most 255 effective entries; reserve capacity for service-owned entries when known |
| `source` | Required, non-empty, at most 255 characters |
| `source` format | A registry/repository reference, not a URL; reject schemes, credentials, tags, digests, whitespace, and uppercase repository paths |
| `mirrors` | Require at least one mirror; at most 255 mirrors per source; each at most 255 characters |
| Mirror format | Same repository-reference rules as `source` |
| Duplicate sources | Reject after normalization |
| Duplicate mirrors | Reject duplicates within one source; duplicates across different sources may be legitimate |
| Source equals mirror | Reject after normalization |
| Wildcards | Reject in the first implementation unless Product Management and HyperShift tests confirm support |
| Protected registries | Reject customer entries that match protected source or mirror prefixes (see below) |
| Service overlap | Reject customer entries whose source collides with a service-owned source |
| Reachability/auth/TLS | Do not check synchronously; document that failures appear during cluster reconciliation or image pull |

Prefer a proven reference parser such as `github.com/distribution/reference` over a hand-rolled repository regex. If adding a dependency is undesirable, isolate a small parser/validator package and cover it with the same table tests. Validation should reject non-canonical input rather than silently rewriting customer values.

HyperShift currently permits an entry with no mirrors, but such an entry has no useful IDMS effect. Requiring at least one mirror is a proposed product rule and should be confirmed with the Jira owner.

### Protected registry baseline

The legacy UHC implementation provides a starting point for the protected list:

- `quay.io/openshift-release-dev/ocp-v4.0-art-dev`
- `quay.io/openshift-release-dev/ocp-release`
- `quay.io/app-sre`
- when the corresponding feature is enabled:
  - `registry.redhat.io`
  - `registry.access.redhat.com`

The final list and match semantics must be confirmed with Security and the zero-egress owner. Proposed default:

- compare normalized registry/repository paths using exact-or-path-prefix matching, not substring matching;
- reject a customer source under a protected namespace;
- reject a customer mirror under a protected namespace as defense in depth;
- preserve service-owned entries even when the customer list is cleared or replaced;
- fail the render if an overlap is still detected, rather than silently choosing a winner.

## HyperShift and Lifecycle Behavior

Pinned dependency: `github.com/openshift/hypershift/api v0.0.0-20260625052409-9acec4759a16`.

Confirmed from the pinned API and HyperShift source:

- `HostedCluster.spec.imageContentSources` has an outer maximum of 255 entries.
- Each source and mirror is limited to 255 characters.
- Each source has at most 255 mirrors.
- HyperShift copies the field to the `HostedControlPlane`.
- The Hosted Cluster Config Operator creates an `ImageDigestMirrorSet` from the list for OCP 4.13 and later.
- Changing the effective list regenerates machine configuration and rolls all existing NodePools.
- The API request does not wait for the rollout to finish.

Two items require an implementation spike rather than assumptions:

1. **Immutability:** upstream comments mark `source` and `mirrors` as immutable, but the pinned generated HyperShift CRD does not contain a CEL rule enforcing per-entry immutability. Verify actual update behavior against the supported HyperShift/OCP combination. Do not advertise per-entry editing until this is proven.
2. **Fallback policy:** HyperShift's IDMS conversion sets only `source` and `mirrors`; it does not expose `mirrorSourcePolicy`. An empty policy may allow fallback to the original source. If strict zero-egress means never contacting the public source, this API alone may not provide that guarantee, and network policy or another image-policy mechanism must be part of the design.

The comment that HyperShift "expects a ConfigMap" appears to refer to HyperShift-generated ignition/configuration data. In the pinned version, no customer-managed ConfigMap is required for `HostedCluster.spec.imageContentSources`. Confirm this with the HyperShift owner before adding one.

## Implementation Plan

### Phase 0: Resolve product and ownership decisions

- [ ] Obtain the missing PM requirements and out-of-scope section from the Jira owner.
- [ ] Confirm day-2 support: add, replace, clear, and whether individual sources must be editable.
- [ ] Identify the authoritative service-owned zero-egress configuration and its owner.
- [ ] Confirm whether protected matching applies only to sources or to both sources and mirrors.
- [ ] Confirm wildcard support and the exact protected namespace list.
- [ ] Run a small HyperShift spike to verify update semantics, IDMS creation, fallback policy, and NodePool rollout.
- [ ] Decide whether the feature needs a Preview gate. The field is already public, so adding a gate would be a behavior change and requires an explicit decision.
- [ ] Decide whether this story owns ROSA CLI/Terraform compatibility or only the platform API behavior.

### Phase 1: Add validation and unit coverage

- [x] Add the validation implementation (in `seaplane-api/pkg/validation/image_content_sources.go` in this worktree).
- [x] Implement shape, count, reference, duplicate, wildcard, protected-registry, and service-overlap checks.
- [x] Add the cluster-specific call in the field validator.
- [x] Add table-driven tests for create, update, omitted, empty, malformed, duplicate, protected, and maximum-size cases.
- [x] Add handler tests proving HTTP 422 and indexed field errors for both create and update.
- [ ] Decide whether to add `+kubebuilder:validation:MaxItems=255` to the curated passthrough field. If added, edit `api/v1alpha1/zz_generated.passthrough.go`, run code generation, and verify the public OpenAPI and CRD outputs.

### Phase 2: Implement service/customer merge and rendering

- [ ] Define the authoritative service-owned mirror configuration in regional configuration or a dedicated hidden/service-set source. The configuration mechanism is implemented; the authoritative values remain a Phase 0 decision.
- [x] Extend `render.RegionalConfig` and the `ClusterResources` call path for service-owned entries.
- [x] Add a pure `mergeImageContentSources` helper with deterministic ordering and collision detection.
- [x] Apply the merged list in `hostedCluster()` before the resource is emitted, without changing the customer value stored in the database.
- [x] Return a clear render error on collisions or invalid service configuration so the existing reconcile failure path is used; entries are never silently dropped.
- [x] Add a defense-in-depth validation test proving a customer list cannot delete or override service-owned entries.

### Phase 3: Conversion and rendering regression tests

- [x] Add a public-to-internal conversion test proving `imageContentSources` survives create conversion.
- [x] Add a `MergeSpecJSON` test proving a supplied list replaces the previous list, an omitted field is preserved, and `[]` clears it.
- [x] Add an operator render test proving the customer list reaches `HostedCluster.Spec.ImageContentSources` unchanged when there are no service entries.
- [x] Add a render test proving service and customer entries are both present in deterministic order.
- [x] Add a collision test proving duplicate/protected sources fail rendering.
- [ ] Confirm machine-config and NodePool rollout expectations in an integration environment rather than only with fixture objects.

### Phase 4: E2E and consumer compatibility

- [ ] Add an API E2E that creates or updates a cluster with a valid mirror set, reads it back, replaces it, clears it, and verifies the rendered `HostedCluster`/guest IDMS.
- [ ] Add negative E2E cases for duplicate sources, invalid references, and protected registries.
- [ ] Verify the winning mirror configuration through the guest cluster's `cluster` IDMS and a NodePool rollout.
- [ ] Map v1 test `84761` scenarios to the new API semantics.
- [ ] If exact legacy CLI compatibility is required, implement it in `openshift/rosa` as a translation layer: list current entries, modify by source, and send the full replacement list. Per-entry `--id` operations need a stable synthetic identifier or a separate compatibility API.
- [ ] Add structured CLI/Terraform representation follow-ups; the current consumer surfaces use a JSON string and cannot express a clear operation cleanly.

### Phase 5: Documentation and rollout notes

- [x] Document that updates are asynchronous and roll all NodePools.
- [x] Document full-list replacement and the need to resend all customer entries when editing one source.
- [x] Document pull-secret authentication, ECR endpoints, and custom CA requirements.
- [x] Document protected registries and the service-owned merge behavior.
- [ ] Add a release note describing the data-plane-only behavior and any Preview limitations.

## Test Plan

| Layer | Location | Cases |
|---|---|---|
| Validation unit tests | `platform-api/pkg/validation/image_content_sources_test.go` | Omitted, empty, malformed, valid, duplicate, protected, limits, wildcard, normalization |
| Field validator integration | `platform-api/pkg/validation/field_validator_test.go` | Cluster create and update hook behavior; omitted update field preserved |
| Handler tests | `platform-api/pkg/handlers/cluster_test.go` | HTTP 422, error code, indexed field paths, successful create/update |
| Conversion tests | `platform-api/pkg/clients/hyperfleetdb/convert_test.go` and `platform-api/pkg/conversion/v1alpha1/cluster_test.go` | Round-trip, replace, preserve omitted, clear |
| Render tests | `hyperfleet-operator/internal/render/cluster_test.go`, `convert_test.go` | Passthrough, deterministic merge, protected collision, empty list |
| Operator integration | `hyperfleet-operator/test/` | HostedCluster is applied with the effective list; existing reconcile failure path is visible |
| API E2E | `test/e2e-api/` | Create, read, replace, clear, invalid input |
| Cluster E2E | `test/e2e-cli/` or the HyperFleet E2E suite | Guest IDMS content, NodePool rollout, pull through private mirror |

## Verification Commands

Run the narrow suites during development:

```bash
cd platform-api && go test -race ./pkg/validation ./pkg/handlers ./pkg/clients/hyperfleetdb ./pkg/conversion/...
cd hyperfleet-operator && go test -race ./internal/render
```

Run repository checks before review:

```bash
make generate
make verify
make test-api
make test-operator
make test-api-codegen
make test-clientset
make lint
```

Run the broader suite for cross-module changes:

```bash
make test-unit
```

If no API types or markers change, `make generate` may produce no diff, but `make verify` should still be run. Do not hand-edit generated artifacts; update the curated passthrough source and regenerate.

## Dependencies and Follow-Ups

- **Product Management:** missing requirements and out-of-scope decisions are the largest schedule risk.
- **Service-owned registry configuration:** needs an authoritative owner and delivery mechanism before collision handling can be completed.
- **HyperShift:** confirm update/immutability behavior, ConfigMap expectations, rollout behavior, and fallback policy.
- **Security:** approve protected registry matching and whether mirror-side matching is required.
- **ROSA CLI:** expose structured mirror input or compatibility commands; the current `--image-content-sources` value is a JSON string.
- **Terraform provider:** replace or augment the string attribute with a structured block and add clear semantics.
- **E2E infrastructure:** requires access to a private registry or ECR mirror, credentials in the pull secret, and a day-2 cluster capable of observing node rollout.

## Risks

| Risk | Impact | Mitigation |
|---|---|---|
| PM requirements remain empty | Scope may expand into a broad IDMS management API | Treat this plan as phase 1 and require sign-off before coding |
| Zero-egress source is unavailable | Customer entries may collide with service entries at runtime | Make the merge source a Phase 0 dependency and keep the render merge isolated |
| Customers can replace the whole list | They could remove service-owned entries if ownership is modeled incorrectly | Keep service entries separate and re-merge on every render |
| Upstream entries are immutable | Day-2 edit/remove may fail after admission | Spike actual behavior before promising per-entry CRUD |
| No `mirrorSourcePolicy` passthrough | Zero-egress cannot be guaranteed against source fallback | Confirm network/fallback guarantees or add a separate policy mechanism |
| Every change rolls workers | Updates can be operationally disruptive | Document clearly; deterministic ordering avoids no-op changes |
| Legacy CLI compatibility mismatch | Test `84761` will not pass against HyperFleet unchanged | Build a translation layer or map the test to API semantics |
| Registry auth/TLS failures are not caught at API time | Cluster may reconcile successfully but image pulls fail | Document prerequisites and add E2E pull verification |

## Open Questions

1. What are the final PM requirements and explicit non-goals?
2. Is day-2 create/update/delete required, or only configuration during cluster creation?
3. What is the authoritative zero-egress/protected-registry configuration in Seaplane, and who owns it?
4. Does HyperShift require a customer-managed ConfigMap, or is the direct `HostedCluster.spec.imageContentSources` field sufficient? Current pinned code indicates the latter.
5. How should the product behave if upstream immutability prevents modifying an existing entry?
6. Must zero-egress guarantee that a failed mirror never falls back to the public source? If yes, what supplies `mirrorSourcePolicy: NeverContactSource` or equivalent?
7. Should protected matching block only sources, or sources and mirrors? Exact match or path-prefix match?
8. Are wildcard source patterns required?
9. Does test `84761` need literal legacy CLI compatibility, or should it be translated to equivalent HyperFleet API/CLI tests?
10. Is a Preview feature gate required, or is the existing public field being hardened and shipped without a gate?

## Acceptance Criteria

- [x] A cluster can be created with a valid `spec.hostedCluster.imageContentSources` list through the platform API.
- [x] The same list can be replaced or cleared on day 2; omission preserves the existing list.
- [x] The operator renders customer and service-owned entries into the `HostedCluster` deterministically, and customers cannot remove or override service-owned entries.
- [x] Malformed, duplicate, oversized, protected, and service-conflicting entries return HTTP 422 with indexed field errors.
- [x] Existing conversion and render behavior is covered by regression tests.
- [ ] The guest cluster receives a matching IDMS and NodePool rollout behavior is documented and verified.
- [ ] The selected protected-registry policy prevents exposure of entitled build namespaces. A proposed baseline is enforced, but Security has not confirmed the final list or semantics.
- [ ] E2E test `84761` is either passing through an approved compatibility layer or has an approved mapped test that covers create, list/read, update, delete/clear, validation, and readiness.
- [ ] The API, CLI, and Terraform surfaces clearly describe full-list replacement and asynchronous NodePool rollout. The API documentation is complete; CLI and Terraform remain.

## Reference Files

- `api/v1alpha1/zz_generated.passthrough.go`
- `api/v1alpha1/public/hostedclusterspecpassthrough_types.go`
- `hack/api-codegen/pkg/registry/field_metadata.go`
- `platform-api/pkg/validation/field_validator.go`
- `platform-api/pkg/validation/additional_trust_bundle.go`
- `platform-api/pkg/handlers/cluster.go`
- `platform-api/pkg/clients/hyperfleetdb/convert.go`
- `hyperfleet-operator/internal/render/cluster.go`
- `hyperfleet-operator/internal/render/convert.go`
- `hyperfleet-operator/internal/render/types.go`
- `clientset/pathbind/pathbind-draft.yaml`
- `test/e2e-api/`
- `test/e2e-cli/cluster_test.go`
