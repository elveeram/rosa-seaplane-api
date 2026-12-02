# Day 2 image mirrors (IDMS)

ROSA HCP clusters can redirect image pulls by digest using ImageDigestMirrorSet
(IDMS) entries. HyperFleet exposes this as a Day 2 resource scoped to a cluster:

```
/api/v0/clusters/{cluster_id}/image_mirrors
/api/v0/clusters/{cluster_id}/image_mirrors/{mirror_id}
```

## Endpoints

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/api/v0/clusters/{cluster_id}/image_mirrors` | Create a mirror entry (cluster must be `Ready`). |
| `GET` | `/api/v0/clusters/{cluster_id}/image_mirrors` | List mirror entries (sorted by `id`). |
| `GET` | `/api/v0/clusters/{cluster_id}/image_mirrors/{mirror_id}` | Get one entry. |
| `PATCH` | `/api/v0/clusters/{cluster_id}/image_mirrors/{mirror_id}` | Replace the entry's `mirrors` list. |
| `DELETE` | `/api/v0/clusters/{cluster_id}/image_mirrors/{mirror_id}` | Delete the entry. |

## Payload

```json
{
  "id": "corp-registry",
  "type": "digest",
  "source": "registry.example.com/team",
  "mirrors": ["mirror.corp.com/team", "backup.corp.com/team"]
}
```

## Semantics

- Day 2 only: create/update/delete require the cluster to be in `Ready`.
- `id` must be unique per cluster, lowercase alphanumeric/hyphens, max 63
  characters, and is immutable.
- `source` must be unique per cluster, is immutable, and is validated as a
  registry repository reference (wildcard hosts such as `*.example.com` are
  accepted; tags, digests, URLs, uppercase, and whitespace are rejected).
- `type` currently only supports `digest` (default).
- `mirrors` must contain at least one registry repository; PATCH replaces the
  list wholesale.
- Sources matching protected namespaces (`quay.io/openshift-release-dev/...`,
  `quay.io/app-sre`, `registry.redhat.io`, `registry.access.redhat.com`) are
  rejected to protect entitled builds and zero-egress entries.
- Every effective change rewrites `HostedCluster.spec.imageContentSources` and
  triggers a rollout of all NodePools in the cluster.
- Entries are persisted on the Cluster as service-set state and merged by the
  operator with the platform ECR mirror and `SERVICE_IMAGE_CONTENT_SOURCES`
  entries; customers cannot remove service-owned entries.

## Non-goals

- No connectivity or mirror-availability checks.
- No validation against cluster allowed/blocked registry policy; OpenShift
  enforces that at pull time.
- No pull-secret or private-registry authentication handling.
