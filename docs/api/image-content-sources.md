# Service-owned image content sources

The operator merges service-owned image content sources (IDMS-style
`source` + `mirrors` entries) into every HostedCluster it renders. This is how
platform-managed mirrors, such as the zero-egress ECR redirect, are delivered
to the guest cluster's `spec.imageContentSources`.

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `SERVICE_IMAGE_CONTENT_SOURCES` | empty | JSON array of `{source, mirrors}` entries merged into every HostedCluster. |
| `ECR_MIRROR_*` | disabled | Platform ECR mirror entries; see [operator configuration](../operator/configuration.md). |

Example:

```json
[
  {
    "source": "quay.io/openshift-release-dev/ocp-release",
    "mirrors": [
      "123456789012.dkr.ecr.us-east-1.amazonaws.com/ocp-release"
    ]
  }
]
```

## Semantics

- Entries are validated when the operator starts: canonical registry/repository
  references only (no tags, digests, wildcards, or uppercase), at most 255
  entries, at most 255 mirrors per source, and no duplicate sources.
- ECR mirror entries and `SERVICE_IMAGE_CONTENT_SOURCES` are combined,
  de-duplicated by source (duplicates are an error), and sorted by `source`
  before being written to `HostedCluster.spec.imageContentSources`.
- Service entries are never persisted in the customer-controlled Cluster spec,
  so a customer update cannot remove them.

## Customer-configured entries

Customer entries are managed through the Day 2
[image mirrors API](image-mirrors.md) and stored as service-set state on the
Cluster. `spec.hostedCluster.imageContentSources` itself remains service-set and
hidden in the field registry; the operator merges the customer entries with the
service entries described above when rendering the HostedCluster. ROSA CLI and
Terraform client support remain follow-ups in ROSAENG-65153.
