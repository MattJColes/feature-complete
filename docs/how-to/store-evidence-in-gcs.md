---
description: Host a run's photos and videos in a Google Cloud Storage bucket behind capability URLs, written keyless from the post job through WIF.
---

# Store Evidence in GCS

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** you want photos and video previews to show inline in the posted
comment, from a Google Cloud Storage bucket you own. At the end, the post job
uploads each evidence file with a keyless
[WIF](../reference/glossary.md#wif) credential, and the comment links to it
by a [capability URL](../reference/glossary.md#capability-url).

## Before You Start

- A working verify and post job. See
  [Use as a GitHub Action](use-as-github-action.md).
- A Google Cloud project you pay for, where you can create a bucket, a
  workload identity pool and a service account.
- A clear answer to "who may open these links?" (step 1).

## Steps

1. **Understand who can open the evidence.** Each object is public, but its
   path holds a random 256-bit token: `<prefix>/<token>/<sha256>.<ext>`.
   Anyone with the link can open it; nobody can find it without the link.
   Signed URLs are not used, because keyless credentials last about an hour
   and a signed link cannot outlive them
   ([ADR 0008](../decisions/0008-evidence-stores.md)). The screens show
   seeded test data only, never customer data.
2. **Allow anonymous reads of objects, but no listing.** Grant public read on
   objects without granting list access, and serve the bucket at a base URL
   that becomes `public_base_url`. TODO(phase-2): name the exact role and
   test that listing is refused.
3. **Add an expiry rule.** Add a lifecycle rule that deletes objects under the
   prefix after `ttl_days` (30 by default, a default to tune). `fc doctor`
   checks the rule and prints the command to add it.
4. **Give the post job, and only the post job, write access.** Create a
   service account that can create objects under the prefix, and let your
   repository's post workflow impersonate it through a workload identity
   pool. The verify job never holds store credentials. TODO(phase-2): name
   the post job's inputs and its `id-token` permission.
5. **Add the store to the manifest.**

    ```yaml
    evidence:
      store:
        kind: gcs
        bucket: <bucket name>
        prefix: fc
        public_base_url: https://<base URL that serves the bucket>
        ttl_days: 30
    ```

6. **On a private repo, acknowledge the trade.** Private GitHub repos default
   to artifact only. A bucket store there needs
   `private_repo_ack: capability_urls`. Without it the post job uploads
   nothing, falls back to the artifact and warns. With it, anyone a link is
   forwarded to can open that run's evidence.

## Check It Worked

- The posted comment shows photos and the GIF preview inline.
- Each image has alt text naming the
  [criterion](../reference/glossary.md#criterion) and the shot. A viewer who
  cannot reach the bucket still reads the
  [verdict](../reference/glossary.md#verdict) and the link to the full
  bundle.
- Opening the bucket's base URL with no object path returns an error, not a
  file list.

## Related

- [Evidence store](../reference/glossary.md#evidence-store) in the glossary
- [Verify with Vertex (WIF)](verify-with-vertex-wif.md), which uses the same
  kind of pool
- [ADR 0008: evidence stores](../decisions/0008-evidence-stores.md)
- [Data and privacy](../explanation/data-and-privacy.md)
- [Report format: size caps](../reference/report-format.md#size-caps)
