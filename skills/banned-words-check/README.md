# banned-words-check

Agent skill that checks copy against Zac's banned words and phrases and
rewrites every hit in plain words. It covers emails, posts, bios, marketing,
docs, slide text and fiction. It skips code, identifiers, logs and quoted text.

The agent reads the list before writing, checks the result, and repeats until
nothing is left. Swapping one banned word for another still counts as a hit.

The list is one person's taste. To use your own, edit the sections in
`SKILL.md`.

## Install

```bash
npx skills add zacgoodwin/zg-skills --skill banned-words-check
```

Lives at [skills/banned-words-check](.) in the
[zg-skills](https://github.com/zacgoodwin/zg-skills) monorepo, versioned and
released on its own.

## Files

- `SKILL.md`: the steps, the exceptions and the full list.
- `VERSION` / `CHANGELOG.md`: this skill's own release version. See
  [../../scripts/bump-version.sh](../../scripts/bump-version.sh).

There is no test suite. The skill is instructions only, with no code to run.
