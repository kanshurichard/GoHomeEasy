#!/bin/sh
# Refresh only the marked sections. Used when changing the bootstrap itself.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for lang in cn en; do
    if [ "$lang" = cn ]; then guide=README_CN.md; else guide=README.md; fi
    sh deploy/commands.sh deploy/entry.sh "$lang" > "$tmp/$lang"
    awk -v snippet="$tmp/$lang" '
        /^<!-- install:start -->$/ { print; print ""; while ((getline line < snippet)>0) print line; skip=1; next }
        /^<!-- install:end -->$/ { skip=0; seen++ }
        !skip {print}
        END { if (seen!=1 || skip) exit 1 }
    ' "$guide" > "$tmp/$guide"
    if [ "${1:-}" = --check ]; then cmp "$guide" "$tmp/$guide"; else cp "$tmp/$guide" "$guide"; fi
done
{
    echo '# GoHomeEasy · 一键安装'
    # Keep the AI prompt and SSH prerequisite visible before all commands.
    awk '
        /^## 一键安装$/ { intro=1; next }
        /^<!-- install:start -->$/ { exit }
        intro { print }
    ' README_CN.md
    cat "$tmp/cn"
    awk '
        /^<!-- install:end -->$/ { after=1; next }
        /^## 没有公网 IP/ { exit }
        after { print }
    ' README_CN.md
    echo '两条线路都无法访问时，可在 Mac 或 Linux 电脑上进入离线包的 Linux 目录，运行 `sh install-router.sh`。输入安装设备的 IP，NAS 需要手动填入。若不能直接以 root 登录，请把 Linux 目录传到目标设备，再在该目录以 root 运行 `sh install-linux.sh`。'
} > "$tmp/INSTALL.md"
if [ "${1:-}" = --check ]; then cmp INSTALL.md "$tmp/INSTALL.md"; else cp "$tmp/INSTALL.md" INSTALL.md; fi
