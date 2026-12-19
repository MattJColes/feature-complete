## Why

The Phase 2 benchmark showed detections on seeded GitHub changes. It did
not measure false alarms on real team changes. GitLab teams also need to
inspect evidence without giving merge request code a posting token.

## What Changes

- Read GitLab merge requests and publish validated results on the same
  head. Keep credentials in the host. Use the existing forge ports.
- Refresh the Feature Map after merges without replacing hand-written text.
- Verify the existing visual comparison against a real change and report
  defensive findings from evidence the sandbox has already recorded.
- Record the denominator, false alarms and incomplete runs on team changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `forge-posting` adds the GitLab project and revision checks below.

## Impact

The GitLab post job needs a trusted pipeline definition, the intended
project and merge request, the expected head and the validated artifact.
Neither the API origin nor the destination may come from the artifact.
Existing GitHub installations keep their current defaults.
