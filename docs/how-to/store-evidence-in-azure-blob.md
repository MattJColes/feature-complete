---
description: Host a run's photos and videos in Azure Blob Storage behind capability URLs, written keyless from the post job through Entra workload identity.
---

# Store Evidence in Azure Blob

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** you want photos and video previews to show inline in the posted
comment, from an Azure Blob Storage container you own. At the end, the post
job uploads each evidence file with an Entra workload identity, and the
comment links to it by a
[capability URL](../reference/glossary.md#capability-url).

## Before You Start

- A working verify and post job. See
  [Use as a GitHub Action](use-as-github-action.md).
- An Azure storage account you pay for, and rights to register an Entra app
  or a user-assigned managed identity.
- A clear answer to "who may open these links?" (step 1).

## Steps

1. **Understand who can open the evidence.** Each blob is public, but its
   path holds a random 256-bit token: `<prefix>/<token>/<sha256>.<ext>`.
   Anyone with the link can open it; nobody can find it without the link.
   Signed URLs (SAS) are not used, because keyless credentials last about an
   hour and a signed link cannot outlive them
   ([ADR 0008](../decisions/0008-evidence-stores.md)). The screens show
   seeded test data only, never customer data.
2. **Allow anonymous reads of blobs, but no listing.** Set the container's
   anonymous access to blobs only, not to the container, so it cannot be
   listed. The storage account must allow anonymous blob access. Its blob
   endpoint, or a CDN in front of it, becomes `public_base_url`.
   TODO(phase-2): test that listing is refused.
3. **Add an expiry rule.** Add a lifecycle management rule that deletes blobs
   under the prefix after `ttl_days` (30 by default, a default to tune).
   `fcx doctor` checks the rule and prints the command to add it.
4. **Give the post job, and only the post job, write access.** Add a
   federated credential for your post workflow to an Entra app or managed
   identity. Give it a role that can write blobs in that container only. The
   verify job never holds store credentials. TODO(phase-2): name the post
   job's inputs and its `id-token` permission.
5. **Add the store to the manifest.** For Azure Blob, `bucket` is the
   container name.

    ```yaml
    evidence:
      store:
        kind: azure_blob
        bucket: <container name>
        prefix: fc
        public_base_url: https://<account>.blob.core.windows.net/<container>
        ttl_days: 30
    ```

    TODO(phase-2): say where the storage account name is set, if not from
    `public_base_url`.

6. **On a private repo, acknowledge the trade.** Private GitHub repos default
   to artifact only. A bucket store there needs
   `private_repo_ack: capability_urls`. Without it the post job uploads
   nothing, falls back to the artifact and warns. With it, anyone a link is
   forwarded to can open that run's evidence.

## Check It Worked

- The posted comment shows photos and the GIF preview inline.
- Each image has alt text naming the
  [criterion](../reference/glossary.md#criterion) and the shot. A viewer who
  cannot reach the container still reads the
  [verdict](../reference/glossary.md#verdict) and the link to the full
  bundle.
- A list request on the container without credentials is refused.

## Related

- [Evidence store](../reference/glossary.md#evidence-store) in the glossary
- [Verify with Azure](verify-with-azure.md)
- [ADR 0008: evidence stores](../decisions/0008-evidence-stores.md)
- [Data and privacy](../explanation/data-and-privacy.md)
- [Report format: size caps](../reference/report-format.md#size-caps)
