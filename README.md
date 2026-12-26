# GoHomeEasy

**[中文上手指南 · 没有公网 IP，怎样在外面连回家？](README_CN.md)** · [Agent 部署](AGENTS.md) · [Technical reference](docs/REFERENCE_EN.md)

Access your home NAS from your phone when you are away. If you have no public IP or domain, start with Shadowsocks (SS). Quick setup generates the password and manages sing-box for you. If Lucky already works, keep it. An existing authenticated proxy can also be used.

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
