# Examples

Every file here is checked in CI by
[`scripts/validate_examples.py`](../scripts/validate_examples.py) against the
schemas in [`schemas/`](../schemas/). Change a schema and an example together.

| Path | What it shows |
|---|---|
| `manifests/` | `.feature-complete.yml` for Next.js with Postgres, FastAPI with Postgres and Redis, and Rails |
| `feature-map.md` | A Feature Map in pstack's entry format, for a stand-in invoices app called Ledgerly |
| `github/verify.yml`, `github/post.yml` | The two GitHub workflows: verify with no write token, post from `workflow_run` |
| `gitlab/.gitlab-ci.yml` | The GitLab merge request pipeline, verify and post stages |
| `contract/` | A `run-request.json` and an excerpt of the NDJSON event stream |
| `report/` | A complete sample run: `report.md`, `report.json` (the run result), `report.html` and `evidence/` |

The sample report is a static mock. Its evidence was recorded by driving a
stand-in page with Playwright, so the photos, videos, trace and HAR are real
files, but the app, the pull request and the model's words are made up. The
validator re-derives every criterion status and the verdict from the evidence
with verdict rules v1, so the mock cannot drift from the rules.

Open `report/report.html` straight from disk. It loads nothing from the
network.
