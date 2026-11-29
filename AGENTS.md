# dirt agent instructions

## GitHub software project tracking

For software repositories master controls on GitHub, the agent leading the work owns tracking as part of the task. At first use, inspect existing conventions, then include this standard in the repository's AGENTS.md through its usual review path and point other agent entry files to it. Apply it to active work as you go. Delegate changes to the session already owning a project.

Keep planned work in issues, link implementation PRs, and record real prerequisites with GitHub's native blocked-by relationship. Use closing references only when merging the PR actually completes the issue.

For a planned release, reuse or create its version milestone and assign the scoped issues and release PR. Keep unrelated backlog outside it. Link the verified tag and milestone in both directions, account for unfinished scope explicitly, then close the milestone.

Use the linked GitHub Project for progress. Add active issues and PRs at intake, advance their status at handoff and completion, and reconcile missing or stale entries during release review. Prefer native automation where available. Maintain membership through the API when auto-add is unavailable. Use a Roadmap view for dated work and milestones. Record dates only when supported by an actual plan.

At release closeout publish one machine-readable verification receipt from the verification step, linked from the release PR or tracking issue, with tag, full commit SHA, signature and asset-check results where applicable. Any release observer must consume that same receipt. Never attest verification that was not performed.

Update routine tracking directly under existing authority. Escalate only a real scope, authorization or product decision the agents cannot resolve. New work should carry its own tracking; avoid blanket historical backfills.

## Build, test and release

Run builds, the full race-enabled test suite, and releases through GitHub Actions on GitHub-hosted runners as defined in `.github/workflows/ci.yml`. This repository is public. Never use self-hosted runners, including ARC runners. Limit local verification to quick checks such as `go vet` and targeted `go test -run` invocations.
