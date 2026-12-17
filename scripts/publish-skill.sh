#!/usr/bin/env bash
set -euo pipefail

# The run number stays stable on retries. Pin the tag to the triggering commit
# even if another push has already moved main while the six platforms tested.
if [[ "$GITHUB_EVENT_NAME" != push || "$GITHUB_REF" != refs/heads/main ]]; then
    exit 1
fi
tag="v0.1.$GITHUB_RUN_NUMBER"
cd "$(dirname "$0")/../bin/skills"
shasum -a 256 -c SHA256SUMS

# GitHub ignores --target if a tag already exists. Refuse to attach our ZIP
# to a different commit, and never replace assets in a published release.
ref=$(gh api "repos/$GITHUB_REPOSITORY/git/matching-refs/tags/$tag" \
    --jq ".[] | select(.ref == \"refs/tags/$tag\") | .object.sha")
if [[ -n "$ref" && "$ref" != "$GITHUB_SHA" ]]; then
    echo "Tag $tag belongs to another commit" >&2
    exit 1
fi

# Only resume a draft created for this exact push. An interrupted upload
# remains private until both assets have been uploaded successfully.
if state=$(gh release view "$tag" --json isDraft,targetCommitish --jq '[.isDraft,.targetCommitish] | @tsv'); then
    if [[ "$state" == false$'\t'* ]]; then
        echo "$tag already published"
        exit 0
    fi
    if [[ "$state" != true$'\t'"$GITHUB_SHA" ]]; then
        echo "Draft $tag does not match this commit" >&2
        exit 1
    fi
else
    gh release create "$tag" --draft --target "$GITHUB_SHA" --title "qiushi Skill $tag" \
        --notes "下载 qiushi-skill.zip 即可，自动适配 macOS、Linux 和 Windows 的 x64 与 ARM64。安装说明见 [README](https://github.com/$GITHUB_REPOSITORY/blob/$GITHUB_SHA/README.md)。" \
        --generate-notes
fi
gh release upload "$tag" qiushi-skill.zip SHA256SUMS --clobber

# Retrying a previously failed older build must not roll back the stable URL.
latest=$(gh release list --json tagName,isLatest --jq '.[] | select(.isLatest) | .tagName')
promote=true
if [[ "$latest" =~ ^v0\.1\.([0-9]+)$ ]] && (( BASH_REMATCH[1] > GITHUB_RUN_NUMBER )); then
    promote=false
fi
gh release edit "$tag" --draft=false --latest="$promote"
