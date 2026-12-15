#!/usr/bin/env bash
# Gate test for the kata-dispatch skill package. Deterministic, offline, <2s.
#   bash tests/gate.sh
# Checks what breaks dispatch without an error: a version that differs between
# files, a repo added to only one of the two project lists, and a monitor that
# stops printing a stable snapshot.
set -u
cd "$(dirname "$0")/.." || exit 1
fail=0
ok()  { printf 'OK    %s\n' "$1"; }
bad() { printf 'FAIL  %s\n' "$1"; fail=1; }
is()  { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (expected '$3', got '$2')"; fi; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sed 's/\r$//' SKILL.md >"$tmp/skill.md"
sed 's/\r$//' scripts/kata-monitor.sh >"$tmp/monitor.sh"

is "frontmatter opens the file" "$(head -1 "$tmp/skill.md")" "---"
is "skill name" "$(sed -n 's/^name: //p' "$tmp/skill.md" | head -1)" "kata-dispatch"
is "VERSION matches SKILL.md" "$(tr -d '[:space:]' <VERSION)" \
  "$(sed -n 's/^version: //p' "$tmp/skill.md" | head -1)"

table=$(awk -F'|' '/^\| Kata project/{t=1;next} t&&/^\|---/{next} t&&!/^\|/{exit} t{gsub(/ /,"",$2);print $2}' "$tmp/skill.md" | sort | xargs)
script=$(sed -n 's/^PROJECTS="\([^"]*\)".*/\1/p' "$tmp/monitor.sh" | tr ' ' '\n' | sort | xargs)
if [ -n "$table" ]; then ok "project table read"; else bad "project table is empty or was renamed"; fi
is "monitor PROJECTS matches the project table" "$script" "$table"

if sh -n "$tmp/monitor.sh"; then ok "monitor syntax"; else bad "monitor syntax"; fi

# Stub both CLIs and check the snapshot itself.
mkdir "$tmp/bin"
cat >"$tmp/bin/kata" <<'STUB'
#!/bin/sh
echo '{"issues":[{"ref":"ab12","title":"x"}]}'
STUB
cat >"$tmp/bin/coder-cli" <<'STUB'
#!/bin/sh
case "$1" in
  list) echo '[{"name":"zac-dev","latest_build":{"status":"running"}},{"name":"kata-ab12","latest_build":{"status":"running"}}]' ;;
  ssh) echo 'DONE: opened a PR' ;;
esac
STUB
chmod +x "$tmp/bin/kata" "$tmp/bin/coder-cli"
sed -i.bak "s#^export PATH=.*#export PATH=\"$tmp/bin:\$PATH\"#" "$tmp/monitor.sh"
got=$(KATA_HERMES_TOKEN=x CODER_SESSION_TOKEN=x sh "$tmp/monitor.sh")
first=${table%% *}
is "snapshot lists the queue, kata-* workspaces and their last log line" "$got" \
  "kata $first next unowned: ab12
workspace kata-ab12 running
log kata-ab12: DONE: opened a PR"

exit $fail
