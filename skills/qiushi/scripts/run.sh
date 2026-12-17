#!/bin/sh
set -eu

# Select the executable for the machine running the Agent, even when the
# user connected from another OS. Do not change the caller's output directory.
here=$(CDPATH= cd "$(dirname "$0")" && pwd)
case "$(uname -s)-$(uname -m)" in
    Darwin-arm64|Darwin-aarch64) target=darwin-arm64 ;;
    Darwin-x86_64) target=darwin-amd64 ;;
    Linux-arm64|Linux-aarch64) target=linux-arm64 ;;
    Linux-x86_64|Linux-amd64) target=linux-amd64 ;;
    *) echo "不支持的运行环境 $(uname -sm)" >&2; exit 1 ;;
esac

# ZIP readers sometimes discard the executable bit. Restore owner execution
# only on the selected program and pass its JSON and exit status through.
program="$here/qiushi-$target"
if [ ! -f "$program" ]; then
    echo '缺少随包程序，请通过 GitHub Release 安装完整的 qiushi-skill.zip。' >&2
    exit 1
fi
[ -x "$program" ] || chmod u+x "$program"
exec "$program" "$@"
