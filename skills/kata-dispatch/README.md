# kata-dispatch

Hermes skill that turns ready [Kata](https://github.com/kenn-io/kata) issues
into pull requests. Each issue gets its own Coder workspace from the `agent`
template, which runs Claude Code on that issue and opens one PR. Hermes claims
the issue, checks the PR and CI itself, then closes the issue with the PR link.
It never merges.

This one is for a Hermes profile, not for Claude Code: the frontmatter uses
Hermes fields, and the steps call `kata` and `coder-cli` in the Hermes
container.

## Install

Copy both files into the Hermes profile that runs dispatch:

| File | Goes to |
|---|---|
| `SKILL.md` | `<profile>/skills/software-development/kata-dispatch/SKILL.md` |
| `scripts/kata-monitor.sh` | `<profile>/scripts/kata-monitor.sh` |

Set `CODER_URL`, `CODER_SESSION_TOKEN`, `KATA_SERVER` and `KATA_HERMES_TOKEN`
for the profile. Then schedule it:

```bash
hermes -p <profile> cron create '*/10 * * * *' \
  'Run the kata-dispatch skill once. The monitor output shows what changed since the last run.' \
  --name kata-dispatch --skill kata-dispatch --monitor-script kata-monitor.sh
```

## Add a repo

Add it in two places, or it won't be picked up: the project table in
`SKILL.md`, and `PROJECTS=` in `scripts/kata-monitor.sh`. The gate test fails
when the two lists differ.

## Known gaps

- It closes the issue when the PR is open and green, not when it merges. A
  blocked issue can start before `main` has the code it needs.
- It takes issues that have no `harness:*` label, which includes parent specs.
- The monitor prints `none` when Kata returns an error, so a bad token looks
  like an empty queue.

## Files

- `SKILL.md`: the skill.
- `scripts/kata-monitor.sh`: the state snapshot for the scheduled job.
- `tests/gate.sh`: gate test.
- `VERSION` / `CHANGELOG.md`: this skill's own version. Keep `VERSION` and the
  `version:` line in `SKILL.md` the same.

## Test

```bash
bash tests/gate.sh
```
