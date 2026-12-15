# Changelog

All notable changes to the `kata-dispatch` skill are documented here.
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/);
versioning follows [SemVer](https://semver.org/).

## [Unreleased]

## [0.8.0] - 2026-12-14

Combines 0.7.0 with the on-demand version that was installed in Hermes the same
day. 0.7.0 was built from 0.6.0 and would have brought scheduled starts back.
Skip it.

### Changed

- Nothing starts without approval. A run follows up on work in progress, lists
  the ready issues labelled `harness:claude`, and stops. Naming the issues
  approves them.
- The list leaves out issues that already have a workspace, because a claim can
  expire between runs.
- Naming an issue without the label gets a question first.

### Fixed

- Retry pointed at the wrong steps and would have claimed the issue again.

### Removed

- `scripts/kata-monitor.sh`. Nothing calls it without a schedule.

## [0.7.0] - 2026-12-14

### Changed

- An issue closes when its PR merges, not when the PR is open and green. A
  blocked issue now starts only once `main` has the code it needs. While a PR
  waits, Hermes holds the issue with a permanent assignment, so the claim
  cannot expire and dispatch it twice, and the workspace stays up.
- Only issues labelled `harness:claude` are taken. Unlabelled ones, parent specs
  included, are left alone. The label is part of the `kata next` query.
- Failure comments start with `Failed:` and those workspaces are left stopped,
  so a later run no longer restarts them.
- `MAX_WORKSPACES` caps all `kata-*` workspaces at 6.

### Fixed

- The PR and CI check ran in the home directory instead of `~/repo`. `coder-cli`
  joins its arguments with spaces, which dropped the quotes around the `cd`.
- The monitor could report only the first running workspace: `coder-cli ssh`
  read the rest of the list as its own input.
- The monitor prints each PR's state, so a merge wakes the agent.

## [0.6.0] - 2026-12-14

First version kept in this repo. It is the copy installed in Hermes on
2026-12-14, with the two server URLs replaced by placeholders.

- Each ready Kata issue gets one Coder `agent` workspace, which opens one PR.
- A workspace is deleted only after `kata close` succeeds.
- `scripts/kata-monitor.sh` prints the queue and workspace state, so a
  scheduled Hermes job wakes the agent only when something changed.
