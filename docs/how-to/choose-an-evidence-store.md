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
