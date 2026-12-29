# GoHomeEasy

[English](../README.md) · 中文

GoHomeEasy 面向没有公网 IPv4、希望从外面直连家中局域网的用户。已有可从公网访问的固定端口时，用动态域名（DDNS）和经过身份验证的 VPN 或代理即可，无需本项目。支持 OpenWrt、常见 Linux、Cloudflare Workers 和 AWS Lambda。可以让 GoHomeEasy 自动安装、运行和更新 **sing-box 服务端**，也可以继续使用已有的 PassWall2、sing-box 或其他已开启认证的代理。

| 家里的网络 | 选择 |
| --- | --- |
| 已有 Lucky，只想升级订阅 | 直接看下文「云端与旧版迁移」，无需安装路由器后端 |
| 希望去掉 Lucky | 在路由器安装并添加内置 STUN 节点，遇到问题再测 NAT |
| 公网固定端口已可用，但希望统一管理多条线路 | 可将现有入口作为固定地址节点加入订阅 |
| 想集中管理多条线路 | 一台后端最多管理 64 个节点，可混用三种来源 |

## 安装与登录

首次运行 `gohomeeasy` 和首次网页登录默认进入向导。已有配置可用 `gohomeeasy wizard`、菜单 9 或网页「配置向导」继续。非交互子命令不触发向导。中国大陆优先试 AWS 新加坡，其他地区优先用 Cloudflare。详见[账号注册与凭据指南](CLOUD.md)。

**自动选包** · 如果设备空间充足，将完整 Linux 目录放在设备的私有目录中，进入目录运行 `sh install-linux.sh` 即可自动识别架构、核对 SHA256SUMS 并安装。空间紧张时只复制 install-linux.sh，运行 `sh install-linux.sh --print` 查看需要的文件名，再复制对应压缩包和 SHA256SUMS，运行安装脚本。请从可信来源获取安装脚本和校验清单。安装完成后记下网页地址、指纹和管理密钥，跳至第 3 步。也可以按下面的步骤手动选包。

1. 在路由器上运行 `uname -m`。常用对应关系为 x86_64 → amd64、aarch64 → arm64、armv7l → armv7、armv6l → armv6、i686 → 386。MIPS 需查看固件架构，`mipsel` 选 mipsle，大端选 mips。安装包采用静态编译，ARM 32 位和 MIPS 使用软浮点。请先确认闪存空间、系统时间和 HTTPS 根证书。
2. 校验 SHA256SUMS，把匹配的 tar.gz 复制到设备的私有临时目录。以下用 amd64 举例，以 root 身份执行。

```sh
tar xzf gohomeeasy-linux-amd64.tar.gz
cd gohomeeasy-linux-amd64
./gohomeeasy nat
GHE_MANAGE_LAN=1 sh install.sh
GHE_WELCOME=1 gohomeeasy menu
```

脚本会安装并启动服务、启用开机启动，更新时保留配置。OpenWrt 使用 procd，其他常见发行版使用 systemd。安装器创建独立的低权限账号 gohomeeasy。若系统缺少创建账号的工具且无法使用 OpenWrt 内置函数，安装会中止，请先创建同名的无登录权限账号。没有服务管理器时可直接运行 `./gohomeeasy init` 和 `./gohomeeasy serve`，也可在子命令前加 `-config /私有目录/config.json`。

<a id="lan"></a>
### 在家里打开管理页

3. 同一局域网内，用手机或电脑直接打开安装时显示的地址，例如 `https://192.168.1.1:8788`。首次访问时，在浏览器证书详情核对 SHA-256 指纹。指纹不符就停止登录，回到安装终端或路由器菜单 8 核实。管理密钥与路由器密码不同。
4. 登录后自动进入首次向导。管理密钥只在当前页面使用，刷新后需重新登录。不要在访客网络、公共网络或不可信设备上登录，不要把页面通过端口转发或反向代理发布到公网。

交互安装优先采用本次 SSH 连接对应的家庭 IPv4 地址，或 OpenWrt 的 br-lan。在无法可靠确定地址时保留本机模式。仅同一子网能通过 HTTPS 访问。管理端口首选 8788，冲突时从 18788 开始选择偶数备用端口。订阅和 Lucky 通知仍只在回环地址提供，首选 8787，冲突时从 18787 开始选择奇数备用端口。以菜单 8 的实际端口为准。端口变化后请更新旧的 Lucky 通知地址。

高级选项　`--no-menu` 全新安装默认只开放本机入口。路由器更换 IP 后，可在设备本地运行 `gohomeeasy web auto` 或指定 `gohomeeasy web 192.168.1.1`，换成实际家庭地址。只要本机管理可用 `gohomeeasy web off`。修改后在菜单 7 重启服务。菜单 8 显示地址和证书指纹。请保护配置旁的 `.https.pem` 文件，它包含私钥。

## 不另装代理，使用托管 sing-box

1. 在「设备设置」的「sing-box 安装来源」选择 **GitHub 官方** 或 **国内加速镜像 ghproxy.net**，保存设置。镜像属于第三方，不保证在所有网络可用，不会擅自切换下载源。架构由服务端自动识别，和访问网页的电脑或手机无关。Linux 读取本机内核架构，ARM 兼顾指令集，MIPS 根据程序 ABI 判断位宽、大小端并使用软浮点。可用 `gohomeeasy platform` 单独确认。
2. 添加节点时选择「交给 sing-box 自动运行」。最简方案为 SS，使用默认加密方式，密码留空自动生成。保存内置 STUN 节点后，托管代理监听所有 IPv4 接口。打洞端口和代理端口必须不同，防火墙应禁止公网直接访问原代理端口。固定地址或 Lucky 托管节点会在所有 IPv4 接口监听 target 端口，请设置防火墙，确保 Lucky 指向此端口或已做对应映射。
3. 保存第一个托管节点后自动下载，后续启动优先使用已校验的缓存。配置通过标准输入交给核心，先检查再启动。页面及 status 显示状态，仅就绪的托管配置会加入订阅。多个托管节点共用一个核心，配置变动和升级可能短暂中断连接，错误配置会影响其他托管节点。删除最后一个托管节点后停止核心，保留缓存。
4. Trojan、Hysteria2、托管 VLESS 及启用 TLS 的 VMess 需提前将证书链和私钥放在配置目录，例如节点 ID 为 home 时使用 /etc/gohomeeasy/home.crt 和 /etc/gohomeeasy/home.key。私钥权限 0600，并让服务账号可读，sni 要匹配证书。留空 UUID 也会自动生成。托管 SS 仅允许支持的 AEAD 方法。持有节点凭据的设备可经路由器访问内网及互联网，请限制分发范围。

```sh
gohomeeasy platform
gohomeeasy box cn          # 使用国内加速镜像
gohomeeasy box github      # 或选 GitHub 官方，只需选择其中一条
gohomeeasy box cn manual   # 可选，初次安装以后手动更新
gohomeeasy box update      # 检查更新并重载
gohomeeasy status
```

CLI 也可以用下列 node.json 和 `gohomeeasy put < node.json` 启用托管服务，按实际网络选择 STUN 服务器。

```json
{"id":"home","name":"家里","managed":true,"type":"ss","mode":"tcp","bind":18001,"target":28001,"stun":"stun.nextcloud.com:3478"}
```

两条线路均从 [官方稳定版](https://github.com/SagerNet/sing-box/releases/latest) 获取元数据，使用 [GitHub 发布资产摘要](https://docs.github.com/en/rest/releases/assets) 校验 SHA-256，默认启动时和每 24 小时检查更新。GitHub API 不可用时，按随程序内置的 v1.14.11 清单校验，提示无法确认最新版，不会降级。镜像不提供校验依据。下载或校验失败不会替换已安装版本，候选版本启动失败会尝试用旧版恢复。核心位于配置目录下 sing-box/，下载时不再保存整份压缩包。小闪存路由可将整个配置目录放在持久且允许执行程序的外置存储，或使用已有代理。原版 sing-box 的许可证及源码见 [上游项目](https://github.com/SagerNet/sing-box)。

## NAT 检测和穿透

**先判断自己的线路。** [17NAS 2026 年 10 月的主动检测样本](https://17nas.com/nat-statistics.php?lang=zh-CN&period=2026-10)中，中国大陆 5,251 个样本里有 78.5% 在访问不同目标时保持同一个外部映射。这是 NAT1～NAT3 共有的特征。样本来自主动测试的访客，不能直接用作全国家宽占比或打洞成功率。项目作者用 Lucky 在 NAT1、NAT2、NAT3 下均有成功经验。


网页点击「开始检测」，也可无需服务使用 `gohomeeasy nat` 或 `gohomeeasy nat stun.miwifi.com:3478`。默认使用 stun.voipgate.com:3478。检测和 STUN 保活会向所选服务器暴露出口 IP 和端口，请使用可信服务器。检测使用 UDP/IPv4，适用于当前出口，不能据此推断 TCP、其他 WAN 或其他设备。网页实时显示日志，无需 WebSocket。

| 结果 | 怎么做 |
| --- | --- |
| NAT1 全锥型 | 可以尝试内置 STUN，最后用蜂窝网络验证 |
| NAT2 地址限制锥型、NAT3 端口限制锥型 | 可以尝试。过滤可能阻止外部主动连接，有时需要双方配合打洞，本工具没有远端协商客户端 |
| NAT4 对称型 | 当前 UDP 路径无法靠本工具的固定 STUN 映射穿透。先排除本地改写，再考虑公网 IPv6、端口映射或可信中继 |
| 疑似假 NAT4、未确定 | 检查本机防火墙、SNAT 端口随机化、多 WAN 策略和上级路由。固定同一出口、换支持行为检测的服务器复测。不要关闭防火墙 |

按 [RFC 5780 §4](https://www.rfc-editor.org/rfc/rfc5780.html#section-4) 先测试换源回包，再用同一 UDP 套接字检查两个地址和两个端口。仅当同一公网 IP 下目标相关的端口变化可重复时才判断 NAT4。超时、无备用地址、切换公网 IP 或映射漂移会保留不确定性。换源超时且直接复测成功时可能显示 NAT3，入站防火墙也会造成这一现象。程序尝试只读检查 /proc/net/nf_conntrack 中本次流的源地址改写，表不可读时会提示，不能据此断言运营商 NAT 类型。诊断结果不会全局禁用其他节点。

- **内置 STUN** 每个节点独占一个空闲源端口 `bind`，使用同协议的 STUN 服务器，每 20 秒保活，失败重试，地址变化时更新订阅。代理独占 `target`。GoHomeEasy 不接收代理连接或复制用户数据，不提供软件转发回退。
- **安全边界** 使用开启认证的代理。直接转发要求代理能接收外部接口的入站连接，不能只监听回环地址。限制防火墙入站规则，禁止直接开放 SSH、文件共享和管理服务。确认外部转发没有绕过代理认证。
- **Lucky** 选择 Lucky 通知并保存，到「订阅与 Lucky」复制请求头和请求体。Lucky 与后端在同一网络命名空间时，POST 到 `http://127.0.0.1:8787/`，请求体只需 `{"id":"home1","ip":"#{ip}","port":"#{port}"}`。未收到通知前不加入订阅。也兼容下文旧格式。
- **固定地址** 填域名或 IP 和外部可达端口。订阅支持 IPv6 字面地址。所有模式都需要在外网验证，获取映射不保证能连入。

### 主路由器的内核重定向

以已有 SS 监听 8000、打洞用 10000 为例，保存内置 TCP 节点，设 `bind=10000`、`target=8000`。当路由器与代理在同一台设备上，在 WAN 区域配置本机重定向，保留正常的 STUN 回包。不要额外起一个监听 10000 的转发进程。

- **OpenWrt 自动管理**　在网页「设备设置」或菜单 **3 → 1** 选择主路由器和 OpenWrt 自动管理，也可在节点 JSON 中加入 `"forward":"openwrt"`。入口为 IPv4 的 `wan` 区域。安装脚本用 procd 启动独立的防火墙服务，网页进程以普通账号运行。只有对应规则同步后才允许上报节点。托管代理要先在目标端口启动。自备代理请自行核实监听地址、端口和认证。
- **修改和撤销**　更换端口、切换协议、改回手动、删除节点或用安装脚本卸载时会清理本机创建且内容未变的规则。只停止进程会保留持久规则。命令行可运行 `gohomeeasy redirect home1` 预览，追加 `--apply` 启用自动管理，追加 `--remove` 切回手动。请将 home1 换为节点 ID，用 `gohomeeasy status` 核对。手动模式需自行提供有效转发。
- **没有同步成功**　先在 OpenWrt 保存或撤销你自己待提交的更改，等待自动重试。旧版未标记、被编辑过或无法确认归属的规则都会保留，可能依然对外开放。请核对「网络 → 防火墙 → 端口转发」。同名规则冲突时可沿用手动模式。其他区域名请手动配置。不要删除或分享归属密钥 `/etc/gohomeeasy-fw.key`。如果卸载提示清理失败，请排除冲突后重新卸载。
- **其他 Linux**　`gohomeeasy redirect home1 --nft eth0` 生成独立的 IPv4 nftables 表，替换为实际 WAN 接口。核对输出，保存到私有文件后以 root 用 `nft -c -f 文件名` 检查、`nft -f 文件名` 加载，并按发行版方式持久化。不会放开 INPUT，需要现有防火墙允许重定向后的流量。撤销时只用 `nft delete table ip 表名` 删除这条命令生成的专用表。
- **从 beta.3 或更早版本升级**　原内置穿透节点不再做软件转发。升级后检查监听范围和防火墙，编辑并保存节点或用完整节点 JSON 重新执行 `put`。保存时记录 `direct:true`，再启用打洞。单独创建的系统转发规则在停机、换端口和卸载时都需自行清理。

### NAS 或内网 Linux 设备

网页「设备设置」或菜单 **3 → 1** 统一选择 NAS 和转发方式。确认保存会更新现有内置穿透节点，保留 Lucky 和固定地址节点。用 `put` 新增节点时省略 `forward` 会沿用设备设置，未设置时默认主路由器手动转发。编辑时省略则保留原有转发方式。脚本仍可显式设置 `manual`、`upnp`、`openwrt` 或 `router`（主路由器手动转发）。以下是一个新的托管 SS 节点示例，执行前先确认 ID 未使用。

```sh
gohomeeasy put <<'JSON'
{"id":"nas1","name":"家中 NAS","managed":true,"type":"ss","mode":"tcp","forward":"manual","bind":18001,"target":28001,"stun":"stun.nextcloud.com:3478"}
JSON
gohomeeasy status
```

- `manual` 需要先在家庭网关转发同协议的外部 `bind` 到 NAS 的代理端口 `target`，如 TCP 18001 → NAS 局域网 IP 的 TCP 28001。旧版同端口规则需要修改。程序不会创建、验证或删除手动规则。
- `upnp` 从 Linux 的 IPv4 默认路由识别本机地址和同网段的私有网关，只接受该网关的 UPnP IGD 响应和 HTTP 控制地址。申请外部 `bind` 到 NAS 的 `target`，请求 600 秒临时租约，最长每 120 秒续期一次。已有其他规则、只支持永久映射、不能确认租约时，自动模式会提示问题并暂停该节点上报。确认端口未占用或改用手动转发。正常停止会尝试删除匹配的规则，意外断电后可能需要等待旧租约到期。
- `status` 的 `lan_ip` 为建议的内网地址。多网卡、VPN 或虚拟机环境下请核对。若 NAS 没有自己的局域网地址，可用桥接网络。上级光猫或运营商仍可能限制入站，家庭路由器转发无法消除 NAT4。NAS 与路由器不要同时向同一云端实例上报整份订阅。
- 如需停止使用，先移除节点，再检查路由器的转发列表，清理手动规则。不要把 NAS 设为 DMZ 主机。

## 云端与旧版迁移

无公网地址时，可让路由器主动上报云端，手机通过云端 HTTPS 获取订阅。手机连接代理之前必须能访问订阅地址。使用自管 HTTPS 反代时仅代理本机 8787 的订阅 GET，停用 URL 查询日志。如无需云端，配置可留空。

1. 选择一种部署。四个根目录脚本均可直接复制。本机和自动部署默认 Clash YAML。手动部署优先选文件名带 Clash 的版本，旧版 SS 文件保留 Base64 默认值。两者均支持所有协议与格式切换。
   - Cloudflare Workers 使用 GoHomeEasy_CF_SS.js 或 GoHomeEasy_CF_Clash.js，绑定名为 KV_NAMESPACE 的 KV。**旧代码写死的密钥需移入 Worker Secret**。KV 跨区域读取[可能有延迟](https://developers.cloudflare.com/kv/concepts/how-kv-works/)。
   - AWS Lambda 使用 Node.js 24.x，复制 GoHomeEasy_AWS_SS.js 或 GoHomeEasy_AWS_Clash.js 到 index.mjs，处理器为 index.handler。创建 DynamoDB 表 Subscription，分区键 id 为字符串。配置 TABLE_NAME，只给该表 GetItem 和 [UpdateItem](https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/Expressions.UpdateExpressions.html) 权限。旧版只有 PutItem 的需更新。通过 API Gateway HTTP API 将 GET 和 POST 接到同一路径。
2. 配置 SECRET_KEY（写）和 READ_KEY（读），分别用 `openssl rand -hex 32` 生成。兼容旧版，省略 READ_KEY 时沿用 SECRET_KEY，此时订阅持有者也能写入。新部署请分开。不要使用示例密钥或管理密钥。
3. 路由器「云端上报」填写 HTTPS 地址和 SECRET_KEY。保存后完整替换此实例中的路由器列表，包含代理密码和 UUID，失败 30 秒后重试。每个云端实例只接收一台路由器的快照。删除节点会在下次同步时移除，断开云端不会清空远端。云端与本机均存储明文代理凭据，请保护账号、配置和备份。
4. 已有 Lucky 直连云端的用户可保留原 URL、POST、`Authorization: Bearer SECRET_KEY的实际值` 和 `Content-Type: application/json`。每条规则使用唯一 id 和名称。

```json
{"id":"home","name":"家里","ip":"#{ip}","port":"#{port}","method":"chacha20-ietf-poly1305","password":"替换为代理密码"}
```

省略 id 时写入 default；省略 type 时为 ss。Lucky 直发云端必须带完整凭据，更新同一 id 保留其他节点。以相同写入密钥 POST `{"id":"home","delete":true}` 删除云端直报节点。与路由器快照同 id 时直报优先，名称冲突会返回 409。首次写入新格式之前，脚本可读取旧版同格式数据，之后只读取新数据。升级前备份，升级后重新触发各条旧规则。

5. 「订阅与 Lucky」输入云端 READ_KEY 后复制链接或扫码。默认链接 `https://你的地址/?api_key=读取密钥&format=clash`，也可将格式改为 `raw` 或 `base64`。旧客户端依赖本机原有默认格式时请显式填写 `format=base64`。支持请求头的客户端可用 `Authorization: Bearer 读取密钥` 代替 URL 密钥。本机 8787 用本地 Read / Write 密钥。无可用节点返回 204。Clash 输出为 proxies 片段，可用作 Mihomo 代理集合。按家中网段添加分流规则，例如只将 192.168.50.0/24 交给回家节点，避免与外地局域网冲突。

## 协议与 CLI

| type | 必填凭据和能力 |
| --- | --- |
| ss | password，method 默认 chacha20-ietf-poly1305。内置穿透单个节点只映射一种传输 |
| trojan | password，TCP + TLS |
| vless / vmess | uuid，TCP，可启用 tls，VMess 使用 alterId 0。建议启用 TLS，尤其是 VLESS |
| hysteria2 | password，UDP / QUIC |

用动态 IP 连接 TLS 服务时填写匹配证书的 sni。暂不支持 Reality、WS、gRPC、插件及各类高级参数。不同客户端支持情况不同。参考 [SIP002](https://shadowsocks.org/doc/sip002.html)、[v2rayN](https://github.com/2dust/v2rayN/wiki/Description-of-subscription) 和 [Hysteria 2 URI](https://v2.hysteria.network/docs/developers/URI-Scheme/)。

配置文件为 /etc/gohomeeasy/config.json，权限 0600。以下管理命令需服务正在运行，put 按 id 整体替换。请使用受保护的文件或标准输入传递凭据。

```sh
gohomeeasy status
gohomeeasy put < node.json
gohomeeasy cloud < cloud.json
gohomeeasy sync
gohomeeasy delete home
gohomeeasy rotate read
```

node.json 示例，替换为实际代理参数。

```json
{"id":"home","name":"家里","type":"ss","password":"替换我","mode":"tcp","bind":18001,"target":8000,"stun":"stun.nextcloud.com:3478"}
```

其他 mode 为 udp、lucky 和 static。static 使用 ip 与 port。cloud.json 格式为 `{"url":"https://example.workers.dev/","key":"替换为云端写入密钥"}`，两项置空停用。rotate 可选 admin、read、write，轮换后使用 keys 查看并更新相关客户端。OpenWrt 查看 `logread`，重启 `/etc/init.d/gohomeeasy restart`；systemd 使用 `journalctl -u gohomeeasy` 和 `systemctl restart gohomeeasy`。

## 从源码构建

使用 Go 1.23+、Node.js 24。修改 cloud 目录源码后运行 `node cloud/build.mjs` 更新四份可复制脚本。运行 `go test -race ./...`、`go vet ./...` 和 `node --test cloud/test.mjs`。运行 `sh deploy/build.sh dist amd64 arm64 mipsle` 生成指定安装包，省略架构则构建全部。构建与模拟测试无法代替目标硬件及外网实测。

<a id="space"></a>
## 路由器需要多少空间？

以下为 GoHomeEasy v2.0.0-beta.2 和 [sing-box v1.14.11 官方 Linux 包](https://github.com/SagerNet/sing-box/releases/tag/v1.14.11)的文件大小，单位 MiB。每个下载包都核对过官方 SHA-256。实际占用会随版本、文件系统压缩和配置变化。

| 架构 | 主程序 | sing-box 核心 | 两个程序常驻合计 | 省去的压缩包临时空间 |
| --- | ---: | ---: | ---: | ---: |
| ARM64 | 8.8 | 65.3 | 74.1 | 26.6 |
| x86-64 | 9.5 | 70.1 | 79.6 | 28.9 |
| ARMv7 | 9.3 | 63.4 | 72.6 | 22.8 |
| MIPS 小端软浮点 | 10.4 | 73.3 | 83.6 | 21.7 |

下载过程中只提取目标程序。完整下载通过官方 SHA-256 校验后才赋予执行权限。开始写入时还会检查磁盘可用空间，预留 8 MiB。升级期间会保留旧核心，待新核心启动并保存成功后移除。旧版升级到大小相近的新版，按上表估算需另有约 72～82 MiB 空间。GoHomeEasy 自身安装还要在临时目录放架构包及安装文件，建议临时目录有约 16 MiB 可用。以上均为文件大小，不能用来估算运行内存。

小闪存可直接选择已有代理。若系统已安装可执行的 `/usr/bin/sing-box` 或 `/usr/local/bin/sing-box`，也可在「sing-box 安装来源」选择「复用系统已安装的 sing-box」，或执行 `gohomeeasy box system`。这种方式使用独立进程和配置，更新由系统负责。已有服务占用的端口请避开。切换来源不会主动删除先前下载的缓存。

[查看本版测试报告和已知限制](QA_CN.md)
