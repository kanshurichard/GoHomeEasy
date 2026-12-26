#!/bin/sh
# Run on a Mac or Linux computer. Send only the matching archive via SSH.
set -eu
cd "$(dirname "$0")"
target=${1:-}
if [ -z "$target" ]; then
    printf '请输入路由器 IP 或 SSH 主机名 › '
    read -r target
fi
case "$target" in
    ''|-*|*[!a-zA-Z0-9_.:@-]*) echo "请输入设备地址或 root@地址" >&2; exit 1 ;;
    *@*) : ;;
    *) target=root@$target ;;
esac
menu=1
case "${2:-}" in
    --no-menu) menu=0 ;;
    --verify) menu=0 ;;
    "") : ;;
    *) echo "用法 sh install-router.sh root@设备地址 [--no-menu|--verify]" >&2; exit 1 ;;
esac
umask 077
dir=$(mktemp -d)
sock=$dir/ssh
trap 'ssh -S "$sock" -O exit "$target" >/dev/null 2>&1 || true; rm -rf "$dir"' EXIT
echo "正在通过 SSH 识别 $target 的系统架构"
ssh -M -S "$sock" -fN "$target"
package=$(ssh -S "$sock" -T "$target" 'sh -s -- --print' < install-linux.sh)
case "$package" in
    gohomeeasy-linux-*.tar.gz) : ;;
    *) echo "无法识别设备架构" >&2; exit 1 ;;
esac
case "$package" in *[!a-z0-9.-]*) echo "设备返回的文件名无效" >&2; exit 1 ;; esac
[ -f "$package" ] || { echo "本地目录缺少 $package" >&2; exit 1; }
echo "只传输 $package 和安装脚本"
export COPYFILE_DISABLE=1
tar -cf - install-linux.sh SHA256SUMS "$package" | ssh -S "$sock" -T "$target" '
    set -eu
    umask 077
    d=$(mktemp -d)
    trap '\''rm -rf "$d"'\'' EXIT
    tar -xf - -C "$d"
    sh "$d/install-linux.sh" '"${2:---no-menu}"
if [ "$menu" = 1 ]; then
    ssh -S "$sock" -t "$target" 'PATH=/usr/local/bin:/usr/bin:$PATH; gohomeeasy menu'
fi
