# Examples

Every file here is checked in CI by
[`scripts/validate_examples.py`](../scripts/validate_examples.py) against the
schemas in [`schemas/`](../schemas/). Change a schema and an example together.

| Path | What it shows |
|---|---|
| `manifests/` | `.feature-complete.yml` for Next.js with Postgres, FastAPI with Postgres and Redis, and Rails, using only keys that work today |
| `manifests/full-schema.reference.yml` | Every key the schema accepts, planned ones included. A reference, not a file to copy |
| `feature-map.md` | A Feature Map in pstack's entry format, for a stand-in invoices app called Ledgerly. `fcx map lint` passes on it |
| `github/verify.yml`, `github/post.yml` | The two GitHub workflows: verify with no write token, post from `workflow_run`. Planned: the action they use and the CI commands behind it are not built yet |
| `gitlab/.gitlab-ci.yml` | The GitLab merge request pipeline, verify and post stages. Planned, like the GitHub workflows |
| `contract/` | A `run-request.json` and an excerpt of the NDJSON event stream |
| `report/` | A complete sample run: `report.md`, `report.json` (the run result), `report.html` and `evidence/` |

The sample report is a static mock. Its evidence was recorded by driving a
stand-in page with Playwright, then written through `fc-runner`'s own
evidence writer, tools, sweep and test audit code. So the file names, kinds
and fields are the ones a real run writes, and the photos, videos, trace and
HAR are real files. The app, the pull request, the test output and the
model's words are made up. The validator re-derives every criterion status
and the verdict from the evidence with verdict rules v2, so the mock cannot
drift from the rules.

The sample has no security section: `fc-runner` does not run the security
probe yet.

Open `report/report.html` straight from disk. It loads nothing from the
network.
