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
    echo '安装后会自动进入首次配置向导。以后运行 `gohomeeasy` 打开菜单。两条线路都无法访问时，在电脑的离线包 Linux 目录中运行 `sh install-router.sh`。'
} > "$tmp/INSTALL.md"
if [ "${1:-}" = --check ]; then cmp INSTALL.md "$tmp/INSTALL.md"; else cp "$tmp/INSTALL.md" INSTALL.md; fi
