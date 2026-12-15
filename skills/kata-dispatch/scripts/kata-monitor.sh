#!/bin/sh
# kata-dispatch monitor. Prints a stable snapshot of dispatch state each tick.
# Hermes wakes the kata-dispatch agent only when this output changes, so idle ticks cost nothing.
PROJECTS="hermes-dispatch-test"   # keep in step with the project table in the kata-dispatch skill
export PATH="/opt/data/.local/bin:$PATH"
export KATA_AUTH_TOKEN="${KATA_HERMES_TOKEN:-$KATA_AUTH_TOKEN}"
[ -n "$KATA_AUTH_TOKEN" ] || echo "monitor: Kata token missing"
[ -n "$CODER_SESSION_TOKEN" ] || echo "monitor: Coder token missing"
for p in $PROJECTS; do
  printf 'kata %s next unowned: ' "$p"
  kata --project "$p" next --unowned --json 2>/dev/null | python3 -c '
import json, sys
try:
    d = json.loads(sys.stdin.read())
except Exception:
    print("none"); sys.exit()
def find(o):
    if isinstance(o, dict):
        for k in ("ref", "short_ref", "id"):
            if isinstance(o.get(k), (str, int)): return str(o[k])
        for v in o.values():
            r = find(v)
            if r: return r
    if isinstance(o, list):
        for v in o:
            r = find(v)
            if r: return r
    return None
print(find(d) or "none")'
done
T=$(mktemp)
coder-cli list --output json 2>/dev/null | python3 -c '
import json, sys
try:
    ws = json.load(sys.stdin)
except Exception:
    print("coder error"); sys.exit()
for w in sorted(ws, key=lambda x: x.get("name", "")):
    n = w.get("name", "")
    if n.startswith("kata-"):
        print("workspace", n, (w.get("latest_build") or {}).get("status"))' > "$T"
cat "$T"
grep " running$" "$T" | while read -r _ n _; do
  printf 'log %s: ' "$n"
  coder-cli ssh "$n" -- tail -n 1 /home/coder/agent/run.log 2>/dev/null | head -n 1 | cut -c1-200
done
rm -f "$T"
