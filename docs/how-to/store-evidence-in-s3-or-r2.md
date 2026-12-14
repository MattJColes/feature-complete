---
description: Host a run's photos and videos in an S3 or R2 bucket behind capability URLs, so they show inline on the pull request.
---

# Store Evidence in S3 or R2

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** you want photos and video previews to show inline in the posted
comment, from a bucket you own. At the end, the post job uploads each
evidence file to S3 or Cloudflare R2, and the comment links to it by a
[capability URL](../reference/glossary.md#capability-url).

## Before You Start

- A working verify and post job. See
  [Use as a GitHub Action](use-as-github-action.md).
- An S3 bucket, or an R2 bucket with a custom domain, that you pay for in your
  own account.
- A clear answer to "who may open these links?" (step 1).

## Steps

1. **Understand who can open the evidence.** Each object is public, but its
   path holds a random 256-bit token: `<prefix>/<token>/<sha256>.<ext>`.
   Anyone with the link can open it; nobody can find it without the link.
   Signed URLs are not used, because keyless credentials last about an hour
   and a signed link cannot outlive them
   ([ADR 0008](../decisions/0008-evidence-stores.md)). The screens show
   seeded test data only, never customer data.
2. **Lock the bucket down to reads by key.** Allow anonymous `GetObject`
   under the prefix and deny listing. Serve it through a CDN or an R2 custom
   domain, which becomes `public_base_url`. TODO(phase-2): add a tested
   bucket policy for each store.
3. **Add an expiry rule.** Add a lifecycle rule that deletes objects under the
   prefix after `ttl_days` (30 by default, a default to tune). `fc doctor`
   checks the rule and prints the command to add it. TODO(phase-2): show
   that check's output.
4. **Give the post job, and only the post job, write access.** The verify job
   never holds store credentials.
    - **S3:** keyless, through AWS web identity. Create an
      [IAM](../reference/glossary.md#iam) role that the post workflow can
      assume with its [OIDC](../reference/glossary.md#oidc) token, allowed to
      `PutObject` under the prefix only. TODO(phase-2): name the post job's
      inputs and its `id-token` permission.
    - **R2:** no OIDC federation for R2 was confirmed. The default
      ([open question 12](../decisions/open-questions.md)) is an R2 API token,
      scoped to the bucket, held by the post job only.
5. **Add the store to the manifest.** This sketch comes from
   `examples/manifests/fastapi-postgres-redis.feature-complete.yml`:

    ```yaml
    evidence:
      store:
        kind: s3            # or r2
        bucket: acme-fc-evidence
        region: ap-southeast-2
        prefix: fc
        public_base_url: https://evidence.example.com
        ttl_days: 30
        private_repo_ack: capability_urls
    ```

    For R2, also set `endpoint` to your account's S3-compatible endpoint.

6. **On a private repo, acknowledge the trade.** Private GitHub repos default
   to artifact only. A bucket store there needs
   `private_repo_ack: capability_urls`. Without it the post job uploads
   nothing, falls back to the artifact and warns. With it, anyone a link is
   forwarded to can open that run's evidence.

## Check It Worked

- The posted comment shows photos and the GIF preview inline.
- Each image has alt text naming the
  [criterion](../reference/glossary.md#criterion) and the shot, and the
  comment ends with a link to the full bundle. A viewer who cannot reach the
  bucket still reads the [verdict](../reference/glossary.md#verdict).
- Listing the bucket's public URL returns an error, not a file list.

## Related

- [Evidence store](../reference/glossary.md#evidence-store) in the glossary
- [ADR 0008: evidence stores](../decisions/0008-evidence-stores.md)
- [Data and privacy](../explanation/data-and-privacy.md)
- [Report format: size caps](../reference/report-format.md#size-caps)
- [Store evidence on a branch](store-evidence-on-a-branch.md)
