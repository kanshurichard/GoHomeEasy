# GoHomeEasy · 没有公网 IP，也能直连回家

**GoHomeEasy 专为家里没有公网 IPv4 的用户设计。** 出门后，你可以用手机或电脑连回家中局域网，打开 NAS 看电影、取文件，或访问家里的其他设备。在家用 `192.168.50.20` 访问 NAS，出门后也用同一个地址。

默认方案用 **Shadowsocks（SS）通过 IPv4 和 TCP 直连**，可以避开针对 UDP 的限速，不要求外面的网络支持 IPv6。打洞成功后，照片、视频和文件直接从家里传到你的设备，云端只负责更新订阅。

[English](README.md) · [一键安装（AI 辅助或自己安装）](#一键安装) · [详细设置和旧版迁移](docs/REFERENCE_CN.md)

> **家里已经有公网 IPv4？** 只要外网能连入一个固定端口，用路由器的动态域名（DDNS）跟踪变化的 IP，再把这个端口指向有身份验证的 VPN 或代理服务，就能连回家，**无需安装 GoHomeEasy**。如果公网 IP 固定，连 DDNS 也可以省掉。不要直接开放 NAS 或路由器的管理页面。

**[下载离线演示](https://github.com/kanshurichard/GoHomeEasy/releases/download/v2.0.0-beta.6/GoHomeEasy-preview.zip)**，解压后用 Chrome 打开 `GoHomeEasy.html`，可在网页后台和命令行之间切换。演示使用模拟数据，无需连接路由器。请勿输入真实密码或密钥。

## 一键安装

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

<!-- install:start -->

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

<!-- install:end -->

**装好后直接打开浏览器。** 手机或电脑连上家里的 Wi-Fi，输入安装完成时显示的完整地址，例如 `https://192.168.1.1:8788`。装在 NAS 上就用 NAS 地址，例如 `https://192.168.50.20:8788`。首次访问会提示自签名证书，请核对证书 SHA-256 指纹与安装界面是否一致，再输入安装时显示的管理密钥。建议将地址加入书签，把密钥保存在密码管理器。

端口被占用时会换用备用端口，以安装界面显示的地址为准。不要把管理页转发到公网。也可以留在命令行里完成配置。两条线路都无法下载时，请使用下方离线安装方法。

### SS 已占用 8000，打洞填什么？

**保留 SS 的 8000，给打洞选另一个空闲端口，例如 10000。** 不要把同一个端口同时交给 SS 和打洞程序。GoHomeEasy 只发起 STUN 探测、保活和地址上报，TCP 和 UDP 的业务流量都由路由器或 Linux 内核直接交给代理。

| 安装位置 | 路由器应有的规则 |
| --- | --- |
| 主路由器，已有 SS | TCP 10000 → 路由器本机 8000 |
| NAS，已有 SS | TCP 10000 → NAS 地址的 8000 |
| 使用默认托管 SS | TCP 18001 → 安装设备的 28001 |

**装在 OpenWrt 主路由器上**，首次配置时在「设备设置」选「家里的主路由器」和「OpenWrt 自动管理」。以后新增节点会沿用这个选择。核对端口并保存，等节点显示「防火墙已同步」，就可以关掉手机 Wi-Fi 测试了。命令行向导也能完成相同设置。自动模式适用于使用标准 `wan` 区域的内置 TCP 或 UDP 打洞。

**已经有转发规则？** 在「设备设置」选「手动转发或沿用已有规则」。升级不会接管已有节点。自动模式下，换端口、改协议、切回手动、删除节点或用安装脚本卸载，都会清理本程序创建且未被改动的旧规则。你自己添加或改过的规则、beta.4 未标记的规则会保留。遇到冲突可换个空闲打洞端口。其他 Linux 路由器请看[内核转发说明](docs/REFERENCE_CN.md#主路由器的内核重定向)。

代理需要启用认证并监听能接收入站连接的地址，只监听 `127.0.0.1` 无法接收这种转发。托管 sing-box 监听所有 IPv4 接口，请检查防火墙，只允许所需的转发流量，不要额外向公网直接开放代理原端口。

### 装在 NAS 上，路由器怎么设置？

先在路由器里给 NAS 固定一个局域网地址（常见名称是「DHCP 地址保留」）。在「设备设置」选择「NAS 或其他内网 Linux 设备」，再选下面一种转发方式。添加节点时建议先用默认的 SS 和内置 TCP 穿透。

| 选择 | 你需要做什么 |
| --- | --- |
| **通过 UPnP 自动申请** | 如果路由器已允许 NAS 用 UPnP，保存节点后等候「UPnP 已确认」。程序会自动续期，正常停机或删除节点时会尝试撤销。如果自动申请失败，回到「设备设置」改选手动转发。 |
| **我在路由器上手动设置** | 打开路由器的「端口转发」「虚拟服务器」或「NAT 映射」。按向导显示的值添加一条规则，保存后再确认节点。无需打开 UPnP。 |

例如，NAS 地址是 `192.168.50.20`，第一个节点使用默认设置，路由器里只填这一条。

| 协议 | 外部端口（WAN） | 内部 IP | 内部端口（LAN） |
| --- | --- | --- | --- |
| TCP | 18001 | 192.168.50.20 | 28001 |

NAS 防火墙要允许转发到代理端口的流量，默认是 TCP 28001。外部端口填打洞端口，内部端口填实际代理端口。每个节点使用不同的打洞端口，UDP 节点只转发 UDP。**不要转发 SSH、管理页或文件共享端口，也不要开启 DMZ。** 删除节点或更换端口时，记得删除旧的手动规则。

路由器把连接交给 NAS，NAS 再通过 STUN 获取宽带对外的实际地址和端口并自动上报。公网端口可能与 18001 不同，无需照着改手动规则。「已映射」只说明拿到了地址，手动规则需要自己核对。关掉手机 Wi-Fi，刷新订阅并访问 NAS 的内网地址。仍然不通时检查光猫是否也在做路由，以及下方的 NAT4 说明。

## 没有公网 IP，为什么还能直连？

家里的路由器或 NAS 主动向外发起连接，尝试在运营商的网络上打通一个临时入口，俗称「打洞」。入口的地址或端口变了，GoHomeEasy 会自动更新订阅。你在手机上刷新订阅，就能找到新的入口。

**家里测出 NAT1、NAT2 或 NAT3，都可以先试直连。** 这三类网络在家庭宽带中很常见，项目作者在这三类网络下都成功打过洞。不清楚自己是哪一种也没关系，按下面的步骤配置后，关掉手机 Wi-Fi 试一下就知道了。

**如果测出 NAT4**，路由器访问不同目标时，对外显示的端口可能不同，手机就用不了刚才探测到的入口。先排除防火墙改写端口或多条宽带切换造成的误判。菜单 **6 → 2** 检测的是 UDP，即使确认这条 UDP 线路无法这样直连，默认的 TCP 方案仍可单独实测。

## GoHomeEasy 能解决哪些回家难题？

| 在外面遇到的问题 | 用 GoHomeEasy 怎么解决 |
| --- | --- |
| **明明显示直连，看视频却一直卡。** [Tailscale](https://tailscale.com/docs/reference/connection-types) 和 [ZeroTier](https://docs.zerotier.com/relay/) 通常通过 UDP 直连。有些宽带对 UDP [限速很重（QoS）](https://mao.fan/article/516)，直连失败时还可能改走中转。 | **改用 TCP 直连。** 快速配置默认让 SS 走 TCP，访问 NAS 网页和下载文件时可以避开这类限速。实际速度仍取决于家里的上传带宽和沿途网络。 |
| **家里有 IPv6，到了公司或酒店却连不上。** 外面的 Wi-Fi 可能只提供 IPv4，无法直接访问家里的 IPv6 地址。 | **用 IPv4 打洞。** 只要打洞成功，手机连上只有 IPv4 的网络也能回家，无需两边都有 IPv6。 |
| **下载 NAS 里的大文件，中转服务器带宽不够，流量费又高。** 有些方案需要把所有回家流量都交给一台外部服务器转发。 | **文件和视频直接从家里传到手机。** 云端只负责保存和分发订阅。比如从 NAS 下载一个 10 GB 的文件，这 10 GB 不经过订阅服务，也不用为它租一台大带宽服务器。 |

**第一次用，推荐 SS + 托管 sing-box。** 快速配置会自动安装代理服务并生成密码，不用买域名或申请证书。安装设备需要一直开机。若使用云端订阅，请保护好云端账号和订阅链接，它们能访问节点凭据。

## 我该选哪条路？

| 你现在的情况 | 建议 |
| --- | --- |
| 只有家用宽带和一台 OpenWrt 路由器 | 按下方 1～4 步操作，用内置穿透 |
| 路由器没有 SSH 或空间不足 | [装到 NAS 或常开的 Linux 设备](#装在-nas-上路由器怎么设置)，在路由器上自动或手动转发 |
| Lucky 已经打洞成功 | 保留原规则。在向导中选 Lucky，按提示接入 |
| 家里已经有 SS 服务 | 在向导中选「我已经有 SS 服务」或「已有代理」，填写现有密码、加密方式和端口，省去下载 sing-box |
| 已经能从公网通过固定端口连回家 | 直接用现有 VPN 或代理即可。只有想统一管理多个节点时，才需要本项目的「固定地址」功能 |
| 只想继续用旧版 Lucky 直接通知云端 | 无需安装路由器后端。[沿用旧配置](docs/REFERENCE_CN.md#云端与旧版迁移) |

<a id="安装到路由器"></a>

## 1　安装到家里的路由器或 NAS

先在家里连上 Wi-Fi，确认能打开 NAS，记下它的地址。准备一台可以通过 SSH 登录的 OpenWrt 或 Linux 设备。登录账户需要 root 权限。

**路由器空间小，怎么选？**

| 家里的情况 | 建议 |
| --- | --- |
| 已有 SS 等代理服务 | 选「已有代理」，只安装 GoHomeEasy，主程序约 9～11 MiB |
| 系统已装 sing-box，希望自动配置节点 | 在「设备设置」的「sing-box 安装来源」选「复用系统已安装的 sing-box」，不会再下载一份。注意避开已有端口 |
| 需要自动安装 sing-box | 首次建议有约 100 MiB 可用空间。安装后通常共占约 73～84 MiB。升级时要能再放一个新核心，建议当时还有约 85 MiB 可用 |

以上是四种常见架构的文件大小估算。多节点共用同一个核心，下载时边接收边解压。详见[分架构实测](docs/REFERENCE_CN.md#space)。

**离线安装**　如果安装设备无法访问两个下载源，解压完整的安装包，在 Mac 或 Linux 终端进入解压出的 Linux 目录，执行下面一行，再按提示确认路由器或 NAS 的 IP。

```sh
sh install-router.sh
```

第一次连接请核对设备指纹，按提示输入目标设备密码。脚本自动选好 CPU 架构，只把需要的文件传到目标设备。首次安装会自动打开中文配置向导。以后通过 SSH 登录安装设备，运行 `gohomeeasy` 即可再次打开，命令名未被占用时也可用 `ghe`。

**已经把安装包放在路由器或 NAS 上？** 进入 Linux 目录执行 `sh install-linux.sh`。也可以只上传 install-linux.sh，先运行 `sh install-linux.sh --print`，再把它显示的压缩包和 SHA256SUMS 放到同一目录。再次执行安装脚本可以选择升级、修复或卸载。卸载默认保留配置和密钥。

## 2　建立回家节点

**命令行和网页任选一个。** 首次运行 `gohomeeasy` 或首次登录网页，都会从向导开始。可以中途暂停，已保存的节点在两边通用。用 `gohomeeasy wizard`、菜单 **9** 或网页「配置向导」继续。已有节点的老用户会直接进入管理页。

**网页登录**　直接访问安装时显示的 HTTPS 地址。忘记地址或管理密钥时，可在安装设备的菜单 **8 → 1** 找回。管理密钥只用于这个后台，请勿输入设备的 root 密码。

1. **设备设置**　选安装程序的设备和端口转发方式。以后到网页「设备设置」或菜单 **3 → 1** 修改。已有不同规则的旧节点会保持原样，确认统一应用后才会修改。安装来源和版本更新在菜单 **3 → 2**。
2. **家庭节点**　没有代理就用默认的 SS 和内置 TCP 穿透。下载 sing-box 默认走 GitHub，下载慢可改用国内第三方镜像。两条线路都按设备架构选包并校验官方摘要。
3. **检查状态**　核对端口再保存。首次下载需要时间。「已映射」表示拿到了外部地址。可以继续配置订阅，最后用手机流量验证。需要排查时，在菜单 **6** 或网页「NAT 检测」查看结果。

**已经用 Lucky 的用户**，让 Lucky 使用独立打洞端口，在路由器上把这个端口转到实际代理端口。如果原来的规则已经能用，请保留。选 **5 → 3**，复制通知地址、请求头和请求体到同一台设备的 Lucky，触发一次通知。看到「等待 Lucky」说明还没收到通知。若 Lucky 已给原 SS 服务做穿透，请选择已有代理服务，避免两套程序占同一端口。

**安全提醒**　不要把 NAS 登录页面、SSH、路由器管理端口或 GoHomeEasy 后台直接开放到公网。穿透只指向需要密码的代理服务。程序不会替你关闭防火墙。只有选用 UPnP 时，才会向家庭网关申请临时转发。

## 3　让手机在外面找到家

**在中国大陆用，优先选 AWS 新加坡。两端都在大陆以外，优先选 Cloudflare。** 选一家就够了。安装设备要能上报，手机关掉 Wi-Fi 后也要能刷新订阅。选择云端只影响订阅更新，家里的视频不会绕到新加坡。

| 你的情况 | 向导第 3 步怎么选 |
| --- | --- |
| 家里或手机常在中国大陆，没有自己的域名 | **AWS 新加坡**（`ap-southeast-1`）。大陆网络访问 `workers.dev` 可能不稳定。新注册且没有部署密钥，建议选 **AWS 控制台模板** |
| 两端都在大陆以外，能用 `workers.dev`，想少做几步 | **Cloudflare**。准备 Account ID 和一个短期 API Token 即可 |
| 在大陆已有托管在 Cloudflare 的域名，会配置路由 | 可以用 Worker 绑定自己的域名。确认两端可访问后，选「已有云端」填写自定义 HTTPS 地址 |
| 已有可正常更新的 GoHomeEasy 云端 | 直接接入，避免重复开通。旧版先看[迁移说明](docs/REFERENCE_CN.md) |

**还没有账号？** 打开[从注册到第一次同步](docs/CLOUD.md)，按自己选的路线操作。两家都提供默认网址，无需另买域名。没有云端也能暂时保存本机配置，以后再补。

- [AWS 注册和控制台模板](docs/CLOUD.md#aws)适合第一次使用 AWS 的人。[已有部署权限](docs/CLOUD.md#aws-keys)可让向导全自动创建，也可用菜单 **4 → 6**。
- [注册 Cloudflare 和创建令牌](docs/CLOUD.md#cf)后可直接在向导里开通，也可用菜单 **4 → 5**。

自动部署前会列出资源及费用提醒。确认后会创建资源，验证读取权限，通过后再同步可用节点和代理凭据。部署凭据不会写入配置。**开通失败先核对同名资源，避免重复计费。** 已在向导中连接的用户可直接跳到第 4 步。

### 已有云端或希望手动配置

已有 GoHomeEasy 云端的用户，直接选择 **4 → 1** 接入。手动新建时，在安装设备的菜单选 **4 → 4** 生成两把密钥，保存在密码管理器。第一把 `SECRET_KEY` 给家里的安装设备更新地址，第二把 `READ_KEY` 给手机读取订阅。请勿把两者填成一样。

### 方案 A　AWS Lambda（中国大陆首选新加坡）

1. 在同一区域创建 DynamoDB 表 `Subscription`，分区键为字符串 `id`。
2. 创建 Node.js 24.x 的 Lambda，把 [GoHomeEasy_AWS_Clash.js](GoHomeEasy_AWS_Clash.js) 粘贴到 index.mjs，处理器为 `index.handler`。
3. 添加环境变量 `SECRET_KEY`、`READ_KEY` 和 `TABLE_NAME=Subscription`。给执行角色授予这张表的 GetItem 和 UpdateItem 权限。
4. 部署并添加 [API Gateway HTTP API](https://docs.aws.amazon.com/lambda/latest/dg/services-apigateway.html)，让同一路径接收 GET 和 POST。脚本用上面的密钥验证请求。复制完整 HTTPS 地址，保留路径。

### 方案 B　Cloudflare Workers（大陆以外首选）

1. 登录 [Cloudflare 控制台](https://dash.cloudflare.com/)，创建一个 KV 存储空间，名称可以叫 GoHomeEasy。
2. 新建 Worker，打开代码编辑器，粘贴安装包里的 [GoHomeEasy_CF_Clash.js](GoHomeEasy_CF_Clash.js) 全部内容，部署。
3. 在这个 Worker 上添加 [KV 绑定](https://developers.cloudflare.com/kv/concepts/kv-bindings/)，变量名填写 `KV_NAMESPACE`，选中第一步的空间。
4. 在 Worker 设置里添加两个[机密变量](https://developers.cloudflare.com/workers/configuration/secrets/)，名称分别为 `SECRET_KEY` 和 `READ_KEY`，粘贴刚才对应的值。部署后复制平台给你的 [HTTPS 地址](https://developers.cloudflare.com/workers/configuration/routing/workers-dev/)。

### 连接路由器或 NAS

选 **4 → 1**，填写你自己的云端地址和第一把密钥。确认后等待主菜单显示「已同步 1 个节点」。如果显示 0 个，先回到第 2 步检查节点。首次直接用浏览器打开云端网址看到 403，通常是因为没有带读取密钥。

## 4　手机关掉 Wi-Fi，试着打开 NAS

1. 在向导最后一步生成私密链接和二维码。用手机应用内的「扫码添加订阅」扫描，或粘贴完整链接。二维码和链接都能读取代理凭据，请勿转发。也可从菜单 **5 → 1**、网页「订阅与 Lucky」重新获取。自动部署已保存读取密钥，手动部署若有提示，填写 `READ_KEY`。
2. **默认使用 Clash / Mihomo 代理集合。** 在支持代理集合的客户端新增 HTTP 来源，粘贴链接并刷新。这个 YAML 提供 `proxies` 节点列表，继续用你现有的分流规则。SS、Trojan、VLESS、VMess 和 Hysteria2 可以放在同一订阅里，具体支持取决于客户端内核。使用 Shadowrocket 等习惯导入通用链接的客户端，可改选 Base64。需要逐条导入时选明文列表。
3. 关闭手机 Wi-Fi，选中回家节点并启用代理。先用手机流量打开第 1 步记下的 NAS 地址。**能看到家里的登录页就完成了。**
4. 建议只让访问家里的流量走这个节点。例如家里设备都在 `192.168.50.x`，子网掩码为 `255.255.255.0`，就把 `IP-CIDR,192.168.50.0/24` 指向回家节点，放在本地直连规则之前。请换成自家的网段。

## 连不上时先看这里

| 现象 | 下一步 |
| --- | --- |
| 不知道哪一步有问题 | 菜单 **6 → 1** 做本机检查。它不会打印密码或订阅内容 |
| 打洞提示端口已占用 | 保留 SS 端口，换一个空闲打洞端口，自动模式会同步修改转发规则，手动模式请自行调整。Lucky 与内置 STUN 不要同时使用同一个打洞端口 |
| 一直在下载、未运行 | 选 **3** 换下载源，检查剩余空间、系统时间和网络。代理已装好时可直接使用已有服务 |
| 拿不到外部地址 | 菜单 **6 → 2** 测 NAT。NAT1～NAT3 可以先试穿透，已有 Lucky 成功经验就继续用 Lucky。超时可换一个检测服务器 |
| 提示 NAT4 | 当前这条 UDP 线路无法靠固定映射穿透。先检查本机防火墙有没有改写端口，多条宽带先固定一条复测。不要关闭整个防火墙。确认后可考虑公网 IPv6、端口映射或可信中继 |
| 手机订阅空白或 403 | 检查「已同步」数量、手机是否能访问云端、是否用了 READ_KEY。刚更新过可稍后再刷新 |
| 能刷新订阅，打不开 NAS | 先在家中确认 NAS 地址和端口。再用移动网络测试，核对穿透端口、代理权限和手机分流。外面的 Wi-Fi 和家里网段相同时先切换到手机流量 |
| 想换协议 | 没有域名优先 SS。已有证书、确实需要其他协议时，再考虑 Trojan、VLESS 或 Hysteria2。[协议与参数](docs/REFERENCE_CN.md#协议与-cli) |

管理页打不开时，先确认手机与安装设备在同一家庭网段，地址带有 `https://` 和正确端口。访客 Wi-Fi 可能会隔离设备。查看[局域网管理排查](docs/REFERENCE_CN.md#lan)。
