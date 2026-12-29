# GoHomeEasy 部署指南（供 Agent 和自动化使用）

项目主要面向没有公网 IPv4、希望从外面直连家中局域网的用户。先确认是否已有可用的公网 IP 和固定入站端口。若已有，优先说明可用 DDNS 和经过身份验证的 VPN 或代理直接回家，无需部署本项目。授权范围以用户指定的设备和云账号为准。下方所有地址都是示例。使用用户明确给出的 SSH 主机或已有主机别名，不扫描其他主机。不需要从聊天获取私钥、云令牌或订阅密钥。

## 1. 确定部署路径

- 已有可用 Lucky 和代理时保留现状。只需云端订阅时可沿用原有 Lucky Webhook，无需改变路由器。
- 没有公网地址和域名，且没有代理时优先用托管 SS、自动生成密码和 TCP 穿透。已有 Lucky 时用 lucky 模式。不要默认开启需要证书的协议。
- 目标为 NAS 或内网 Linux 时使用其 SSH 地址，不能默认使用网关。无需路由器 SSH。普通管理员在目标设备按系统支持的方式提权，不能用 root 远程登录时不要让用户启用它。确保设备有独立的局域网 IP，系统安装支持 systemd 或 procd。
- 系统安装需要 root 和 SSH。使用已信任的 SSH 主机密钥。不要为了自动化关闭主机密钥校验或证书校验。
- 部署路由器、开通可能计费的云资源、更新 GitHub 发布是不同操作。按用户授权分别执行。默认只执行本地构建，不发布。不要把其他任务里的 IP、凭据或权限带入当前任务。

## 2. 只读检查与备份

在管理电脑上设置目标。以下 shell 示例都假设当前目录为完整的 Linux 安装包目录。只有源码时从仓库执行 `sh deploy/release.sh`，然后进入 `dist/v2.0.0-beta.6`。本地构建需要 Go 1.23+、Node 24 和常规 Unix 工具。

```sh
target=root@192.168.1.1
ssh "$target" 'id -u; uname -ms; df -k /tmp /etc /usr; date; command -v sha256sum; command -v tar
if [ -f /etc/rc.common ] && [ -f /lib/functions/procd.sh ]; then echo procd; elif [ -d /run/systemd/system ]; then echo systemd; else echo manual; fi
if command -v gohomeeasy >/dev/null; then gohomeeasy version; gohomeeasy status; fi'
sh install-router.sh "$target" --verify
```

检查可用空间、系统时间和服务管理器。首次安装含托管核心建议约 100 MiB 可用，后续核心更新另需约 85 MiB 可用。小闪存可复用已有服务或用户认可的系统版核心。安装器需要独立的非 root 账号 gohomeeasy，无法自动创建时请先建立同名无登录账号。检查 8787、8788、目标代理和转发端口是否冲突。不要杀掉其他进程或改写用户网络。服务已运行且版本一致时跳过安装。

更新现有安装前，在目标机创建私有备份。不要输出配置内容。更新规模较大时使用额外持久存储。示例仅备份现有主配置与程序，保留其他文件。

```sh
ssh "$target" 'set -e
if [ -f /etc/gohomeeasy/config.json ]; then
  umask 077
  backup=$(mktemp -d /etc/ghe-backup.XXXXXX)
  cp -p /etc/gohomeeasy/config.json "$backup/"
  if command -v gohomeeasy >/dev/null; then cp -p "$(command -v gohomeeasy)" "$backup/gohomeeasy"; fi
  for f in /etc/init.d/gohomeeasy /etc/systemd/system/gohomeeasy.service; do
    if [ -f "$f" ]; then cp -p "$f" "$backup/service"; fi
  done
  echo "$backup"
fi'
```

## 3. 无交互安装与配置

```sh
sh install-router.sh "$target" --no-menu
ssh "$target" 'gohomeeasy version && gohomeeasy platform && gohomeeasy status'
```

若在设备本机且已有安装文件，改用 `sh install-linux.sh --verify` 后执行 `sh install-linux.sh --no-menu`。只选择一种方式。非 procd/systemd 设备可由宿主的进程管理器运行 `gohomeeasy serve`，先在配置不存在时运行 `gohomeeasy init >/dev/null`。自定义路径使用 `gohomeeasy -config /path/config.json 命令`。

- status 输出 JSON，nodes 为节点 ID 到状态的映射，另含 singbox、source、platform、cloud。确认目标 ID 不存在，再添加。**put 是整条替换**，重复执行留空密码的托管配置会生成新凭据，不能把它当作幂等更新。
- 以下三个示例只选适用的一条。示例均为新节点，ID 为 home1。优先使用官方源。用户选择第三方加速镜像时才运行 `gohomeeasy box cn`。已有托管配置时保留原下载源。
- 已有代理请用私有文件经标准输入传入完整节点 JSON，不要在进程参数或聊天中写明密码。真实凭据不写入 Git、调试日志、命令历史或报告。

**A　没有公网地址，自动安装 SS 与内置穿透**

```sh
ssh "$target" 'gohomeeasy put' <<'JSON'
{"id":"home1","name":"家里","managed":true,"type":"ss","mode":"tcp","bind":18001,"target":28001,"stun":"stun.nextcloud.com:3478"}
JSON
```

**A 的主路由器设置**　`bind` 为独立的 STUN 源端口，`target` 为已认证的代理端口，禁止使用 GoHomeEasy 或任何额外的软件中继转发。通过路由器防火墙将 WAN bind 直接重定向到本机 target。对使用 wan 区域的 OpenWrt，在授权范围内可在上方节点 JSON 加入 `"forward":"openwrt"`，先核对端口和现有规则。用 `gohomeeasy status` 确认防火墙已同步。已有节点可用 `gohomeeasy redirect home1` 预览，追加 `--apply` 启用自动管理或 `--remove` 退回手动模式。修改、删除或脚本卸载会清理本机创建且内容未变的规则。遇到用户已有、改过或旧版未标记的规则应保留并告知用户。其他 Linux 使用 `--nft WAN网卡` 生成原生规则。升级旧节点先核对防火墙和监听范围，编辑确认后再保存。删除节点或卸载时检查残留规则。

**A 的 NAS 变体**　先确认用户选择的转发方式。经同意后在 A 的节点 JSON 中加入 `"forward":"upnp"` 或 `"forward":"manual"`，省略字段时新节点沿用设备设置，编辑保留原转发方式。未配置设备时新增节点默认主路由器手动转发。网页「设备设置」或菜单 3 → 1 可批量修改内置穿透节点，先核对影响范围。只用于 tcp 或 udp。不要通过脚本开启路由器 UPnP。读取 `gohomeeasy status` 的 lan_ip 并与目标地址核对，手动模式请用户在家庭路由器转发同协议的 WAN bind 到 NAS 的代理 target（例如 TCP 18001 → 192.168.50.20:28001），更新旧的同端口规则。自动模式验证 UPnP 已确认，失败时告知用户原因，再由用户选择是否改为手动。两种模式都以手机外网测试为准。撤销时提醒清理手动规则。

**B　已有 Lucky，没有代理**

```sh
ssh "$target" 'gohomeeasy put' <<'JSON'
{"id":"home1","name":"家里","managed":true,"type":"ss","mode":"lucky","target":28001}
JSON
```

让同一设备上的 Lucky 指向该代理端口，并由用户在私密终端通过菜单 5 → 3 获取通知模板。没有 Lucky 管理授权时不要修改现有规则。首次通知前应显示等待状态。

**C　已有外部可达地址和端口映射**

```sh
ssh "$target" 'gohomeeasy put' <<'JSON'
{"id":"home1","name":"家里","managed":true,"type":"ss","mode":"static","ip":"home.example.org","port":18001,"target":28001}
JSON
```

把示例域名替换成真实公网 IP 或域名。托管代理监听所有 IPv4 接口，确认入站规则限制与用户意图一致。不要开放管理接口，不要直接转发 SSH、NAS 或 LuCI。

## 4. 云端（可选）

- 命令行和网页首次交互进入向导。自动化沿用 --no-menu 和非交互子命令。中国大陆网络优先建议 AWS 新加坡，其他地区能访问 workers.dev 时优先 Cloudflare。可使用 AWS 控制台模板，避免收集账号密钥。用户未确认前不创建资源。

- **已有云端**。将用户授权的私有 JSON 文件通过标准输入传给 `ssh "$target" 'gohomeeasy cloud' < /private/cloud.json`。对象字段为 url、key，按需加入 read_key。url 为自有的 HTTPS 地址，两个密钥不同。连接会同步可用节点和代理凭据，核实目标归属后再执行。
- **全新部署**。先执行 `gohomeeasy deploy cf` 或 `gohomeeasy deploy aws`。预览不创建资源。获得对应云账号的部署授权后，在目标机通过安全凭据注入提供环境变量，再执行相同命令附加 `--apply`。不要将密钥组成 SSH 命令字符串。若无法安全注入，使用本地终端菜单 4 → 5 或 4 → 6 让用户输入。
- Cloudflare 使用 CLOUDFLARE_API_TOKEN，按需设置 CLOUDFLARE_ACCOUNT_ID。AWS 使用 AWS_REGION、AWS_ACCESS_KEY_ID、AWS_SECRET_ACCESS_KEY 和临时凭据的 AWS_SESSION_TOKEN。详见 [权限与清理](docs/CLOUD.md)。执行后移除临时环境变量。
- 创建完成后会测试读取权限并连接本机。中途出错必须先查同名资源和本机私有记录，避免重复创建。不得显示配置、自动部署记录、密钥、订阅链接和二维码。只汇报资源名和状态。

## 5. 验收和回退

1. 运行 `gohomeeasy status`。首次安装等待下载和启动。用有限次数检查，不设置额外定时任务。出现等待 Lucky、证书缺失、端口占用或下载失败时指出具体原因。必要时运行 `gohomeeasy nat`。此命令向选定的公共 STUN 服务做 UDP 检测，日志含公网地址，避免原样转发。NAT1～NAT3 尝试穿透，NAT4 复核本机端口改写和多 WAN。超时不判 NAT4。
2. 运行 `gohomeeasy doctor`。订阅为空或不可读时返回非零。查看每个代理端口和云端同步结果，即使本机订阅可读也不能推断外网连通。必要时执行 `gohomeeasy sync`。日志使用 logread 或 journalctl，只提取脱敏的必要行。
3. 确认订阅只监听回环地址，管理页仅绑定回环和用户确认的家庭 IP。交互安装提供同网段 HTTPS。无人值守新装默认仅本机。核对实际端口和证书指纹，禁止公开管理密钥。用户用菜单 5 → 1 在私密终端生成订阅或扫码，默认格式为 Clash 代理集合，关闭 Wi-Fi 后刷新并打开 NAS 的实际局域网地址。未执行外网访问时明确标为未验证。
4. 新节点失败仅在授权范围内撤销本次新增 ID。升级失败时停止对应 procd 或 systemd 服务，恢复步骤 2 的二进制、配置和服务文件到原路径，保留所有者及权限，systemd 执行 daemon-reload 后重启，复测 status 和 doctor。云资源单独处理，卸载路由器程序不会删除云端资源。

## 开发与发布

源码检查用 `go vet ./...`、`go test -race ./...`、`node cloud/build.mjs --check`、`node --test cloud/test.mjs`。修改 cloud 脚本后用 `node cloud/build.mjs` 生成四个入口。离线包和联网引导脚本由 `sh deploy/release.sh` 生成。执行 `sh deploy/test-install.sh dist/v2.0.0-beta.6` 用模拟 SSH 和下载器验证选包和损坏拒绝。不要将未发布的下载地址当作可用链接。只有明确授权后才可使用发布参数，详见 [发布说明](docs/RELEASE.md)。
