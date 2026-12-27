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
    echo
    echo '在家中网络按设备展开一项，复制一条命令。Mac 和 Windows 需要 OpenSSH，第一步确认路由器 IP。默认建议当前网关，直接回车接受，也可以填写旁路由地址。核对 SSH 指纹后再输入密码。优先使用 GitHub，连不上时可选第三方国内镜像。升级时再次运行同一条命令，选择升级或修复。'
    echo
    cat "$tmp/cn"
    echo '安装后会自动进入首次配置向导。以后运行 `gohomeeasy` 打开菜单。两条线路都无法访问时，在电脑的离线包 Linux 目录中运行 `sh install-router.sh`。'
} > "$tmp/INSTALL.md"
if [ "${1:-}" = --check ]; then cmp INSTALL.md "$tmp/INSTALL.md"; else cp "$tmp/INSTALL.md" INSTALL.md; fi
