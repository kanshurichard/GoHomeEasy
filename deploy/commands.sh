#!/bin/sh
# Commands are independent of package versions. Only a bootstrap code change
# requires refreshing the checksum printed in the docs.
set -eu
entry=${1:-deploy/entry.sh}
base=https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry.sh
if command -v sha256sum >/dev/null; then
    digest=$(sha256sum "$entry" | awk '{print $1}')
else
    digest=$(shasum -a 256 "$entry" | awk '{print $1}')
fi
case "${2:-cn}" in
    cn) router='路由器 · OpenWrt / Linux（root）'; mac='Mac · 终端'; ip='路由器 IP'; mirror='国内镜像 · ghproxy.net' ;;
    en) router='Router · OpenWrt / Linux (root)'; mac='Mac · Terminal'; ip='Router IP'; mirror='China mirror · ghproxy.net' ;;
    *) exit 1 ;;
esac
for platform in router mac windows; do
    case $platform in
        router) label=$router ;;
        mac) label=$mac ;;
        windows) label='Windows · PowerShell' ;;
    esac
    printf '<details>\n<summary><strong>%s</strong></summary>\n' "$label"
    for source in github cn; do
        case $source in
            github) url=$base; flag=; title=GitHub ;;
            cn) url=https://ghproxy.net/$base; flag=' --cn'; title=$mirror ;;
        esac
        remote='(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u='$url'; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo '$digest'\ \ $f | sha256sum -c - && sh $f'$flag')'
        printf '\n**%s**\n\n' "$title"
        case $platform in
            router) echo '```sh'; printf '%s\n' "$remote" ;;
            mac) echo '```sh'; printf '%s %s\n' 'printf "'"$ip"' > "; read -r hostIP && ssh -t "root@$hostIP"' "'$remote'" ;;
            windows) echo '```powershell'; printf '%s\n' "ssh -t (\"root@\" + (Read-Host \"$ip\")) '$remote'" ;;
        esac
        echo '```'
    done
    printf '\n</details>\n\n'
done
