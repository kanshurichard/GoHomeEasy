# GoHomeEasy · 一键安装

### 让 AI 助手帮你安装

如果你的 AI 助手能在电脑上运行命令，可以直接把下面这段话发给它。准备好路由器和 NAS 的局域网地址，等助手询问时再提供。已有完整安装包也可以交给助手。

```text
请帮我安装 GoHomeEasy，让我在外面也能访问家里的 NAS。
请先阅读安装包里的 AGENTS.md，或打开这份部署指南：
https://github.com/kanshurichard/GoHomeEasy/blob/feature/router-backend/AGENTS.md
先向我确认路由器地址和 SSH 权限，再检查剩余空间，保留已有配置。
如果没有现成代理，使用托管 SS。装好后教我用手机连接并验证。
不要在聊天中显示密码、密钥或订阅链接。
```

> **安装前必须先取得路由器的 SSH 登录权限。** 无论请 AI 帮忙还是自己运行脚本，都要确认能在家中局域网通过 SSH 以 `root` 身份登录路由器。能打开路由器管理网页，并不代表已开通 SSH。
>
> 如果还没有权限，请先查看路由器的 SSH 设置或联系设备管理员。只在本机终端输入密码，或使用已配置的 SSH 密钥。不要把密码或私钥发给 AI，也不要把 SSH 开放到公网。

### 自己安装

在家里连上 Wi-Fi，**展开你手边的设备，复制其中一条命令**。优先用 GitHub，路由器连不上时改用国内镜像。两条线路都会校验下载内容，按路由器架构自动选包。再次运行同一条命令即可选择升级。

**电脑上直接粘贴执行，无需改命令。** Mac 用终端，Windows 用 PowerShell，两者都需要 OpenSSH 客户端。程序会安装在路由器上。

1. **确认路由器 IP**　向导会建议当前的家庭网关，例如 `[192.168.1.1]`。地址正确就按回车。使用旁路由、连着 VPN 或没有建议地址时，手动输入目标设备的局域网 IPv4 地址。输入 `q` 可退出。
2. **连接并安装**　首次连接时核对 SSH 指纹。如果提示输入密码，请输入路由器的 root 密码。输入时终端不会显示字符。

<details>
<summary><strong>路由器 · OpenWrt / Linux（root）</strong></summary>

**GitHub**

```sh
(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo 197b300e3c7c83125c960ec0ded0e478ff505e7695862300491e7e484ff2e27a\ \ $f | sha256sum -c - && sh $f)
```

**国内镜像 · ghproxy.net**

```sh
(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://ghproxy.net/https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry-cn.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo e6e4188480c2cd9b84a68a936c8168f548fc7caf8f6a87757304b248d6df10d5\ \ $f | sha256sum -c - && sh $f --cn)
```

</details>

<details>
<summary><strong>Mac · 终端</strong></summary>

**GitHub**

```sh
(g=$(route -n get default 2>/dev/null | awk '/gateway:/{print $2;exit}'); case "$g" in 10.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[01].*) ;; *) g= ;; esac; while :; do printf '%s%s > ' '安装向导 1/2 · 路由器 IP（回车确认，q 退出）' "${g:+ [$g]}"; read -r h || exit; h=${h:-$g}; [ "$h" = q ] && exit 0; printf '%s\n' "$h" | awk -F. 'NF==4{for(i=1;i<=4;i++)if($i!~/^(0|[1-9][0-9]?[0-9]?)$/||$i>255)exit 1;exit !($1>0&&$1<224&&$1!=127)}{exit 1}' && break; echo '请输入有效的 IPv4 地址'; done; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo 197b300e3c7c83125c960ec0ded0e478ff505e7695862300491e7e484ff2e27a\ \ $f | sha256sum -c - && sh $f)')
```

**国内镜像 · ghproxy.net**

```sh
(g=$(route -n get default 2>/dev/null | awk '/gateway:/{print $2;exit}'); case "$g" in 10.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[01].*) ;; *) g= ;; esac; while :; do printf '%s%s > ' '安装向导 1/2 · 路由器 IP（回车确认，q 退出）' "${g:+ [$g]}"; read -r h || exit; h=${h:-$g}; [ "$h" = q ] && exit 0; printf '%s\n' "$h" | awk -F. 'NF==4{for(i=1;i<=4;i++)if($i!~/^(0|[1-9][0-9]?[0-9]?)$/||$i>255)exit 1;exit !($1>0&&$1<224&&$1!=127)}{exit 1}' && break; echo '请输入有效的 IPv4 地址'; done; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://ghproxy.net/https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry-cn.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo e6e4188480c2cd9b84a68a936c8168f548fc7caf8f6a87757304b248d6df10d5\ \ $f | sha256sum -c - && sh $f --cn)')
```

</details>

<details>
<summary><strong>Windows · PowerShell</strong></summary>

**GitHub**

```powershell
& { $g = try { (Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop | Sort-Object { [int]$_.RouteMetric + [int]$_.InterfaceMetric } | Select-Object -First 1).NextHop } catch { '' }; if ($g -notmatch '^(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))\.') { $g='' }; $p='安装向导 1/2 · 路由器 IP（回车确认，q 退出）'; if ($g) { $p+=" [$g]" }; while ($true) { $h=(Read-Host $p).Trim(); if ($h -eq 'q') { return }; if (!$h) { $h=$g }; $a=$h -as [ipaddress]; if ($a -and $a.IPAddressToString -eq $h -and $a.AddressFamily -eq 'InterNetwork' -and $a.GetAddressBytes()[0] -notin 0,127 -and $a.GetAddressBytes()[0] -lt 224) { break }; Write-Host '请输入有效的 IPv4 地址' }; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo 197b300e3c7c83125c960ec0ded0e478ff505e7695862300491e7e484ff2e27a\ \ $f | sha256sum -c - && sh $f)' }
```

**国内镜像 · ghproxy.net**

```powershell
& { $g = try { (Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop | Sort-Object { [int]$_.RouteMetric + [int]$_.InterfaceMetric } | Select-Object -First 1).NextHop } catch { '' }; if ($g -notmatch '^(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))\.') { $g='' }; $p='安装向导 1/2 · 路由器 IP（回车确认，q 退出）'; if ($g) { $p+=" [$g]" }; while ($true) { $h=(Read-Host $p).Trim(); if ($h -eq 'q') { return }; if (!$h) { $h=$g }; $a=$h -as [ipaddress]; if ($a -and $a.IPAddressToString -eq $h -and $a.AddressFamily -eq 'InterNetwork' -and $a.GetAddressBytes()[0] -notin 0,127 -and $a.GetAddressBytes()[0] -lt 224) { break }; Write-Host '请输入有效的 IPv4 地址' }; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://ghproxy.net/https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry-cn.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo e6e4188480c2cd9b84a68a936c8168f548fc7caf8f6a87757304b248d6df10d5\ \ $f | sha256sum -c - && sh $f --cn)' }
```

</details>

安装后会自动进入首次配置向导。以后运行 `gohomeeasy` 打开菜单。两条线路都无法访问时，在电脑的离线包 Linux 目录中运行 `sh install-router.sh`。
