# kata-dispatch

Hermes skill that turns ready [Kata](https://github.com/kenn-io/kata) issues
into pull requests. Each issue gets its own Coder workspace from the `agent`
template, which runs Claude Code on that issue and opens one PR. Hermes claims
the issue, checks the PR and CI itself, and closes the issue when the PR merges.
It never merges a PR.

It runs only when asked, never on a schedule. "Run kata-dispatch" follows up on
work in progress, lists the ready issues labelled `harness:claude`, and starts
nothing. "Dispatch ab12 and cd34" starts those.

This one is for a Hermes profile, not for Claude Code: the frontmatter uses
Hermes fields, and the steps call `kata` and `coder-cli` in the Hermes
container.

## Install

Merging here does not update Hermes. Copy `SKILL.md` to
`<profile>/skills/software-development/kata-dispatch/SKILL.md` in the Hermes
profile that runs dispatch. Set `CODER_URL`, `CODER_SESSION_TOKEN`,
`KATA_SERVER` and `KATA_HERMES_TOKEN` for that profile.

To dispatch another repo, add it to the project table in `SKILL.md`.

## Known gaps

- A workspace stays up until its PR merges, because that is the only place with
  a GitHub login. `MAX_WORKSPACES` in `SKILL.md` caps how many can pile up.
- A merged PR closes its issue on the next run, not at the moment it merges.

## Files

- `SKILL.md`: the skill.
- `tests/gate.sh`: gate test.
- `VERSION` / `CHANGELOG.md`: this skill's own version. Keep `VERSION` and the
  `version:` line in `SKILL.md` the same.

## Test

```bash
bash tests/gate.sh
```
