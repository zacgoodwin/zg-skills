# Changelog

All notable changes to the `kata-dispatch` skill are documented here.
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/);
versioning follows [SemVer](https://semver.org/).

## [Unreleased]

## [0.6.0] - 2026-12-14

First version kept in this repo. It is the copy installed in Hermes on
2026-12-14, with the two server URLs replaced by placeholders.

- Each ready Kata issue gets one Coder `agent` workspace, which opens one PR.
- A workspace is deleted only after `kata close` succeeds.
- `scripts/kata-monitor.sh` prints the queue and workspace state, so a
  scheduled Hermes job wakes the agent only when something changed.
