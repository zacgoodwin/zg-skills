# zg-skills

Claude Code / Agent Skills, one repo, independently versioned and released.
Layout follows the [Agent Skills](https://github.com/vercel-labs/skills)
convention: each skill lives at `skills/<name>/SKILL.md`.

## Skills

| Skill | Version | What it does |
|---|---|---|
| [stack-ship](skills/stack-ship) | [![](https://img.shields.io/badge/dynamic/regex?url=https%3A%2F%2Fraw.githubusercontent.com%2Fzacgoodwin%2Fzg-skills%2Fmain%2Fskills%2Fstack-ship%2FVERSION&search=%5B0-9.%5D%2B&label=)](skills/stack-ship/CHANGELOG.md) | Ships a stax branch through a roborev gate, squash-submit, adversarial review, and version bump. |
| [z-adversarial-review](skills/z-adversarial-review) | [![](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fraw.githubusercontent.com%2Fzacgoodwin%2Fzg-skills%2Fmain%2Fskills%2Fz-adversarial-review%2Fpackage.json&query=%24.version&label=)](skills/z-adversarial-review/CHANGELOG.md) | Blinded adversarial review for any GitHub PR: one fresh reviewer, three skeptics, verdicts as files. |
| [zg-doc-integrity](skills/zg-doc-integrity) | [![](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fraw.githubusercontent.com%2Fzacgoodwin%2Fzg-skills%2Fmain%2Fskills%2Fzg-doc-integrity%2Fpackage.json&query=%24.version&label=)](skills/zg-doc-integrity/CHANGELOG.md) | Finds contradictions and language drift across many documents read as one, cites every instance, edits nothing until a human picks a resolution. |
| [zg-verify-claims](skills/zg-verify-claims) | [![](https://img.shields.io/badge/dynamic/regex?url=https%3A%2F%2Fraw.githubusercontent.com%2Fzacgoodwin%2Fzg-skills%2Fmain%2Fskills%2Fzg-verify-claims%2FVERSION&search=%5B0-9.%5D%2B&label=)](skills/zg-verify-claims/CHANGELOG.md) | Audits a repo with agents that may only emit structured evidence, then discards every finding that does not reproduce off the filesystem. |
| [kata-dispatch](skills/kata-dispatch) | [![](https://img.shields.io/badge/dynamic/regex?url=https%3A%2F%2Fraw.githubusercontent.com%2Fzacgoodwin%2Fzg-skills%2Fmain%2Fskills%2Fkata-dispatch%2FVERSION&search=%5B0-9.%5D%2B&label=)](skills/kata-dispatch/CHANGELOG.md) | Hermes skill: turns the Kata issues you approve into pull requests, each in its own Coder workspace. |
| [dev-as-ai](skills/dev-as-ai) | [![](https://img.shields.io/badge/dynamic/regex?url=https%3A%2F%2Fraw.githubusercontent.com%2Fzacgoodwin%2Fzg-skills%2Fmain%2Fskills%2Fdev-as-ai%2FVERSION&search=%5B0-9.%5D%2B&label=)](skills/dev-as-ai/CHANGELOG.md) | Switches this repo's commit identity and the `gh` CLI account to the AI dev bot. |
| [dev-as-human](skills/dev-as-human) | [![](https://img.shields.io/badge/dynamic/regex?url=https%3A%2F%2Fraw.githubusercontent.com%2Fzacgoodwin%2Fzg-skills%2Fmain%2Fskills%2Fdev-as-human%2FVERSION&search=%5B0-9.%5D%2B&label=)](skills/dev-as-human/CHANGELOG.md) | Switches them back to the human account. |
| [banned-words-check](skills/banned-words-check) | [![](https://img.shields.io/badge/dynamic/regex?url=https%3A%2F%2Fraw.githubusercontent.com%2Fzacgoodwin%2Fzg-skills%2Fmain%2Fskills%2Fbanned-words-check%2FVERSION&search=%5B0-9.%5D%2B&label=)](skills/banned-words-check/CHANGELOG.md) | Checks copy against a list of banned words and phrases, then rewrites each hit in plain words. |

`stack-ship` invokes `z-adversarial-review` as part of its pipeline, but
each skill is self-contained (own tests, own version, own CHANGELOG) and
installs independently.

`zg-doc-integrity` and `zg-verify-claims` are opposites and compose well.
The first reads documents against **each other** with no filesystem access at
all, so a reference to something you did not pass is recorded as unverifiable
rather than chased. The second checks claims against **the repo**, which is its
entire job. Use the first when a long document has drifted against itself, the
second when you want an agent's findings about a codebase to be trustworthy
without reading each one.

## Install

Install everything:

```bash
npx skills add zacgoodwin/zg-skills
```

Install one skill:

```bash
npx skills add zacgoodwin/zg-skills --skill stack-ship
npx skills add zacgoodwin/zg-skills --skill z-adversarial-review
npx skills add zacgoodwin/zg-skills --skill zg-doc-integrity
npx skills add zacgoodwin/zg-skills --skill zg-verify-claims
npx skills add zacgoodwin/zg-skills --skill dev-as-ai
npx skills add zacgoodwin/zg-skills --skill dev-as-human
npx skills add zacgoodwin/zg-skills --skill banned-words-check
```

Or clone straight into Claude Code's skills directory the way the previous
standalone repos did:

```bash
git clone --filter=blob:none --sparse https://github.com/zacgoodwin/zg-skills.git ~/.claude/skills/zg-skills
cd ~/.claude/skills/zg-skills && git sparse-checkout set skills/stack-ship skills/z-adversarial-review skills/zg-doc-integrity skills/zg-verify-claims skills/dev-as-ai skills/dev-as-human skills/banned-words-check
```

## Layout

```
skills/
  stack-ship/              SKILL.md, README.md, VERSION, CHANGELOG.md, gate.jq, check-pipeline.sh, tests/
  z-adversarial-review/    SKILL.md, README.md, package.json (version), CHANGELOG.md, bin/, lib/, tests/, evals/, docs/
  zg-doc-integrity/        SKILL.md, README.md, package.json (version), CHANGELOG.md, bin/, lib/, tests/, evals/, docs/
  zg-verify-claims/        SKILL.md, README.md, VERSION, CHANGELOG.md, bin/, tests/
  kata-dispatch/           SKILL.md, README.md, VERSION, CHANGELOG.md, tests/
  dev-as-ai/               SKILL.md, README.md, VERSION, CHANGELOG.md, tests/
  dev-as-human/            SKILL.md, README.md, VERSION, CHANGELOG.md, tests/
  banned-words-check/      SKILL.md, README.md, VERSION, CHANGELOG.md
scripts/
  bump-version.sh           bump a skill's VERSION or package.json version
  release-ci.sh             CI step: tag + release any skill not yet tagged
.github/workflows/
  ci.yml                     runs each skill's own test suite when its path changes
  release.yml                 tags + releases on push to main when a version file changes
```

## Versioning and releases

Each skill owns its version: `skills/stack-ship/VERSION` (plain text) or
`skills/z-adversarial-review/package.json`'s `version` field. There is no
repo-wide version.

To cut a release:

```bash
bash scripts/bump-version.sh stack-ship patch   # or minor / major
# edit skills/stack-ship/CHANGELOG.md: move Unreleased entries under the new version
git add skills/stack-ship
git commit -m "release(stack-ship): vX.Y.Z"
git push
```

On push to `main`, `.github/workflows/release.yml` runs
`scripts/release-ci.sh`, which tags any skill whose current version has no
matching `<skill>@v<version>` tag yet and creates a GitHub release for it.
Idempotent — safe to push docs-only commits, nothing re-releases unless a
version file actually changed to a value that isn't tagged.

## History

Both skills were previously standalone repos, now archived:
[stack-ship](https://github.com/zacgoodwin/stack-ship),
[z-adversarial-review](https://github.com/zacgoodwin/z-adversarial-review).
Their full commit history was merged in via `git subtree` under
`skills/<name>/` — `git log skills/stack-ship` and
`git log skills/z-adversarial-review` still work.
