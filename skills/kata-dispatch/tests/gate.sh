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

# coder-cli joins its arguments with spaces (cli/ssh.go), so a command that needs
# inner quotes must be one argument or it runs in the wrong directory.
if grep -qE "ssh [^ ]+ -- bash -lc" "$tmp/skill.md" "$tmp/monitor.sh"; then
  bad "remote bash -lc command is not one quoted argument"
else ok "remote commands keep their quotes"; fi
if grep -oE 'kata next [^`]*' "$tmp/skill.md" | grep -qv -- '--label harness:claude'; then
  bad "a kata next call in SKILL.md does not filter on harness:claude"
else ok "SKILL.md filters on harness:claude"; fi

# Stub both CLIs and check the snapshot itself. The coder-cli stub reads stdin
# and joins its arguments, as the real one does.
mkdir -p "$tmp/bin" "$tmp/home/repo"
cat >"$tmp/bin/kata" <<'STUB'
#!/bin/sh
case "$*" in
  *"--label harness:claude"*) echo '{"issue":{"ref":"ab12","title":"x"}}' ;;
  *) echo '{"issue":{"ref":"spec","title":"a parent spec"}}' ;;
esac
STUB
cat >"$tmp/bin/coder-cli" <<'STUB'
#!/bin/sh
case "$1" in
  list) echo '[{"name":"zac-dev","latest_build":{"status":"running"}},{"name":"kata-ab12","latest_build":{"status":"running"}},{"name":"kata-cd34","latest_build":{"status":"running"}},{"name":"kata-ef56","latest_build":{"status":"stopped"}}]' ;;
  ssh) cat >/dev/null; shift 3; cd "$HOME" && sh -c "$*" ;;
esac
STUB
cat >"$tmp/bin/gh" <<'STUB'
#!/bin/sh
[ "$(basename "$PWD")" = repo ] || exit 1
case "$*" in *agent/kata-ab12*) echo MERGED ;; esac
STUB
cat >"$tmp/bin/tail" <<'STUB'
#!/bin/sh
echo 'DONE: opened a PR'
STUB
chmod +x "$tmp"/bin/*
printf 'PATH="%s/bin:$PATH"\n' "$tmp" >"$tmp/home/.bash_profile"
sed -i.bak "s#^export PATH=.*#export PATH=\"$tmp/bin:\$PATH\"#" "$tmp/monitor.sh"
got=$(HOME="$tmp/home" KATA_HERMES_TOKEN=x CODER_SESSION_TOKEN=x sh "$tmp/monitor.sh" | sed 's/ *$//')
first=${table%% *}
is "snapshot: labelled queue, every kata-* workspace, log and PR state" "$got" \
  "kata $first next unowned: ab12
workspace kata-ab12 running
workspace kata-cd34 running
workspace kata-ef56 stopped
log kata-ab12: DONE: opened a PR
pr kata-ab12: MERGED
log kata-cd34: DONE: opened a PR
pr kata-cd34: none"

exit $fail
