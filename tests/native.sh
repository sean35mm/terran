#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
tmp=$(mktemp -d "${TMPDIR:-/tmp}/terran-native.XXXXXX")
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
export HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" XDG_STATE_HOME="$tmp/state" CODEX_HOME="$tmp/codex"
mkdir -p "$HOME/.claude/agents" "$HOME/.agents/skills/local" "$HOME/.agents/skills/naru-skip"
printf '%s\n' '{"a&b":"private value"}' > "$HOME/.claude/settings.json"
touch "$HOME/.claude/agents/local.md" "$HOME/.claude/agents/skip.txt"
repo="$tmp/repo&catalog"
mkdir "$repo"
cp -R terran.json skills instructions config "$repo/"

expect() {
    expected=$1; shift
    code=0; bin/terran "$@" > "$tmp/actual" 2> "$tmp/err" || code=$?
    if test "$code" != "$expected"; then
        echo "$*: expected exit $expected, got $code" >&2
        cat "$tmp/err" >&2
        exit 1
    fi
    if grep -q 'private value' "$tmp/actual" "$tmp/err"; then exit 1; fi
}
# Re-enrollment preserves holds and the machine ID.
bin/terran enroll --repo "$repo" --name test --json > "$tmp/first"
id=$(sed -nE 's/.*"changed":true,.*"command_center_id":"(cc-[0-9a-f]{32})".*/\1/p' "$tmp/first")
test -n "$id"
bin/terran hold skill/agents/herdr >/dev/null
bin/terran hold instruction/claude-global >/dev/null
bin/terran enroll --repo "$repo" --name renamed >/dev/null
expect 0 enroll --repo "$repo" --json
grep -q '"changed":false,.*"display_name":"renamed","holds":\["instruction/claude-global","skill/agents/herdr"\]' "$tmp/actual"
grep -Fq "\"command_center_id\":\"$id\"" "$tmp/actual"
bin/terran unhold instruction/claude-global --json > "$tmp/released"
grep -Fxq '{"schema_version":2,"holds":["skill/agents/herdr"]}' "$tmp/released"
expect 1 hold skill/agents/unknown --json
ln "$XDG_STATE_HOME/terran/lock" "$tmp/lock-link"
if bin/terran unhold skill/agents/herdr 2>/dev/null; then exit 1; else test "$?" = 1; fi
rm "$tmp/lock-link"
expect 0 plan --json
digest=$(sed -nE 's/.*"digest":"([a-f0-9]{64})".*/\1/p' "$tmp/actual")
test -n "$digest"
expect 1 status --local --json
expect 0 plan --target ssh --json
printf 'collision\n' > "$HOME/.claude/CLAUDE.md"
expect 3 plan --json
expect 1 apply --expect "$digest" --json
grep -q '"code":"plan_changed"' "$tmp/actual"
expect 3 apply --json
test ! -e "$XDG_STATE_HOME/terran/receipt.json"
test ! -e "$CODEX_HOME/AGENTS.md"
digest=$(sed -nE 's/.*"digest":"([a-f0-9]{64})".*/\1/p' "$tmp/actual")
test -n "$digest"
bin/terran apply --expect "$digest" --decide instruction/claude-global=replace >/dev/null
backup="$XDG_STATE_HOME/terran/backups/claude-global/original"
grep -Fxq collision "$backup"
cmp "$repo/instructions/AGENTS.md" "$HOME/.claude/CLAUDE.md"
test ! -e "$HOME/.agents/skills/herdr"
expect 0 status --local --json
bin/terran apply --target claude >/dev/null
bin/terran hold instruction/claude-global >/dev/null
bin/terran forget instruction/claude-global --json > "$tmp/forgotten"
grep -q '"receipt":true,"held":true,"backup":' "$tmp/forgotten"
grep -Fxq collision "$backup"
cmp "$repo/instructions/AGENTS.md" "$HOME/.claude/CLAUDE.md"
expect 3 plan --target claude --json
cp "$backup" "$HOME/.claude/CLAUDE.md"
bin/terran apply --target claude --decide instruction/claude-global=replace >/dev/null
mkdir "$tmp/other"
printf '%s\n' '{"schema_version":2,"id":"other","version":"1"}' > "$tmp/other/terran.json"
expect 1 enroll --repo "$tmp/other" --replace --json
mkdir "$HOME/.agents/skills/herdr"
expect 0 capture
expect 0 capture --json
grep -q 'skill/agents/local' "$tmp/actual"
if grep -Eq 'naru-skip|skill/agents/herdr|skip.txt' "$tmp/actual"; then exit 1; fi
expect 0 capture --target agents --json
if grep -q 'claude' "$tmp/actual"; then exit 1; fi
expect 0 capture --target claude --json
grep -q 'file/claude-agent/local.md' "$tmp/actual"
expect 0 plan
expect 0 status --local --json
printf 'local edit\n' >> "$HOME/.claude/CLAUDE.md"
expect 3 plan --target claude --json
grep -q '"action":"blocked_drift"' "$tmp/actual"
expect 3 apply --json
grep -Fxq 'local edit' "$HOME/.claude/CLAUDE.md"
expect 1 status --local
ln "$XDG_STATE_HOME/terran/receipt.json" "$tmp/link"
expect 1 capture --json
grep -q '"code":"receipt_invalid"' "$tmp/actual"
rm "$tmp/link"

# Removing declarations must restore replaced values, preserve unrelated
# settings and retire only the copies Terran owns.
cp "$repo/instructions/AGENTS.md" "$HOME/.claude/CLAUDE.md"
printf '%s\n' '{"schema_version":2,"id":"terran-default","version":"2","json_keys":[{"target":"claude-settings","source":"keys.json"}]}' > "$repo/terran.json"
printf '%s\n' '{"theme":"dark","new":true,"a":1,"b":2,"c":3,"d":4,"e":5,"f":6}' > "$repo/keys.json"
printf '%s\n' '{"theme":"private value","other":12345678901234567890}' > "$HOME/.claude/settings.json"

# The settings fit in 512 bytes, but their receipt exceeds 1024 bytes.
# The shell's file size limit uses one of these units depending on platform.
# The original files, skill trees and receipt must all survive together.
cp "$XDG_STATE_HOME/terran/receipt.json" "$tmp/before"
cp "$HOME/.claude/settings.json" "$tmp/settings"
(
    trap '' XFSZ
    ulimit -f 1
    expect 1 apply --decide json-keys/claude-settings/theme=replace --json
)
grep -q 'cannot stage .terran-cc-' "$tmp/err"
cmp "$tmp/before" "$XDG_STATE_HOME/terran/receipt.json"
cmp "$tmp/settings" "$HOME/.claude/settings.json"
cmp "$repo/instructions/AGENTS.md" "$HOME/.claude/CLAUDE.md"
cmp "$repo/skills/herdr/SKILL.md" "$HOME/.claude/skills/herdr/SKILL.md"
expect 0 apply --decide json-keys/claude-settings/theme=replace --json
grep -Fxq collision "$HOME/.claude/CLAUDE.md"
test ! -e "$CODEX_HOME/AGENTS.md"
test ! -e "$HOME/.claude/skills/herdr"
test -d "$HOME/.agents/skills/herdr"
grep -q '"theme": "dark"' "$HOME/.claude/settings.json"
printf '%s\n' '{"schema_version":2,"id":"terran-default","version":"3"}' > "$repo/terran.json"
expect 0 apply --json
grep -q '"theme": "private value"' "$HOME/.claude/settings.json"
grep -q '"other": 12345678901234567890' "$HOME/.claude/settings.json"
if grep -q '"new"' "$HOME/.claude/settings.json"; then exit 1; fi
