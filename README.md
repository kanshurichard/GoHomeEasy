# GoHomeEasy · Direct access to your home network without a public IPv4 address

**GoHomeEasy is designed for households without a public IPv4 address.** Connect back to your home LAN from a phone or laptop to watch a video, download files from your NAS or reach another device at its usual local address.

The default **Shadowsocks (SS) connection uses TCP over IPv4**. It avoids UDP-specific throttling and works on IPv4-only networks. Once connected, files travel directly between home and your device. The cloud service only distributes subscription updates.

**[中文上手指南 · 没有公网 IP，也能直连回家](README_CN.md)** · [Install with AI or on your own](#one-line-installation) · [Technical reference](docs/REFERENCE_EN.md)

> **Already have a public IPv4 address and a reachable fixed port?** You can skip GoHomeEasy. Use dynamic DNS (DDNS) to track IP changes and point the port at an authenticated VPN or proxy. With a static public IP, even DDNS is optional. Keep NAS and router management pages private.

## One-line installation

### Ask an AI assistant to install GoHomeEasy

If your assistant can run commands on your computer, copy the message below. Have the local addresses of your router and NAS ready for when it asks. You can also share the complete installation kit.

```text
Help me install GoHomeEasy so I can access my home NAS while away.
Read AGENTS.md in the installation kit or use this deployment guide:
https://github.com/kanshurichard/GoHomeEasy/blob/feature/router-backend/AGENTS.md
Confirm the router address and SSH access with me first.
Check free space and preserve my existing settings. If I have no proxy, use managed SS.
Show me how to connect and test from my phone. Keep passwords, keys and subscription URLs out of chat.
```

> **You need root SSH access to your router before installation.** Whether you use an AI assistant or run the script yourself, make sure you can sign in as `root` over SSH from your home network. Access to the router’s web interface alone does not establish SSH access.
>
> If you lack access, check the router’s SSH settings or contact its administrator. Enter passwords only in your local terminal or use an existing SSH key. Keep passwords and private keys out of chat and keep SSH off the public internet.

### Install it yourself

Connect to your home network. **Expand the device you are using and copy one command.** Start with GitHub. If your router cannot reach it, try the third-party mirror. Both paths verify the downloads and select the package for your router. Run the same command again to upgrade.

**Paste the command as-is** in macOS Terminal or Windows PowerShell with OpenSSH installed. The software runs on your router.

1. **Confirm the router IP.** Press Enter to accept the suggested home gateway. If you use another router, are connected to a VPN or see no suggestion, type the target device’s LAN IPv4 address. Enter `q` to quit.
2. **Connect and install.** Verify the SSH fingerprint, then enter the router’s root password if prompted. Password characters stay hidden.

<!-- install:start -->

<details>
<summary><strong>Router · OpenWrt / Linux (root)</strong></summary>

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
(g=$(route -n get default 2>/dev/null | awk '/gateway:/{print $2;exit}'); case "$g" in 10.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[01].*) ;; *) g= ;; esac; while :; do printf '%s%s > ' 'Setup 1/2 - Router IP (Enter to accept, q to quit)' "${g:+ [$g]}"; read -r h || exit; h=${h:-$g}; [ "$h" = q ] && exit 0; printf '%s\n' "$h" | awk -F. 'NF==4{for(i=1;i<=4;i++)if($i!~/^(0|[1-9][0-9]?[0-9]?)$/||$i>255)exit 1;exit !($1>0&&$1<224&&$1!=127)}{exit 1}' && break; echo 'Enter a valid IPv4 address'; done; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo 197b300e3c7c83125c960ec0ded0e478ff505e7695862300491e7e484ff2e27a\ \ $f | sha256sum -c - && sh $f)')
```

**China mirror · ghproxy.net**

```sh
(g=$(route -n get default 2>/dev/null | awk '/gateway:/{print $2;exit}'); case "$g" in 10.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[01].*) ;; *) g= ;; esac; while :; do printf '%s%s > ' 'Setup 1/2 - Router IP (Enter to accept, q to quit)' "${g:+ [$g]}"; read -r h || exit; h=${h:-$g}; [ "$h" = q ] && exit 0; printf '%s\n' "$h" | awk -F. 'NF==4{for(i=1;i<=4;i++)if($i!~/^(0|[1-9][0-9]?[0-9]?)$/||$i>255)exit 1;exit !($1>0&&$1<224&&$1!=127)}{exit 1}' && break; echo 'Enter a valid IPv4 address'; done; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://ghproxy.net/https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry-cn.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo e6e4188480c2cd9b84a68a936c8168f548fc7caf8f6a87757304b248d6df10d5\ \ $f | sha256sum -c - && sh $f --cn)')
```

</details>

<details>
<summary><strong>Windows · PowerShell</strong></summary>

**GitHub**

```powershell
& { $g = try { (Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop | Sort-Object { [int]$_.RouteMetric + [int]$_.InterfaceMetric } | Select-Object -First 1).NextHop } catch { '' }; if ($g -notmatch '^(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))\.') { $g='' }; $p='Setup 1/2 - Router IP (Enter to accept, q to quit)'; if ($g) { $p+=" [$g]" }; while ($true) { $h=(Read-Host $p).Trim(); if ($h -eq 'q') { return }; if (!$h) { $h=$g }; $a=$h -as [ipaddress]; if ($a -and $a.IPAddressToString -eq $h -and $a.AddressFamily -eq 'InterNetwork' -and $a.GetAddressBytes()[0] -notin 0,127 -and $a.GetAddressBytes()[0] -lt 224) { break }; Write-Host 'Enter a valid IPv4 address' }; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo 197b300e3c7c83125c960ec0ded0e478ff505e7695862300491e7e484ff2e27a\ \ $f | sha256sum -c - && sh $f)' }
```

**China mirror · ghproxy.net**

```powershell
& { $g = try { (Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop | Sort-Object { [int]$_.RouteMetric + [int]$_.InterfaceMetric } | Select-Object -First 1).NextHop } catch { '' }; if ($g -notmatch '^(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))\.') { $g='' }; $p='Setup 1/2 - Router IP (Enter to accept, q to quit)'; if ($g) { $p+=" [$g]" }; while ($true) { $h=(Read-Host $p).Trim(); if ($h -eq 'q') { return }; if (!$h) { $h=$g }; $a=$h -as [ipaddress]; if ($a -and $a.IPAddressToString -eq $h -and $a.AddressFamily -eq 'InterNetwork' -and $a.GetAddressBytes()[0] -notin 0,127 -and $a.GetAddressBytes()[0] -lt 224) { break }; Write-Host 'Enter a valid IPv4 address' }; ssh -t "root@$h" '(cd /tmp && f=$(mktemp) || exit 1; clean(){ rm -f $f; }; trap clean EXIT; u=https://ghproxy.net/https://raw.githubusercontent.com/kanshurichard/GoHomeEasy/feature/router-backend/deploy/entry-cn.sh; if command -v curl >/dev/null; then curl -fsSL -o $f $u; else wget -O $f $u; fi && echo e6e4188480c2cd9b84a68a936c8168f548fc7caf8f6a87757304b248d6df10d5\ \ $f | sha256sum -c - && sh $f --cn)' }
```

</details>

<!-- install:end -->

**Open the HTTPS address printed by the installer** on your home network, for example `https://192.168.1.1:8788`. Use the actual router IP and port. If the preferred port is busy, the installer shows the alternative. Compare the self-signed certificate’s SHA-256 fingerprint with the installer output before entering the displayed admin key. Bookmark the address and save the key privately.

You can also continue in the CLI wizard. If neither source is reachable, use the offline instructions below.

## Can my home connection work?

The router makes an outbound connection to establish an external address and port, a technique called hole punching. If either changes, GoHomeEasy updates the subscription. Refresh it on your phone to find the new address.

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
2. For offline installation, extract the complete Linux kit. From its Linux folder on a Mac or Linux computer run the command below, then confirm the router address. This detects the router architecture, copies the matching package via SSH, verifies its digest, starts the service and opens the Chinese first-run wizard.

```sh
sh install-router.sh
```

If the kit is already on the router, run `sh install-linux.sh` there. For a small device run `sh install-linux.sh --print` first and copy only the named archive and SHA256SUMS alongside the script. Run it again to repair, upgrade or uninstall. Uninstall retains configuration and keys.

3. The first interactive launch and first web login start a four-step wizard. Use the default managed SS and TCP settings or keep Lucky or an existing proxy. Review the local ports and check the node status. Resume with `gohomeeasy wizard`, menu **9**, or **配置向导**. Use the HTTPS address shown at installation. Menu **8 → 1** retrieves the address and admin key.
4. Choose **Cloudflare** with a scoped API token, **AWS** with temporary credentials, or **AWS console template** to avoid putting AWS credentials on the router. See the [account and credentials guide](docs/CLOUD_EN.md). Review potential fees before confirming. Automatic setup tests access before syncing. You can also [deploy manually](docs/REFERENCE_EN.md#cloud-setup-and-migration), connect an existing endpoint or defer cloud setup.
5. Scan the QR code with a subscription-capable client or copy the private subscription URL from the final screen or menu **5 → 1**. The default is a **Clash/Mihomo proxy provider** with a YAML `proxies` list. Add it as a provider to an existing profile. Choose Base64 or raw links for clients that require them. Refresh, select the home proxy and turn off Wi-Fi. Open the NAS at its LAN address. Route only your home subnet through that proxy.
6. If stuck, choose **6 → 1** or run `gohomeeasy doctor`. Choose **6 → 2** for NAT diagnostics. Try traversal for NAT1–3. For NAT4 check router rewriting and multi-WAN routing before considering other options. An address by itself does not prove inbound reachability.

Keep admin and subscription ports private. Never forward the NAS management interface, router admin port or SSH directly. See [protocols, CLI and upgrades](docs/REFERENCE_EN.md) for details.
