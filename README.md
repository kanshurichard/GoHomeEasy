# GoHomeEasy · Direct access to your home network without a public IPv4 address

**GoHomeEasy is designed for households without a public IPv4 address.** Connect back to your home LAN from a phone or laptop to watch a video, download files from your NAS or reach another device at its usual local address.

The default **Shadowsocks (SS) connection uses TCP over IPv4**. It avoids UDP-specific throttling and works on IPv4-only networks. Once connected, files travel directly between home and your device. The cloud service only distributes subscription updates.

**[中文上手指南 · 没有公网 IP，也能直连回家](README_CN.md)** · [Agent 部署](AGENTS.md) · [Technical reference](docs/REFERENCE_EN.md)

> **Already have a public IPv4 address and a reachable fixed port?** You can skip GoHomeEasy. Use dynamic DNS (DDNS) to track IP changes and point the port at an authenticated VPN or proxy. With a static public IP, even DDNS is optional. Keep NAS and router management pages private.

## Can my home connection work?

The router makes an outbound connection to establish an external address and port, a technique called hole punching. If either changes, GoHomeEasy updates the subscription. Refresh it on your phone to find the new address.

**Try NAT1, NAT2 or NAT3 first.** These are common on home networks. The project author has successfully used Lucky with all three. Keep Lucky if it already works, or try the built-in option. The practical test is to turn off Wi-Fi and open your home NAS from your phone.

**NAT4** can assign a different external port for each destination. Your phone cannot reuse a single mapping on that path. Check for local firewall port rewriting, pin a single WAN and repeat the test with **6 → 2**. The diagnostic tests UDP, so verify TCP separately.

## What does the default setup solve?

| Problem | How GoHomeEasy helps |
| --- | --- |
| Streaming stalls despite a direct connection. [Tailscale](https://tailscale.com/docs/reference/connection-types) and [ZeroTier](https://docs.zerotier.com/relay/) normally connect directly over UDP. Some networks [heavily throttle UDP](https://mao.fan/article/516), and failed direct connections can fall back to relays. | **Direct TCP.** The default Shadowsocks (SS) profile carries TCP applications over TCP, avoiding UDP-specific traffic shaping. Home upload capacity and other network limits still apply. |
| Your home has IPv6 but the hotel or office Wi-Fi only has IPv4. | **IPv4 traversal.** Once the mapping works, your phone can connect from an IPv4-only network. No end-to-end IPv6 requirement. |
| A tunnel that always relays traffic has a bandwidth cap or charges for transfers. | **Direct data transfers.** With a successful direct connection, a 10 GB file goes from your NAS to your device. The subscription service handles endpoint updates and credentials without carrying the file. |

Start with **SS and managed sing-box**. Quick setup generates a password and installs the proxy. No custom domain or certificate is required. Protect the subscription URL and your cloud account.

## Start at home

1. Check that the NAS opens over home Wi-Fi and note its LAN address. You need root SSH access to a Linux or OpenWrt device at home. Budget about 250 MiB free for managed sing-box and updates.
2. Extract the complete Linux kit. From its Linux folder on a Mac or Linux computer run the command below, replacing the router address. This detects the router architecture, copies the matching package via SSH, verifies its digest, starts the service and opens the Chinese menu.

```sh
sh install-router.sh root@192.168.1.1
```

If the kit is already on the router, run `sh install-linux.sh` there. For a small device run `sh install-linux.sh --print` first and copy only the named archive and SHA256SUMS alongside the script. Run it again to repair, upgrade or uninstall. Uninstall retains configuration and keys.

3. Run `gohomeeasy` whenever you need the menu. Choose **1** for quick SS setup. Select built-in traversal, Lucky, or an existing public address. Use **2** to configure a pre-existing proxy instead. Choose **3** to switch between GitHub and a third-party download mirror. Use **6 → 3** to see when the node has an address.
4. For [automatic provisioning](docs/CLOUD.md) choose **4 → 5** for a scoped Cloudflare token, or **4 → 6** for AWS credentials. Review the resource and billing notice before confirming. The router connects automatically after checking access. For manual setup choose **4 → 4** to generate separate cloud write and read keys. Deploy a [Worker or Lambda](docs/REFERENCE_EN.md#cloud-setup-and-migration) with a platform-provided URL your phone can reach. Choose **4 → 1** to connect the router using the write key. The cloud stores proxy credentials and endpoints. It does not relay your NAS traffic.
5. Choose **5 → 1** and use the read key to create a private subscription URL. Import it in your phone client, refresh, select the home proxy and turn off Wi-Fi. Open the NAS at its LAN address. Route only your home subnet through that proxy. With a stable reachable endpoint you can instead retrieve the subscription locally over SSH.
6. If stuck, choose **6 → 1** or run `gohomeeasy doctor`. Choose **6 → 2** for NAT diagnostics. Try traversal for NAT1–3. For NAT4 check router rewriting and multi-WAN routing before considering other options. An address by itself does not prove inbound reachability.

Keep ports 8787 and 8788 private. Use **8** for SSH tunnel instructions. Never forward the NAS management interface, router admin port or SSH directly. See [protocols, CLI and upgrades](docs/REFERENCE_EN.md) for details.
