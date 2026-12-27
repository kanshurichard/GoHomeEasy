#!/bin/sh
# The download mirror suggests a channel, but cannot authorize a package.
set -eu
umask 077
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
trap 'exit 1' HUP INT TERM
repo=kanshurichard/GoHomeEasy
channel=https://raw.githubusercontent.com/$repo/feature/router-backend/deploy/channel.txt
mirror=https://ghproxy.net/
download() {
    if command -v curl >/dev/null; then
        curl -fsSL --proto '=https' --proto-redir '=https' --connect-timeout 6 --max-time 25 -o "$2" "$1"
    else
        wget -T 20 -O "$2" "$1"
    fi
}
resolve() {
    if download "$mirror$channel" "$dir/hint"; then
        for cdn in fastly.jsdelivr.net cdn.jsdelivr.net gcore.jsdelivr.net; do
            if download "https://$cdn/gh/$repo@feature%2Frouter-backend/deploy/channel.txt" "$dir/channel" &&
                [ "$(cat "$dir/channel")" = "$(cat "$dir/hint")" ]; then
                return 0
            fi
        done
    fi
    echo "镜像版本信息未同步，正在向 GitHub 核对版本…" >&2
    download "$channel" "$dir/channel"
}
resolve
read -r tag digest extra < "$dir/channel"
case "$tag" in v[0-9]*) ;; *) exit 1 ;; esac
case "$tag" in *[!A-Za-z0-9._-]*) exit 1 ;; esac
case "$digest" in *[!a-f0-9]*) exit 1 ;; esac
[ "${#digest}" = 64 ] && [ -z "$extra" ] || exit 1
download "${mirror}https://github.com/$repo/releases/download/$tag/install.sh" "$dir/install.sh"
if [ "$(sha256sum "$dir/install.sh" | awk '{print $1}')" != "$digest" ]; then
    echo '安装脚本校验失败，未执行。请换用官方源或稍后重试。' >&2
    exit 1
fi
sh "$dir/install.sh" "$@"
