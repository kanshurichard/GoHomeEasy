#!/bin/sh
# Generate copyable commands for this exact build. Both paths pin the installer
# before it runs; the installer embeds the digest of each Linux archive.
set -eu
out=$1
tag=$2
base="https://github.com/kanshurichard/GoHomeEasy/releases/download/$tag/install.sh"
if command -v sha256sum >/dev/null; then
    digest=$(sha256sum "$out/install.sh" | awk '{print $1}')
else
    digest=$(shasum -a 256 "$out/install.sh" | awk '{print $1}')
fi
cat <<END
# GoHomeEasy $tag · 一键安装

在家中网络里，按设备选一条命令，完整复制到终端执行。程序安装在家中的 OpenWrt 或 Linux 设备上。电脑通过 SSH 远程安装，输入路由器地址（例如 192.168.1.1），核对首次连接的设备指纹，按提示输入 root 密码。Windows 请用 PowerShell，电脑需有 OpenSSH 客户端。

优先选 GitHub。路由器连不上 GitHub 时改用国内加速镜像 ghproxy.net（第三方）。两条线路都由路由器下载，先核对安装脚本的 SHA-256，再按路由器架构下载并校验安装包。请从可信的项目发布页获取完整命令。地址在对应版本发布后生效。

END
for platform in router mac windows; do
    case $platform in
        router) echo '## 路由器 · OpenWrt / Linux（root）' ;;
        mac) echo '## Mac · 终端' ;;
        windows) echo '## Windows · PowerShell' ;;
    esac
    for source in github cn; do
        case $source in
            github) url=$base; flag=; title=GitHub ;;
            cn) url=https://ghproxy.net/$base; flag=' --cn'; title=国内镜像 ;;
        esac
        # Avoid nested quotes so OpenSSH receives the same command from both shells.
        remote='(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u='$url'; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo '$digest'\ \ $f | sha256sum -c - && sh $f'$flag')'
        echo
        echo "**$title**"
        echo
        case $platform in
            router) echo '```sh'; printf '%s\n' "$remote" ;;
            mac) echo '```sh'; printf '%s %s\n' 'printf "路由器 IP > "; read -r hostIP && ssh -t "root@$hostIP"' "'$remote'" ;;
            windows) echo '```powershell'; printf '%s\n' "ssh -t (\"root@\" + (Read-Host \"路由器 IP\")) '$remote'" ;;
        esac
        echo '```'
    done
    echo
done
cat <<END
安装完成后会进入首次配置向导。以后在路由器运行 gohomeeasy 打开菜单，gohomeeasy wizard 继续向导。
如果路由器无法访问两个下载源，可在 Mac 或 Linux 电脑解压完整离线包，进入 Linux 目录，运行 sh install-router.sh。

GitHub 脚本地址　$base

国内镜像脚本地址　https://ghproxy.net/$base

当前安装脚本 SHA-256　$digest
END
