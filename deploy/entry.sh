#!/bin/sh
# Stable bootstrap. The README pins this file independently of the current release.
set -eu
umask 077
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
trap 'exit 1' HUP INT TERM
repo=kanshurichard/GoHomeEasy
ref=feature/router-backend
origin=https://raw.githubusercontent.com/$repo/$ref
mirror=https://ghproxy.net/
download() {
    if command -v curl >/dev/null; then
        curl -fsSL --proto '=https' --proto-redir '=https' --connect-timeout 8 --max-time 30 -o "$2" "$1"
    else
        wget -T 20 -O "$2" "$1"
    fi
}
# Never trust a mirror to supply both the executable and its expected digest.
cn=0
for option do
    if [ "$option" = --cn ]; then cn=1; fi
done
if [ "$cn" = 1 ]; then
    if ! download "https://cdn.jsdelivr.net/gh/$repo@feature%2Frouter-backend/deploy/channel.txt" "$dir/channel"; then
        download "$origin/deploy/channel.txt" "$dir/channel"
    fi
else
    download "$origin/deploy/channel.txt" "$dir/channel"
fi
read -r tag digest extra < "$dir/channel"
case "$tag" in v[0-9]*) ;; *) exit 1 ;; esac
case "$tag" in *[!A-Za-z0-9._-]*) exit 1 ;; esac
case "$digest" in *[!a-f0-9]*) exit 1 ;; esac
[ "${#digest}" = 64 ] && [ -z "$extra" ] || exit 1
url=https://github.com/$repo/releases/download/$tag/install.sh
if [ "$cn" = 1 ]; then url=$mirror$url; fi
download "$url" "$dir/install.sh"
if [ "$(sha256sum "$dir/install.sh" | awk '{print $1}')" != "$digest" ]; then
    echo '安装脚本校验失败，未执行。请换用官方源或稍后重试。' >&2
    exit 1
fi
sh "$dir/install.sh" "$@"
