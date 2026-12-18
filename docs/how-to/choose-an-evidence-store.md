---
description: Choose who can see screenshots and previews in a pull request and how long their links work.
---

# Choose an Evidence Store

Use the [evidence store](../reference/glossary.md#evidence-store) in the
base manifest to decide who can open a link. The default keeps all files
in the GitHub Actions artifact. Every summary links to the checked report.

## Keep Evidence in the Artifact

Use this for a private repository. Readers sign in to GitHub and need
read access. There are no inline images. The example workflow keeps
the report for 14 days.

```yaml
evidence:
  store:
    kind: artifact
```

## Publish Images on a Public Branch

Choose this only for a public repository with seeded data. Give the
post job `contents: write`. Keep the verify job read-only.

```yaml
evidence:
  store:
    kind: branch
    ttl_days: 30
```

The post job adds a folder to the separate `fc-evidence` branch. It
removes expired folders in the same commit. Git history can still hold
old files. A private repository cannot use this store.

A summary can show photos and previews up to 10 MB each. Larger files
get a note. If images fail to load, the table and alt text still
describe what happened. See [data and privacy](../explanation/data-and-privacy.md).

## Use S3 or R2

Use a dedicated bucket. Allow public reads of individual objects under
the prefix and deny anonymous listing. Set an expiry rule on that prefix.
Anyone with a link can see the image. Use seeded data only.

```yaml
evidence:
  store:
    kind: s3
    bucket: example-test-images
    prefix: fc
    region: ap-southeast-2
    public_base_url: https://images.example.org
    ttl_days: 30
```

The post job generates a fresh 256-bit random path before each batch.
The file name is the hash of the image. The links carry no signatures.
On a private repository, add `private_repo_ack: capability_urls` only if
you accept public access by link. Otherwise the files stay in the artifact.

For AWS, set `AWS_ROLE_ARN`, grant the post job `id-token: write` and
restrict the role's trust to your repository and default branch. The host
uses an Actions token for `sts.amazonaws.com`. The AWS credential chain
also accepts `AWS_WEB_IDENTITY_TOKEN_FILE`.

For R2, use `kind: r2` and set `endpoint` to your account's HTTPS
S3 endpoint under `r2.cloudflarestorage.com`. Use your public domain
for `public_base_url`. Give only the post job `R2_ACCESS_KEY_ID` and
`R2_SECRET_ACCESS_KEY` from an R2 API token.

[Check the expiry rule](check-your-setup-with-fcx-doctor.md) before
sharing images.
