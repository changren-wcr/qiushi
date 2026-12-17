#!/usr/bin/env bash
set -euo pipefail

# Simulate the GitHub CLI locally. No workflow token or network is needed,
# even for the partial-upload and rerun cases that would mutate a release.
cd "$(dirname "$0")/.."
tmp=$(mktemp -d "${TMPDIR:-/tmp}/qiushi-release-test.XXXXXXXX")
trap 'rm -r "$tmp"' EXIT
export GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/main GITHUB_RUN_NUMBER=7
export GITHUB_REPOSITORY=example/qiushi GITHUB_SHA=abc123 LOG="$tmp/calls"
cat > "$tmp/gh" <<'MOCK'
#!/bin/sh
echo "$*" >> "$LOG"
case "$1 $2" in
    "api "*) echo "${TAG_COMMIT:-}" ;;
    "release view") [ -n "${STATE:-}" ] || exit 1; printf '%s\t%s\n' "$STATE" "$GITHUB_SHA" ;;
    "release list") echo "${LATEST:-}" ;;
    "release upload") [ -z "${FAIL_UPLOAD:-}" ] ;;
    "release create"|"release edit") ;;
    *) exit 1 ;;
esac
MOCK
chmod +x "$tmp/gh"
export PATH="$tmp:$PATH"

# Assert the exact commit and asset set, then check both forms of retry.
bash scripts/publish-skill.sh
grep -Fq 'create v0.1.7 --draft --target abc123' "$LOG"
grep -Fq 'upload v0.1.7 qiushi-skill.zip SHA256SUMS --clobber' "$LOG"
grep -Fq 'edit v0.1.7 --draft=false --latest=true' "$LOG"
: > "$LOG"
STATE=false bash scripts/publish-skill.sh
if grep -Eq 'release (create|upload|edit)' "$LOG"; then exit 1; fi
STATE=true LATEST=v0.1.9 bash scripts/publish-skill.sh
if grep -q 'release create' "$LOG"; then exit 1; fi
grep -Fq 'edit v0.1.7 --draft=false --latest=false' "$LOG"

# Invalid triggers, tag collisions and upload errors must never publish.
: > "$LOG"
if GITHUB_REF=refs/heads/dev bash scripts/publish-skill.sh; then exit 1; fi
if TAG_COMMIT=another bash scripts/publish-skill.sh; then exit 1; fi
if FAIL_UPLOAD=1 bash scripts/publish-skill.sh; then exit 1; fi
if grep -q 'release edit' "$LOG"; then exit 1; fi
echo 'Release checks passed'
