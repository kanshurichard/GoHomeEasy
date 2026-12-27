# GoHomeEasy · 一键安装

### 让 AI 助手帮你安装

如果你的 AI 助手能在电脑上运行命令，可以直接把下面这段话发给它。准备好路由器和 NAS 的局域网地址，等助手询问时再提供。已有完整安装包也可以交给助手。

```text
请帮我安装 GoHomeEasy，让我在外面也能访问家里的 NAS。
请先阅读安装包里的 AGENTS.md，或打开这份部署指南：
https://github.com/kanshurichard/GoHomeEasy/blob/feature/router-backend/AGENTS.md
先确认装在路由器还是 NAS，核对目标地址、SSH 权限和剩余空间，保留已有配置。
如果装在 NAS，先问我想用 UPnP 还是手动转发，再配置对应的端口。
如果没有现成代理，使用托管 SS。装好后教我用手机连接并验证。
不要在聊天中显示密码、密钥或订阅链接。
```

> **先取得安装设备的 SSH 权限，再运行一键脚本。** 能打开管理网页不代表已开通 SSH。只在本机终端输入密码，或使用已有 SSH 密钥。不要把密码或私钥发给 AI，也不要把 SSH 开放到公网。
>
> - **装在路由器上**　需要路由器的 SSH 和 root 权限，适合 OpenWrt。
> - **装在 NAS 或家里的 Linux 小主机上**　只需要这台设备的 SSH 和 root 或 sudo 权限，**无需路由器 SSH**。路由器需已允许 UPnP，或你能登录它的管理网页设置端口转发。适合路由器无法装软件或空间不够的家庭。

> **从 beta.3 或更早版本升级**　旧版内置 STUN 节点会暂停，避免自动扩大代理的监听范围。请在「节点管理」里逐个编辑，核对端口和防火墙后重新保存。NAS 原有的同端口手动规则要改为外部打洞端口 → 内部代理端口。Lucky 和固定地址节点无需迁移。

### 自己安装

连上家里的 Wi-Fi，选一台常开的设备安装。Linux 一键安装需要 systemd 和系统用户管理工具，OpenWrt 使用 procd。封闭式 NAS 可使用桥接到家庭网络、有独立局域网 IP 的 Linux 虚拟机。

- **已通过 SSH 登录设备**　展开第一项。NAS 如果使用普通管理员账号登录，先按系统说明切换到 root（支持 sudo 时可用 `sudo -i`），再粘贴命令。
- **从 Mac 或 Windows 直接安装**　适用于允许 root 通过 SSH 登录的设备。打开终端或 PowerShell，确认装有 OpenSSH，展开对应项复制命令。第一步默认建议网关地址，**装在 NAS 时请手动输入 NAS 的局域网 IP**，例如 `192.168.50.20`。首次连接核对 SSH 指纹，按提示输入目标设备密码。输入时不会显示字符。

优先选 GitHub，连不上再试第三方国内镜像。两条线路都会校验下载内容并自动匹配设备架构。再次运行同一命令可选择升级或修复。

<details>
<summary><strong>已通过 SSH 登录路由器或 NAS · OpenWrt / Linux（root）</strong></summary>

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
(g=$(route -n get default 2>/dev/null | awk '/gateway:/{print $2;exit}'); case "$g" in 10.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[01].*) ;; *) g= ;; esac; while :; do printf '%s%s > ' '安装向导 1/2 · 路由器或 NAS IP（默认网关，装在 NAS 请填 NAS 地址，q 退出）' "${g:+ [$g]}"; read -r h || exit; h=${h:-$g}; [ "$h" = q ] && exit 0; printf '%s\n' "$h" | awk -F. 'NF==4{for(i=1;i<=4;i++)if($i!~/^(0|[1-9][0-9]?[0-9]?)$/||$i>255)exit 1;exit !($1>0&&$1<224&&$1!=127)}{exit 1}' && break; echo '请输入有效的 IPv4 地址'; done; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo 197b300e3c7c83125c960ec0ded0e478ff505e7695862300491e7e484ff2e27a\ \ $f | sha256sum -c - && sh $f)')
```

**国内镜像 · ghproxy.net**

```sh
(g=$(route -n get default 2>/dev/null | awk '/gateway:/{print $2;exit}'); case "$g" in 10.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[01].*) ;; *) g= ;; esac; while :; do printf '%s%s > ' '安装向导 1/2 · 路由器或 NAS IP（默认网关，装在 NAS 请填 NAS 地址，q 退出）' "${g:+ [$g]}"; read -r h || exit; h=${h:-$g}; [ "$h" = q ] && exit 0; printf '%s\n' "$h" | awk -F. 'NF==4{for(i=1;i<=4;i++)if($i!~/^(0|[1-9][0-9]?[0-9]?)$/||$i>255)exit 1;exit !($1>0&&$1<224&&$1!=127)}{exit 1}' && break; echo '请输入有效的 IPv4 地址'; done; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://ghproxy.net/https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry-cn.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo e6e4188480c2cd9b84a68a936c8168f548fc7caf8f6a87757304b248d6df10d5\ \ $f | sha256sum -c - && sh $f --cn)')
```

</details>

<details>
<summary><strong>Windows · PowerShell</strong></summary>

**GitHub**

```powershell
& { $g = try { (Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop | Sort-Object { [int]$_.RouteMetric + [int]$_.InterfaceMetric } | Select-Object -First 1).NextHop } catch { '' }; if ($g -notmatch '^(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))\.') { $g='' }; $p='安装向导 1/2 · 路由器或 NAS IP（默认网关，装在 NAS 请填 NAS 地址，q 退出）'; if ($g) { $p+=" [$g]" }; while ($true) { $h=(Read-Host $p).Trim(); if ($h -eq 'q') { return }; if (!$h) { $h=$g }; $a=$h -as [ipaddress]; if ($a -and $a.IPAddressToString -eq $h -and $a.AddressFamily -eq 'InterNetwork' -and $a.GetAddressBytes()[0] -notin 0,127 -and $a.GetAddressBytes()[0] -lt 224) { break }; Write-Host '请输入有效的 IPv4 地址' }; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo 197b300e3c7c83125c960ec0ded0e478ff505e7695862300491e7e484ff2e27a\ \ $f | sha256sum -c - && sh $f)' }
```

**国内镜像 · ghproxy.net**

```powershell
& { $g = try { (Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop | Sort-Object { [int]$_.RouteMetric + [int]$_.InterfaceMetric } | Select-Object -First 1).NextHop } catch { '' }; if ($g -notmatch '^(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))\.') { $g='' }; $p='安装向导 1/2 · 路由器或 NAS IP（默认网关，装在 NAS 请填 NAS 地址，q 退出）'; if ($g) { $p+=" [$g]" }; while ($true) { $h=(Read-Host $p).Trim(); if ($h -eq 'q') { return }; if (!$h) { $h=$g }; $a=$h -as [ipaddress]; if ($a -and $a.IPAddressToString -eq $h -and $a.AddressFamily -eq 'InterNetwork' -and $a.GetAddressBytes()[0] -notin 0,127 -and $a.GetAddressBytes()[0] -lt 224) { break }; Write-Host '请输入有效的 IPv4 地址' }; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://ghproxy.net/https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry-cn.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo e6e4188480c2cd9b84a68a936c8168f548fc7caf8f6a87757304b248d6df10d5\ \ $f | sha256sum -c - && sh $f --cn)' }
```

</details>


**装好后直接打开浏览器。** 手机或电脑连上家里的 Wi-Fi，输入安装完成时显示的完整地址，例如 `https://192.168.1.1:8788`。装在 NAS 上就用 NAS 地址，例如 `https://192.168.50.20:8788`。首次访问会提示自签名证书，请核对证书 SHA-256 指纹与安装界面是否一致，再输入安装时显示的管理密钥。建议将地址加入书签，把密钥保存在密码管理器。

端口被占用时会换用备用端口，以安装界面显示的地址为准。不要把管理页转发到公网。也可以留在命令行里完成配置。两条线路都无法下载时，请使用下方离线安装方法。

### SS 已占用 8000，打洞填什么？

**保留 SS 的 8000，给打洞选另一个空闲端口，例如 10000。** 不要把同一个端口同时交给 SS 和打洞程序。GoHomeEasy 只发起 STUN 探测、保活和地址上报，TCP 和 UDP 的业务流量都由路由器或 Linux 内核直接交给代理。

| 安装位置 | 路由器应有的规则 |
| --- | --- |
| 主路由器，已有 SS | TCP 10000 → 路由器本机 8000 |
| NAS，已有 SS | TCP 10000 → NAS 地址的 8000 |
| 使用默认托管 SS | TCP 18001 → 安装设备的 28001 |

**装在 OpenWrt 主路由器上**，打开网页向导，确认「GoHomeEasy 装在哪里？」选中「OpenWrt 主路由器 · 自动管理防火墙」。核对端口并保存，等节点显示「防火墙已同步」，就可以关掉手机 Wi-Fi 测试了。命令行向导也能完成相同设置。自动模式适用于使用标准 `wan` 区域的内置 TCP 或 UDP 打洞。

**已经有转发规则？** 选「主路由器 · 手动或已有转发规则」。升级不会接管已有节点。自动模式下，换端口、改协议、切回手动、删除节点或用安装脚本卸载，都会清理本程序创建且未被改动的旧规则。你自己添加或改过的规则、beta.4 未标记的规则会保留。遇到冲突可换个空闲打洞端口。其他 Linux 路由器请看[内核转发说明](docs/REFERENCE_CN.md#主路由器的内核重定向)。

代理需要启用认证并监听能接收入站连接的地址，只监听 `127.0.0.1` 无法接收这种转发。托管 sing-box 监听所有 IPv4 接口，请检查防火墙，只允许所需的转发流量，不要额外向公网直接开放代理原端口。

### 装在 NAS 上，路由器怎么设置？

先在路由器里给 NAS 固定一个局域网地址（常见名称是「DHCP 地址保留」）。在命令行或网页向导里选「内置 TCP 穿透」，然后在「GoHomeEasy 装在哪里？」选择一种方式。建议第一次用托管 SS。

| 选择 | 你需要做什么 |
| --- | --- |
| **NAS / 内网 Linux · UPnP 自动转发** | 如果路由器已允许 NAS 用 UPnP，保存节点后等候「UPnP 已确认」。程序会自动续期，正常停机或删除节点时会尝试撤销。如果自动申请失败，编辑原节点，改选手动转发。 |
| **NAS / 内网 Linux · 手动端口转发** | 打开路由器的「端口转发」「虚拟服务器」或「NAT 映射」。按向导显示的值添加一条规则，保存后再确认节点。无需打开 UPnP。 |

例如，NAS 地址是 `192.168.50.20`，第一个节点使用默认设置，路由器里只填这一条。

| 协议 | 外部端口（WAN） | 内部 IP | 内部端口（LAN） |
| --- | --- | --- | --- |
| TCP | 18001 | 192.168.50.20 | 28001 |

NAS 防火墙要允许转发到代理端口的流量，默认是 TCP 28001。外部端口填打洞端口，内部端口填实际代理端口。每个节点使用不同的打洞端口，UDP 节点只转发 UDP。**不要转发 SSH、管理页或文件共享端口，也不要开启 DMZ。** 删除节点或更换端口时，记得删除旧的手动规则。

路由器把连接交给 NAS，NAS 再通过 STUN 获取宽带对外的实际地址和端口并自动上报。公网端口可能与 18001 不同，无需照着改手动规则。「已映射」只说明拿到了地址，手动规则需要自己核对。关掉手机 Wi-Fi，刷新订阅并访问 NAS 的内网地址。仍然不通时检查光猫是否也在做路由，以及下方的 NAT4 说明。

两条线路都无法访问时，可在 Mac 或 Linux 电脑上进入离线包的 Linux 目录，运行 `sh install-router.sh`。输入安装设备的 IP，NAS 需要手动填入。若不能直接以 root 登录，请把 Linux 目录传到目标设备，再在该目录以 root 运行 `sh install-linux.sh`。
