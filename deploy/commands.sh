#!/bin/sh
# Commands are independent of package versions. Only a bootstrap code change
# requires refreshing the checksum printed in the docs.
set -eu
entry=${1:-deploy/entry.sh}
base=https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry.sh
mirror_entry=${3:-deploy/entry-cn.sh}
hash_file() {
    if command -v sha256sum >/dev/null; then
        sha256sum "$1" | awk '{print $1}'
    else
        shasum -a 256 "$1" | awk '{print $1}'
    fi
}
case "${2:-cn}" in
    cn) router='已通过 SSH 登录路由器或 NAS · OpenWrt / Linux（root）'; mac='Mac · 终端'; ip='安装向导 1/2 · 路由器或 NAS IP（默认网关，装在 NAS 请填 NAS 地址，q 退出）'; invalid='请输入有效的 IPv4 地址'; mirror='国内镜像 · ghproxy.net' ;;
    en) router='Router or NAS via SSH · OpenWrt / Linux (root)'; mac='Mac · Terminal'; ip='Setup 1/2 - Router or NAS IP (gateway suggested, type NAS IP for NAS, q to quit)'; invalid='Enter a valid IPv4 address'; mirror='China mirror · ghproxy.net' ;;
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
            github) url=$base; digest=$(hash_file "$entry"); flag=; title=GitHub ;;
            cn) url=https://ghproxy.net/${base%/*}/entry-cn.sh; digest=$(hash_file "$mirror_entry"); flag=' --cn'; title=$mirror ;;
        esac
        remote='(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u='$url'; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo '$digest'\ \ $f | sha256sum -c - && sh $f'$flag')'
        printf '\n**%s**\n\n' "$title"
        case $platform in
            router) echo '```sh'; printf '%s\n' "$remote" ;;
            mac)
                echo '```sh'
                # Keep stdin attached to the terminal for the prompt and SSH.
                cat <<END
(g=\$(route -n get default 2>/dev/null | awk '/gateway:/{print \$2;exit}'); case "\$g" in 10.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[01].*) ;; *) g= ;; esac; while :; do printf '%s%s > ' '$ip' "\${g:+ [\$g]}"; read -r h || exit; h=\${h:-\$g}; [ "\$h" = q ] && exit 0; printf '%s\\n' "\$h" | awk -F. 'NF==4{for(i=1;i<=4;i++)if(\$i!~/^(0|[1-9][0-9]?[0-9]?)\$/||\$i>255)exit 1;exit !(\$1>0&&\$1<224&&\$1!=127)}{exit 1}' && break; echo '$invalid'; done; ssh -t "root@\$h" '$remote')
END
                ;;
            windows)
                echo '```powershell'
                cat <<END
& { \$g = try { (Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop | Sort-Object { [int]\$_.RouteMetric + [int]\$_.InterfaceMetric } | Select-Object -First 1).NextHop } catch { '' }; if (\$g -notmatch '^(10|192\\.168|172\\.(1[6-9]|2[0-9]|3[01]))\\.') { \$g='' }; \$p='$ip'; if (\$g) { \$p+=" [\$g]" }; while (\$true) { \$h=(Read-Host \$p).Trim(); if (\$h -eq 'q') { return }; if (!\$h) { \$h=\$g }; \$a=\$h -as [ipaddress]; if (\$a -and \$a.IPAddressToString -eq \$h -and \$a.AddressFamily -eq 'InterNetwork' -and \$a.GetAddressBytes()[0] -notin 0,127 -and \$a.GetAddressBytes()[0] -lt 224) { break }; Write-Host '$invalid' }; ssh -t "root@\$h" '$remote' }
END
                ;;
        esac
        echo '```'
    done
    printf '\n</details>\n\n'
done
