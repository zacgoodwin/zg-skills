---
name: kata-dispatch
description: Turn ready Kata issues into pull requests by starting one Coder `agent` workspace per issue, then close each issue when its PR merges. Use for the scheduled dispatch run and whenever Zac asks to dispatch, check or retry Kata work.
version: 0.7.0
platforms: [linux]
metadata:
  hermes:
    tags: [Kata, Coder, dispatch, pull requests]
prerequisites:
  env_vars: [CODER_SESSION_TOKEN, CODER_URL, KATA_HERMES_TOKEN, KATA_SERVER]
  commands: [kata, coder-cli, python3]
required_environment_variables:
  - name: CODER_SESSION_TOKEN
    prompt: Coder API token for the hermes Coder user
    help: "Bitwarden Secrets Manager, Hermes project"
  - name: CODER_URL
    prompt: Coder URL (https://coder.example.com)
  - name: KATA_HERMES_TOKEN
    prompt: Kata token for the hermes actor
    help: "Bitwarden Secrets Manager, Hermes project"
  - name: KATA_SERVER
    prompt: Kata server URL (https://kata.example.com)
---

# Kata dispatch

Kata on Demeter is the only task list. Each ready issue becomes one Coder workspace from the `agent` template, which runs Claude Code on that one task, opens one PR and fixes failing CI on its own. You claim the issue before the workspace starts and close it when the PR merges.

## Settings

- MAX_RUNNING: 2 agent workspaces at once (Claude Code limit). Zac may lower it to 1.
- MAX_WORKSPACES: 6 `kata-*` workspaces in total, counting the ones that only wait for a merge.
- CLAIM_TTL: 6h
- Projects that dispatch is turned on for. Skip any Kata project not listed here.

| Kata project | GitHub repo | Check command |
|---|---|---|
| hermes-dispatch-test | tordek-ai/hermes-dispatch-test | (blank: the agent runs what CI runs) |

## Rules

- Run kata as `KATA_AUTH_TOKEN="$KATA_HERMES_TOKEN" kata --project <project> ...`. Add `--json` when you need to read the result.
- Only delete workspaces whose names start with `kata-`. Never delete any other workspace.
- The Coder CLI is `coder-cli`. Never run `coder`: in this container that name starts the Hermes coder profile.
- Never print, log or post a token.
- Only take issues labelled `harness:claude`. That label is Zac's approval to build unattended. An issue without it may be a parent spec or unfinished, so leave it alone. Leave `harness:codex`, `harness:agy` and `harness:local` alone until Zac turns them on.
- Workspace name: `kata-` plus the issue ref, lowercase, every character outside a-z and 0-9 replaced with `-`, at most 32 characters. The name is how you find the issue's workspace later.
- Put `kata <ref>` at the end of the task's first line. That line becomes the PR title.

## Each run

Do part A first, then part B. Your reply is the #coder status line: when Zac asks in #coder it is posted there, and a scheduled run delivers it there. Do not look for a Discord tool. List only what changed in this run.

### A. Follow up on work already started

1. `coder-cli list --output json` and keep workspaces whose name starts with `kata-` and whose template is `agent`. The agent works on branch `agent/<workspace>` in `~/repo`. Read each one's issue with `kata show <ref>`. Skip a workspace when your last comment on its issue starts with `Failed:`, because it is kept for Zac. Coder stops idle workspaces after 8 hours: if any other one is stopped, run `coder-cli start <workspace> --yes` before steps 2 and 3. Starting does not rerun the agent; it only lets you read its log and repo. Your own container has no `gh`, so always check GitHub from inside the workspace.
2. Read the end of the agent's log: `coder-cli ssh <workspace> -- tail -n 20 /home/coder/agent/run.log`. Always use the absolute path: a `~` would be expanded in your own container, not in the workspace. The last status line tells you where it is: `DONE:` means finished with a PR, `FAILED:` or `STOPPED:` means it gave up, anything else means still working.
3. Check the PR and CI yourself before deciding, because the agent's own CI check can be wrong. Run it in a login shell so `gh` is found, and pass the whole remote command as one quoted argument, because `coder-cli` joins its arguments with spaces and drops the inner quotes:
   `coder-cli ssh <workspace> -- "bash -lc 'cd ~/repo && gh pr list --head agent/<workspace> --state all --json number,url,state,mergeCommit && git rev-parse HEAD && gh run list --branch agent/<workspace> --json headSha,status,conclusion'"`
   CI is green when every run for the latest commit (`headSha` equal to `git rev-parse HEAD`) has status `completed` and conclusion `success`, `skipped` or `neutral`, or when the repo has no runs at all. Never use `gh pr checks` or `statusCheckRollup`: the GitHub token cannot read them and they always error.
4. Then:
   - PR merged: `kata close <ref> --done --pr <url> --comment "PR <url> merged into main as <short merge sha>. Built by the Coder agent in workspace <workspace>."` (Kata rejects very short comments). Closing is what lets the next blocked issue start, so it waits for `main` to have the code. Only after the close succeeds, report "<ref> merged: <url>" and run `coder-cli delete <workspace> --yes` (the work is in `main`). If the close fails, keep the workspace and report the error.
   - PR open and CI green, and you have no `Ready:` comment on the issue yet: `kata assign <ref> hermes --comment "Ready: PR <url> is open and every CI run on head commit <short sha> passed. Waiting for the merge."` and report "<ref> ready: <url>". Do this even if the log says `STOPPED`. The assign makes your 6-hour claim permanent, so the issue is not dispatched a second time while the PR waits. Keep the issue open and the workspace up: it is how you see the merge.
   - PR open and green, and the `Ready:` comment is there: it is waiting for the merge. Do nothing.
   - PR closed without merging: `kata comment <ref> --body "Failed: PR <url> was closed without merging. Workspace <workspace> is kept."`, report the same, then `coder-cli stop <workspace> --yes`. Leave the issue open.
   - No PR, a `FAILED:` line, or CI with a failed run after a `STOPPED:` line: `kata comment <ref> --body "Failed: <what happened, the last status line, the workspace name and the PR link if any>"`, report the same, then `coder-cli stop <workspace> --yes`. Keep the stopped workspace so Zac can look at it. Leave the claim to expire; do not retry on your own.
   - Otherwise it is still working. Do nothing.

### B. Start new work

1. Count the `kata-*` workspaces from the `agent` template whose agent is still working. One that only waits for its PR to merge does not count. Stop here if the count is MAX_RUNNING or more, or if there are MAX_WORKSPACES or more in total. In the second case, report which PRs are waiting.
2. For each project in the table, `kata next --unowned --label harness:claude --json`. The label goes in the query: `next` returns one issue, so an unlabelled one at the front would otherwise hide the rest.
3. Claim it: `kata claim <ref> --if-unowned --ttl 6h --comment "Dispatching this issue to a Coder agent workspace from the agent template."`. If the claim fails, someone else has it: move on.
4. Write a parameter file, for example `/tmp/kata-<ref>.yaml`:

   ```yaml
   repo: <owner/name from the table>
   task: |
     <issue title> kata <ref>

     <issue body>

     Done means: one PR against main with this change and passing checks.
   ```

   Add `check_command: <value>` only when the table has one.
5. `coder-cli create <workspace> --template agent --rich-parameter-file /tmp/kata-<ref>.yaml --use-parameter-defaults --yes`, then delete the parameter file.
6. `kata comment <ref> --body "Started Coder workspace <workspace> on the agent template for this issue."` and report "<ref> started in <workspace>".
7. Start at most MAX_RUNNING minus the count from step 1 in one run.

## Retry

Only when Zac asks for a retry of an issue you hold: `coder-cli delete <workspace> --yes` for the old workspace, then do steps 4 to 6 of part B for that issue with the same workspace name. It is already claimed by you, so skip the claim. Never use `coder-cli update` or `coder-cli start` for a retry: the task only runs when a workspace is created.

## When unsure

If an issue is unclear, a command fails in a way not covered here, or a repo is missing from the table, comment on the Kata issue and ask Zac in your reply instead of guessing.
