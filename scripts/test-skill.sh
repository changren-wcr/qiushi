#!/bin/sh
set -eu

# Test the exact published archive in a clean path containing spaces. None of
# these checks requires the live magazine site or an installed qiushi command.
cd "$(dirname "$0")/.."
tmp=$(mktemp -d "${TMPDIR:-/tmp}/qiushi-test.XXXXXXXX")
trap 'rm -r "$tmp"' EXIT
(cd bin/skills && shasum -a 256 -c SHA256SUMS)
unzip -q bin/skills/qiushi-skill.zip -d "$tmp/test home"
skill="$tmp/test home/qiushi"
bin="$skill/scripts"
for item in SKILL.md agents/openai.yaml scripts/run.sh scripts/run.cmd LICENSE OFL-Sans.txt OFL-Serif.txt THIRD_PARTY_NOTICES.txt; do
    test -s "$skill/$item"
done

# Inspect the actual executable headers rather than trusting filenames.
for target in darwin-arm64 darwin-amd64 linux-arm64 linux-amd64 windows-arm64 windows-amd64; do
    file="$bin/qiushi-$target"
    case "$target" in windows-*) file="$file.exe" ;; esac
    info=$(go version -m "$file")
    echo "$info" | grep -q "GOOS=${target%-*}"
    echo "$info" | grep -q "GOARCH=${target#*-}"
done

# Exercise the real renderer with only the fonts inside the ZIP. Starting
# outside the repository catches lookups relative to the working directory.
go test -tags skill -c -o "$bin/render.test" .
cd "$tmp"
"$bin/render.test" -test.run '^TestGenerateMissingArticle$'
code=0
result=$(sh "$bin/run.sh" download --year 2025 --issue 25) || code=$?
test "$code" = 2
echo "$result" | grep -q '"code":"INVALID_ARGUMENT"'

# Simulate each uname pair with a stub in place of the foreign program.
# The runner must restore lost execute permissions and preserve spaced paths.
mkdir mock
printf '%s\n' '#!/bin/sh' 'case "$1" in -s) echo "$TEST_OS";; -m) echo "$TEST_CPU";; esac' > mock/uname
chmod +x mock/uname
export PATH="$tmp/mock:$PATH"
while read -r os cpu expected; do
    file="$bin/qiushi-$expected"
    printf '%s\n' '#!/bin/sh' 'echo "${0##*/}|$#|$3"' > "$file"
    chmod 600 "$file"
    got=$(TEST_OS="$os" TEST_CPU="$cpu" sh "$bin/run.sh" sync --output-dir "my files")
    test "$got" = "qiushi-$expected|3|my files"
done <<'TARGETS'
Darwin arm64 darwin-arm64
Darwin x86_64 darwin-amd64
Linux x86_64 linux-amd64
Linux aarch64 linux-arm64
Linux arm64 linux-arm64
TARGETS
if TEST_OS=Linux TEST_CPU=unknown sh "$bin/run.sh" list 2>/dev/null; then exit 1; fi
echo 'Skill package passed'
