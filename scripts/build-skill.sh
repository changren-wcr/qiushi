#!/bin/sh
set -eu

# Build a single ZIP from an allowlist. A fresh staging directory keeps local
# issues, credentials and previous release assets out of the upload.
cd "$(dirname "$0")/.."
out="$PWD/bin/skills"
mkdir -p "$out"
stage=$(mktemp -d "$out/.build.XXXXXXXX")
trap 'rm -r "$stage"' EXIT
skill="$stage/qiushi"
mkdir -p "$skill/agents" "$skill/scripts"
cp skills/qiushi/SKILL.md LICENSE fonts/OFL-*.txt THIRD_PARTY_NOTICES.txt "$skill/"
cp skills/qiushi/agents/openai.yaml "$skill/agents/"
cp skills/qiushi/scripts/run.sh skills/qiushi/scripts/run.cmd fonts/Qiushi*.ttf "$skill/scripts/"

# The skill build reads the shared fonts beside the binaries. Each target is
# built from the same checkout, so clients never have to resolve a CLI version.
for os in darwin linux windows; do
    suffix=
    if [ "$os" = windows ]; then suffix=.exe; fi
    for arch in amd64 arm64; do
        CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
            go build -tags skill -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" \
            -o "$skill/scripts/qiushi-$os-$arch$suffix" .
    done
done

# Keep the two attachment names stable for GitHub's releases/latest links.
(cd "$stage" && zip -qXr qiushi-skill.zip qiushi && shasum -a 256 qiushi-skill.zip > SHA256SUMS)
mv "$stage/qiushi-skill.zip" "$stage/SHA256SUMS" "$out/"
echo "$out/qiushi-skill.zip"
