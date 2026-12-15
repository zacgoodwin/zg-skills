#!/usr/bin/env bash
# Gate test for the kata-dispatch skill package. Deterministic, offline, <2s.
#   bash tests/gate.sh
# Checks what breaks dispatch without an error: a version that differs between
# files, a lost approval rule, a query without the label, and a step reference
# that no longer points at the right step.
set -u
cd "$(dirname "$0")/.." || exit 1
fail=0
ok()  { printf 'OK    %s\n' "$1"; }
bad() { printf 'FAIL  %s\n' "$1"; fail=1; }
is()  { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (expected '$3', got '$2')"; fi; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sed 's/\r$//' SKILL.md >"$tmp/skill.md"

is "frontmatter opens the file" "$(head -1 "$tmp/skill.md")" "---"
is "skill name" "$(sed -n 's/^name: //p' "$tmp/skill.md" | head -1)" "kata-dispatch"
is "VERSION matches SKILL.md" "$(tr -d '[:space:]' <VERSION)" \
  "$(sed -n 's/^version: //p' "$tmp/skill.md" | head -1)"

table=$(awk -F'|' '/^\| Kata project/{t=1;next} t&&/^\|---/{next} t&&!/^\|/{exit} t{gsub(/ /,"",$2);print $2}' "$tmp/skill.md" | sort | xargs)
if [ -n "$table" ]; then ok "project table read"; else bad "project table is empty or was renamed"; fi

# coder-cli joins its arguments with spaces (cli/ssh.go), so a command that needs
# inner quotes must be one argument or it runs in the wrong directory.
if grep -qE "ssh [^ ]+ -- bash -lc" "$tmp/skill.md"; then
  bad "remote bash -lc command is not one quoted argument"
else ok "remote commands keep their quotes"; fi
if grep -oE 'kata (next|ready) [^`]*' "$tmp/skill.md" | grep -qv -- '--label harness:claude'; then
  bad "a kata query in SKILL.md does not filter on harness:claude"
else ok "every kata query filters on harness:claude"; fi

# Zac approves every start. These two lines are what hold that.
for line in "never start an issue he has not approved" "it never runs on a schedule"; do
  if grep -qF "$line" "$tmp/skill.md"; then ok "says: $line"; else bad "missing: $line"; fi
done

# Retry reuses part B from the parameter file on. If the steps are renumbered,
# the reference must follow, or a retry claims the issue again.
from=$(sed -n 's/.*do steps \([0-9]*\) to \([0-9]*\) of part B.*/\1/p' "$tmp/skill.md")
to=$(sed -n 's/.*do steps \([0-9]*\) to \([0-9]*\) of part B.*/\2/p' "$tmp/skill.md")
partb=$(awk '/^### B\./{b=1} /^## Retry/{b=0} b' "$tmp/skill.md")
case "$(grep "^$from\. " <<<"$partb")" in *"parameter file"*) ok "retry starts at the parameter file" ;; *) bad "retry starts at the wrong step ($from)" ;; esac
case "$(grep "^$to\. " <<<"$partb")" in *"Started Coder workspace"*) ok "retry ends at the start comment" ;; *) bad "retry ends at the wrong step ($to)" ;; esac

exit $fail
