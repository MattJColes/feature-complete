# Phase 3 tasks

One pull request per task. Start each implementation with a failing test.
Keep untrusted app code in the runner sandbox and all forge tokens in fcx.

## GitLab

- [x] 48. Read merge request context through the GitLab API. Check nested projects, forks, pagination, changed revisions and incomplete diffs with a fixture server.
- [ ] 49. Create and update a bot-owned summary note. Post the commit status and check duplicate runs and stale heads.
- [ ] 50. Upload validated media through the project API and render inline previews. Refuse foreign URLs and test the artifact fallback.
- [ ] 51. Wire GitLab CI verification and trusted posting. Test a merge request from checkout through report delivery, including an artifact for a different project. Document the pipeline.

## Feature Map

- [x] 52. Merge new route groups from a crawl into the existing map. Preserve manual text byte for byte and prove a second refresh is a no-op.
- [ ] 53. Run the read-only crawl from `fcx map refresh` on the default branch. Test unchanged maps, new routes and a non-default branch.
- [ ] 54. Open or update one refresh pull request in CI. Never write to the default branch.

## Runtime evidence

- [x] 55. Exercise the existing base and head comparison end to end. Check an explained change, an unexplained change and a missing base photo.
- [x] 56. Check passive response evidence on changed routes. Test redaction, scope and clean controls. Track remaining security probe coverage explicitly.

## Team gate

- [ ] 57. Register the team sample and acceptance threshold before scoring. Record each head, outcome, evidence and adjudication. Report incomplete runs separately. Count wrong failures against correct changes and record the denominator.
