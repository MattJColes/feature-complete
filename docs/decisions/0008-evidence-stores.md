---
description: How photos, videos and the report reach a pull request on each code host, how long links live, who can open them, and what shows when they cannot.
---

# 0008: Evidence Stores

- **Status:** accepted
- **Date:** 2026-12-14

## Context

Inline photos and video previews need a URL the code host will render. Hosts
differ:

- **GitHub** has no supported API for comment attachments. The REST "create
  an issue comment" call takes only a `body`, and the GraphQL schema has no
  upload mutation. The `gh` CLI gained `--attach` in v2.99.0 (2026-09-01) for
  PNG, JPEG, GIF, WebP, SVG, MP4, MOV and WebM, limited to 10 MB for images
  and 10 MB (free) or 100 MB (paid) for video. It needs push access, and
  whether it accepts a `GITHUB_TOKEN` or App token is not documented.
- **GitLab** has `POST /projects/:id/uploads`, which returns a `markdown`
  field. MR notes render `.mp4`, `.m4v`, `.mov`, `.webm` and `.ogv` as an
  inline player. In private projects only members can open uploads. The
  default size limit is 100 MB (`max_attachment_size`).
- **Gitea** and **Azure DevOps** are out of scope for inline media in v1.

## Decision

Two ports on the host side:

- `SupportsEvidenceUpload` on a gateway, for [forge](../reference/glossary.md#forge)-native storage. GitLab
  implements it with project uploads.
- `EvidenceStore`, for everything else, with adapters below.

Every adapter takes a validated evidence file and returns a `MediaURL` with
`url`, `expires_at` (or none) and `access` (`public`, `capability`,
`members`).

| Store | For | Auth | `access` | Link lifetime |
|---|---|---|---|---|
| GitLab uploads | GitLab, default | project or group access token | `members` on private projects | until the MR is deleted |
| `fc-evidence` branch | public GitHub repos | `GITHUB_TOKEN` with `contents: write` in the post job | `public` | retention prune (below) |
| S3 | any | keyless, AWS web identity | `capability` | object TTL |
| R2 | any | R2 API token in the post job (no OIDC federation confirmed) | `capability` | object TTL |
| GCS | any | keyless, WIF | `capability` | object TTL |
| Azure Blob | any | keyless, Entra workload identity | `capability` | object TTL |
| artifact only | private GitHub repos, default | none | `members` | artifact retention |

**`capability` access.** The object is public but its path holds a random
256-bit token: `<prefix>/<token>/<sha256>.<ext>`. Anyone with the link can
open it. Signed URLs are not used, because keyless credentials last about an
hour, and a signed link cannot outlive the credential that signed it.

**Private GitHub repos.** The default is artifact only: no inline media,
links to the workflow artifact, which needs a signed-in user with read
access. A bucket store on a private repo needs
`evidence.store.private_repo_ack: capability_urls` in the manifest, so the
maintainer accepts that a leaked link exposes seeded test screens. Seeded
data only ever appears on screen, never customer data
([data and privacy](../explanation/data-and-privacy.md)).

**The `fc-evidence` branch** is an orphan branch with one folder per run.
It is refused on private repos, because a raw file URL there needs a token.
The post job prunes folders older than the retention TTL in the same push.

**What renders when a viewer cannot reach the store.** Every image carries alt
text that names the [criterion](../reference/glossary.md#criterion) and the shot ("Criterion 2, after submit,
desktop"). Every comment ends with a text link to the full bundle (the
workflow or job artifact). The summary table is plain text, so the [verdict](../reference/glossary.md#verdict)
reads correctly with no media at all.

**Size caps** (defaults to tune, not measured):

| Item | Cap |
|---|---|
| MP4 per criterion | 50 MB |
| GIF or WebP preview | 5 MB (product spec) |
| PNG | 5 MB |
| `trace.zip` | 50 MB |
| HAR | 25 MB |
| one log file | 5 MB, trimmed to the run window |
| whole bundle | 500 MB |
| inline media in one GitHub comment | 10 MB per file (the host's image limit) |

An item over its cap is kept in the bundle when the bundle cap allows, and
left out of the comment with a note. The run never fails because of a cap.

**Retention.** Object stores: 30 days by default (`evidence.store.ttl_days`),
set as a bucket lifecycle rule that `fcx doctor` checks. Workflow artifacts: 14
days by default (`retention-days`), within the host's limits (GitHub allows 1
to 90 days on public repos and 1 to 400 on private ones).

**Hygiene.** HAR files, logs, transcripts and response bodies pass through the
[redaction](../reference/glossary.md#redaction) port before they leave `fc-runner`
([0002](0002-reuse-lgtmaybe-by-porting.md)). The post job runs redaction
again before upload. Both binaries share one fixture test.

## Consequences

- For 1.0, private GitHub repos keep media in the workflow artifact.
  Task 40.2 is deferred. Before changing the default, test `gh --attach`
  with an App installation token and check access with and without permission.
- Capability links are a deliberate trade, stated in the docs and gated by an
  explicit setting.

## Sources

- GitHub REST, issue comments: <https://docs.github.com/en/rest/issues/comments>
- GitHub GraphQL public schema: <https://docs.github.com/public/fpt/schema.docs.graphql>
- GitHub CLI attachments: <https://docs.github.com/en/github-cli/github-cli/attaching-files-with-github-cli>
- GitHub attachment limits: <https://docs.github.com/en/get-started/writing-on-github/working-with-advanced-formatting/attaching-files>
- GitHub artifact retention: <https://docs.github.com/en/organizations/managing-organization-settings/configuring-the-retention-period-for-github-actions-artifacts-and-logs-in-your-organization>
- `actions/upload-artifact` and `actions/download-artifact` READMEs.
- GitLab project uploads: <https://docs.gitlab.com/api/project_markdown_uploads/>
- GitLab Markdown video and audio: <https://docs.gitlab.com/user/markdown/#videos>
- GitLab upload visibility: <https://docs.gitlab.com/security/user_file_uploads/>
- GitLab attachment size: <https://docs.gitlab.com/administration/settings/account_and_limit_settings/>
- All read 2026-12-14.
