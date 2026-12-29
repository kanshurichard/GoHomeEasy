# GoHomeEasy · Direct access to your home network without a public IPv4 address

**GoHomeEasy is designed for households without a public IPv4 address.** Connect back to your home LAN from a phone or laptop to watch a video, download files from your NAS or reach another device at its usual local address.

The default **Shadowsocks (SS) connection uses TCP over IPv4**. It avoids UDP-specific throttling and works on IPv4-only networks. Once connected, files travel directly between home and your device. The cloud service only distributes subscription updates.

**[中文上手指南 · 没有公网 IP，也能直连回家](README_CN.md)** · [Install with AI or on your own](#one-line-installation) · [Technical reference](docs/REFERENCE_EN.md)

> **Already have a public IPv4 address and a reachable fixed port?** You can skip GoHomeEasy. Use dynamic DNS (DDNS) to track IP changes and point the port at an authenticated VPN or proxy. With a static public IP, even DDNS is optional. Keep NAS and router management pages private.

**[Download the offline demo](https://github.com/kanshurichard/GoHomeEasy/releases/download/v2.0.0-beta.6/GoHomeEasy-preview.zip)** (Chinese UI). Unzip it and open `GoHomeEasy.html` in Chrome to try the web dashboard and CLI with sample data. No router is required. Use dummy credentials only.

## One-line installation

### Ask an AI assistant to install GoHomeEasy

If your assistant can run commands on your computer, copy the message below. Have the local addresses of your router and NAS ready for when it asks. You can also share the complete installation kit.

```text
Help me install GoHomeEasy so I can access my home NAS while away.
Read AGENTS.md in the installation kit or use this deployment guide:
https://github.com/kanshurichard/GoHomeEasy/blob/feature/router-backend/AGENTS.md
Confirm the installation device, IP and SSH access with me first.
For a NAS, ask whether I want UPnP or manual forwarding before setting up a rule.
Check free space and preserve my existing settings. If I have no proxy, use managed SS.
Show me how to connect and test from my phone. Keep passwords, keys and subscription URLs out of chat.
```

> **Obtain SSH access to the installation device before running a script.** Web access alone is insufficient. Use an existing SSH key or enter passwords locally. Keep credentials out of chat and SSH off the public internet.
>
> - **Router** — You need root SSH access to the router, typically running OpenWrt.
> - **NAS or home Linux server** — You need SSH and root or sudo privileges on that machine. No router SSH access is required. Your router must allow UPnP from that device or let you add a forwarding rule in its web interface.

> **Upgrading from beta.3 or earlier** — Existing built-in STUN nodes pause until you review firewall access and save each node again. This avoids silently exposing loopback-only proxies. Change old same-port NAS rules to forward the external STUN port to the internal proxy port. Lucky and static nodes are unaffected.

### Install it yourself

Connect to your home network and choose one always-on device. The installer supports Linux with systemd and system user management tools, or OpenWrt with procd. On a restricted NAS, consider a bridged Linux VM with its own LAN IP.

- **Already connected over SSH** — Expand the first option. If you signed in as an administrator on a NAS, switch to root using the supported method (for example, `sudo -i`) before pasting the command.
- **Installing from a Mac or Windows PC** — For devices that accept root SSH logins, paste the matching command in Terminal or PowerShell with OpenSSH installed. The first prompt suggests the gateway. **For a NAS, enter its LAN IP instead**, for example `192.168.50.20`. Verify the SSH fingerprint before entering the device password. Password characters stay hidden.

Start with GitHub. If unavailable, try the third-party mirror. Both paths verify downloads and select the device architecture. Run the same command again to upgrade or repair.

<!-- install:start -->

<details>
<summary><strong>Router or NAS via SSH · OpenWrt / Linux (root)</strong></summary>

**GitHub**

```sh
(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo 197b300e3c7c83125c960ec0ded0e478ff505e7695862300491e7e484ff2e27a\ \ $f | sha256sum -c - && sh $f)
```

**China mirror · ghproxy.net**

```sh
(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://ghproxy.net/https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry-cn.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo e6e4188480c2cd9b84a68a936c8168f548fc7caf8f6a87757304b248d6df10d5\ \ $f | sha256sum -c - && sh $f --cn)
```

</details>

<details>
<summary><strong>Mac · Terminal</strong></summary>

**GitHub**

```sh
(g=$(route -n get default 2>/dev/null | awk '/gateway:/{print $2;exit}'); case "$g" in 10.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[01].*) ;; *) g= ;; esac; while :; do printf '%s%s > ' 'Setup 1/2 - Router or NAS IP (gateway suggested, type NAS IP for NAS, q to quit)' "${g:+ [$g]}"; read -r h || exit; h=${h:-$g}; [ "$h" = q ] && exit 0; printf '%s\n' "$h" | awk -F. 'NF==4{for(i=1;i<=4;i++)if($i!~/^(0|[1-9][0-9]?[0-9]?)$/||$i>255)exit 1;exit !($1>0&&$1<224&&$1!=127)}{exit 1}' && break; echo 'Enter a valid IPv4 address'; done; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo 197b300e3c7c83125c960ec0ded0e478ff505e7695862300491e7e484ff2e27a\ \ $f | sha256sum -c - && sh $f)')
```

**China mirror · ghproxy.net**

```sh
(g=$(route -n get default 2>/dev/null | awk '/gateway:/{print $2;exit}'); case "$g" in 10.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[01].*) ;; *) g= ;; esac; while :; do printf '%s%s > ' 'Setup 1/2 - Router or NAS IP (gateway suggested, type NAS IP for NAS, q to quit)' "${g:+ [$g]}"; read -r h || exit; h=${h:-$g}; [ "$h" = q ] && exit 0; printf '%s\n' "$h" | awk -F. 'NF==4{for(i=1;i<=4;i++)if($i!~/^(0|[1-9][0-9]?[0-9]?)$/||$i>255)exit 1;exit !($1>0&&$1<224&&$1!=127)}{exit 1}' && break; echo 'Enter a valid IPv4 address'; done; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://ghproxy.net/https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry-cn.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo e6e4188480c2cd9b84a68a936c8168f548fc7caf8f6a87757304b248d6df10d5\ \ $f | sha256sum -c - && sh $f --cn)')
```

</details>

<details>
<summary><strong>Windows · PowerShell</strong></summary>

**GitHub**

```powershell
& { $g = try { (Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop | Sort-Object { [int]$_.RouteMetric + [int]$_.InterfaceMetric } | Select-Object -First 1).NextHop } catch { '' }; if ($g -notmatch '^(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))\.') { $g='' }; $p='Setup 1/2 - Router or NAS IP (gateway suggested, type NAS IP for NAS, q to quit)'; if ($g) { $p+=" [$g]" }; while ($true) { $h=(Read-Host $p).Trim(); if ($h -eq 'q') { return }; if (!$h) { $h=$g }; $a=$h -as [ipaddress]; if ($a -and $a.IPAddressToString -eq $h -and $a.AddressFamily -eq 'InterNetwork' -and $a.GetAddressBytes()[0] -notin 0,127 -and $a.GetAddressBytes()[0] -lt 224) { break }; Write-Host 'Enter a valid IPv4 address' }; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo 197b300e3c7c83125c960ec0ded0e478ff505e7695862300491e7e484ff2e27a\ \ $f | sha256sum -c - && sh $f)' }
```

**China mirror · ghproxy.net**

```powershell
& { $g = try { (Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop | Sort-Object { [int]$_.RouteMetric + [int]$_.InterfaceMetric } | Select-Object -First 1).NextHop } catch { '' }; if ($g -notmatch '^(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))\.') { $g='' }; $p='Setup 1/2 - Router or NAS IP (gateway suggested, type NAS IP for NAS, q to quit)'; if ($g) { $p+=" [$g]" }; while ($true) { $h=(Read-Host $p).Trim(); if ($h -eq 'q') { return }; if (!$h) { $h=$g }; $a=$h -as [ipaddress]; if ($a -and $a.IPAddressToString -eq $h -and $a.AddressFamily -eq 'InterNetwork' -and $a.GetAddressBytes()[0] -notin 0,127 -and $a.GetAddressBytes()[0] -lt 224) { break }; Write-Host 'Enter a valid IPv4 address' }; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://ghproxy.net/https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry-cn.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo e6e4188480c2cd9b84a68a936c8168f548fc7caf8f6a87757304b248d6df10d5\ \ $f | sha256sum -c - && sh $f --cn)' }
```

</details>

<!-- install:end -->

**Open the HTTPS address printed by the installer** on your home network, for example `https://192.168.1.1:8788`. For a NAS, use its IP and port, for example `https://192.168.50.20:8788`. If the preferred port is busy, the installer shows the alternative. Compare the self-signed certificate’s SHA-256 fingerprint with the installer output before entering the displayed admin key. Bookmark the address and save the key privately.

You can also continue in the CLI wizard. If neither source is reachable, use the offline instructions below.

### If SS already uses port 8000

Keep SS on 8000 and choose a separate free STUN port, such as 10000. GoHomeEasy handles STUN, keepalives and endpoint updates. The router or Linux kernel delivers TCP and UDP traffic directly to the proxy.

| Installation | Router rule |
| --- | --- |
| SS on the main router | TCP 10000 → local port 8000 |
| SS on the NAS | TCP 10000 → NAS IP on port 8000 |
| Default managed SS | TCP 18001 → installation host on port 28001 |

**On your main OpenWrt router**, choose “家里的主路由器” and “OpenWrt 自动管理” in Device Settings (设备设置). New traversal nodes inherit the choice. Check both ports, save and wait for “防火墙已同步” before testing over mobile data. The CLI wizard offers the same option. This works with built-in TCP or UDP traversal on the standard `wan` zone.

**Already have a redirect?** Choose the manual or existing rule option. Upgrades preserve existing node settings. Automatic mode retires the previous managed redirect when you change ports or protocol, switch to manual, delete a node or uninstall through the installer. User rules, edited entries and unmarked beta.4 rules stay in place. If there is a conflict, choose a free traversal port. Other Linux routers can use [native nftables rules](docs/REFERENCE_EN.md#main-router-redirects).

Use an authenticated proxy that accepts redirected connections. A loopback-only listener cannot receive them. Managed sing-box listens on all IPv4 interfaces. Restrict inbound traffic to the intended forwarding path and block direct WAN access to the original proxy port.

### Forward a port to your NAS

Reserve a stable LAN IP for the NAS in the router’s DHCP settings. In Device Settings choose “NAS 或其他内网 Linux 设备” and a forwarding method below. Use built-in TCP traversal and managed SS for your first node.

- **通过 UPnP 自动申请** requests a temporary rule from the router. If UPnP is already allowed, save and wait for **UPnP 已确认**. The service renews the rule and attempts to remove it on shutdown or node deletion. If it fails, switch to manual forwarding in Device Settings.
- **我在路由器上手动设置** works without UPnP. In your router’s Port Forwarding or Virtual Server page, add the rule shown in the wizard before saving the node.

| Protocol | WAN port | NAS LAN IP | LAN port |
| --- | --- | --- | --- |
| TCP | 18001 | 192.168.50.20 | 28001 |

Allow forwarded traffic to the proxy port (TCP 28001 here) on the NAS firewall. Use a different external port for each node and UDP only for UDP nodes. Never forward SSH, admin panels or file sharing. Keep DMZ off. Remove obsolete manual rules yourself.

The NAS reports the actual external endpoint learned from STUN. Its public port can differ from 18001. Keep the router rule as shown. A STUN result cannot verify a manual rule. Turn off phone Wi-Fi, refresh the subscription and try the NAS at its LAN address. If it fails, check for another router upstream and review NAT4 below.

## Can my home connection work?

The router or NAS makes an outbound connection to establish an external address and port, a technique called hole punching. If either changes, GoHomeEasy updates the subscription. Refresh it on your phone to find the new address.

**If your home network uses NAT1, NAT2 or NAT3, try a direct connection.** All three are common on home networks, and the project author has successfully tested hole punching with each one. Unsure which type you have? Follow the setup steps below, then turn off Wi-Fi on your phone and try connecting to your home NAS.

**NAT4** can assign a different external port for each destination. Your phone cannot reuse a single mapping on that path. Check for local firewall port rewriting, pin a single WAN and repeat the test with **6 → 2**. The diagnostic tests UDP, so verify TCP separately.

## What does the default setup solve?

| Problem | How GoHomeEasy helps |
| --- | --- |
| Streaming stalls despite a direct connection. [Tailscale](https://tailscale.com/docs/reference/connection-types) and [ZeroTier](https://docs.zerotier.com/relay/) normally connect directly over UDP. Some networks [heavily throttle UDP](https://mao.fan/article/516), and failed direct connections can fall back to relays. | **Direct TCP.** The default Shadowsocks (SS) profile carries TCP applications over TCP, avoiding UDP-specific traffic shaping. Home upload capacity and other network limits still apply. |
| Your home has IPv6 but the hotel or office Wi-Fi only has IPv4. | **IPv4 traversal.** Once the mapping works, your phone can connect from an IPv4-only network. No end-to-end IPv6 requirement. |
| A tunnel that always relays traffic has a bandwidth cap or charges for transfers. | **Direct data transfers.** With a successful direct connection, a 10 GB file goes from your NAS to your device. The subscription service handles endpoint updates and credentials without carrying the file. |

Start with **SS and managed sing-box**. Quick setup generates a password and installs the proxy. No custom domain or certificate is required. Protect the subscription URL and your cloud account.

## Which cloud should I choose?

**Start with Cloudflare Workers outside mainland China.** Setup is simpler if both your router and phone can reach `workers.dev`. For **mainland China**, start with **AWS Lambda in Singapore** (`ap-southeast-1`). Access to `workers.dev` can vary by network. If you already use Cloudflare with a custom domain and know how to configure a route, test that URL on both networks and connect it as an existing endpoint.

Choose just one provider. Both supply an HTTPS address without requiring your own domain. Your phone fetches subscription details from the cloud. NAS transfers go directly to your home. Check actual access and billing before relying on either service. If your existing endpoint works, reuse it.

## Start at home

1. Check that the NAS opens over home Wi-Fi and note its LAN address. You need root SSH access to a Linux or OpenWrt device at home. With an existing proxy or a system-installed sing-box, the GoHomeEasy binary takes about 9–11 MiB. For a new managed core, plan for about 100 MiB free at installation and about 85 MiB free when updating. See [measurements](docs/REFERENCE_EN.md#space).
2. For offline installation, extract the complete Linux kit. From its Linux folder on a Mac or Linux computer run the command below, then confirm the router or NAS address. This detects the target architecture, copies the matching package via SSH, verifies its digest, starts the service and opens the Chinese first-run wizard.

```sh
sh install-router.sh
```

If the kit is already on the router, run `sh install-linux.sh` there. For a small device run `sh install-linux.sh --print` first and copy only the named archive and SHA256SUMS alongside the script. Run it again to repair, upgrade or uninstall. Uninstall retains configuration and keys.

3. The first interactive launch and first web login start a wizard. Choose the device and forwarding method once. Change them later in Device Settings or menu **3 → 1**. Menu **3 → 2** manages sing-box downloads and updates. Use the default managed SS and TCP settings or keep Lucky or an existing proxy. Review the local ports and check the node status. Resume with `gohomeeasy wizard`, menu **9**, or **配置向导**. Use the HTTPS address shown at installation. Menu **8 → 1** retrieves the address and admin key.
4. Choose **Cloudflare** with a scoped API token, **AWS** with temporary credentials, or **AWS console template** to avoid putting AWS credentials on the router. See the [account and credentials guide](docs/CLOUD_EN.md). Review potential fees before confirming. Automatic setup tests access before syncing. You can also [deploy manually](docs/REFERENCE_EN.md#cloud-setup-and-migration), connect an existing endpoint or defer cloud setup.
5. Scan the QR code with a subscription-capable client or copy the private subscription URL from the final screen or menu **5 → 1**. The default is a **Clash/Mihomo proxy provider** with a YAML `proxies` list. Add it as a provider to an existing profile. Choose Base64 or raw links for clients that require them. Refresh, select the home proxy and turn off Wi-Fi. Open the NAS at its LAN address. Route only your home subnet through that proxy.
6. If stuck, choose **6 → 1** or run `gohomeeasy doctor`. Choose **6 → 2** for NAT diagnostics. Try traversal for NAT1–3. For NAT4 check router rewriting and multi-WAN routing before considering other options. An address by itself does not prove inbound reachability.

Keep admin and subscription ports private. Never forward the NAS management interface, router admin port or SSH directly. See [protocols, CLI and upgrades](docs/REFERENCE_EN.md) for details.
