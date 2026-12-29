# GoHomeEasy

English · [中文安装与迁移指南](../README_CN.md)

GoHomeEasy helps households without public IPv4 reach their home LAN directly. If you already have a reachable public IPv4 address and a fixed inbound port, DDNS plus an authenticated VPN or proxy is sufficient without GoHomeEasy. Run the Go service on OpenWrt or Linux, or keep using Lucky directly with a Cloudflare Worker or AWS Lambda. Use managed **sing-box** for automatic server installation and updates, or keep an existing authenticated proxy. GoHomeEasy maintains STUN mappings and publishes subscription links.

## Quick start

For automatic selection, run `sh install-linux.sh` as root in a trusted Linux package directory containing SHA256SUMS and the target archive. On storage-constrained routers first run `sh install-linux.sh --print` to identify the one archive to copy. Save the URL, fingerprint and key shown at installation and skip to step 3. To install manually, follow all steps below.

1. Check `uname -m` and choose a matching package. Use amd64 for x86_64, arm64 for aarch64, armv7 for armv7l and 386 for i686. Check firmware endianness for MIPS (mipsle for mipsel). ARM32 and MIPS packages use software floating point. Verify SHA256SUMS, available flash space, CA roots and system time. Extract in a private directory.
2. On the router, run the following as root. Substitute your architecture.

```sh
tar xzf gohomeeasy-linux-amd64.tar.gz
cd gohomeeasy-linux-amd64
./gohomeeasy nat
GHE_MANAGE_LAN=1 sh install.sh
GHE_WELCOME=1 gohomeeasy menu
```

The installer enables and starts procd or systemd and preserves existing configuration. The installer creates a dedicated unprivileged gohomeeasy account. If both system tools and OpenWrt account functions are unavailable, installation stops. Create the account without login access and rerun setup. For other init systems run `./gohomeeasy init` once, then `./gohomeeasy serve`. Place `-config /private/path/config.json` before the command to override the default /etc/gohomeeasy/config.json (0600).

3. Open the router’s HTTPS address on the same home subnet, for example `https://192.168.1.1:8788`. Verify the self-signed certificate fingerprint against the installer output before signing in with the admin key. Keep the private key file next to the configuration secure.
4. Use **8 → 1** to retrieve the address and key. If occupied, admin port 8788 falls back to even ports starting at 18788. Local subscriptions and Lucky stay on loopback, using 8787 or odd ports starting at 18787. Use the actual ports shown. Fresh unattended installations default to loopback. Use `gohomeeasy web auto`, `gohomeeasy web 192.168.1.1` with your actual LAN IP, or `gohomeeasy web off` and restart the service for changes to take effect.
5. Add up to 64 uniquely named nodes using the UI or CLI. For off-site access, upload to your own HTTPS endpoint or expose only subscription GET requests through your own HTTPS reverse proxy to 127.0.0.1:8787. Disable query logging. Your phone needs to reach the subscription URL before connecting to the proxy.

## Managed sing-box

Select the GitHub release source or the optional third-party ghproxy.net mirror under **Device Settings → sing-box** (CLI **3 → 2**) before enabling a managed node. No automatic switching between sources. The service detects its **deployment machine** using the Linux kernel architecture and the running Go ABI, including MIPS endianness and soft float. Check the result with `gohomeeasy platform`; the browser architecture is irrelevant.

Choose the built-in server in the node form. SS with a blank password generates a random secret. UUIDs can also be generated. Example node.json:

```json
{"id":"home","managed":true,"type":"ss","mode":"tcp","bind":18001,"target":28001,"stun":"stun.nextcloud.com:3478"}
```

The first managed node triggers installation. Confirmed TCP and UDP nodes use an authenticated inbound on all IPv4 interfaces. Block direct WAN access to the original proxy port. Static and Lucky modes listen on all IPv4 interfaces on target, so review firewall rules. Managed Trojan, Hysteria2, VLESS and TLS-enabled VMess need a certificate chain and private key named after the node ID in the config directory, e.g. home.crt and home.key. Protect keys (0600) and grant the service user read access. Configure sni to match the certificate. Proxy credentials grant network access including the home LAN.

Use `gohomeeasy box github` or `gohomeeasy box cn` with optional trailing `manual` to disable periodic updates. Use `gohomeeasy box update` to check and reload. By default, the service starts with its verified cache, checks [official stable releases](https://github.com/SagerNet/sing-box/releases/latest) at startup and every 24 hours, and verifies the [GitHub asset SHA-256](https://docs.github.com/en/rest/releases/assets) independently of the selected mirror. When the API is unavailable it uses the bundled v1.14.11 manifest without downgrading and reports that freshness is unknown. Streaming extraction avoids saving the archive. The old core stays available until the replacement starts successfully. Check [upstream license and source](https://github.com/SagerNet/sing-box).

The core checks configuration via stdin before launch. Failed candidate starts trigger an attempt to restore the previous binary. All managed nodes share one process, so changes or a bad configuration can interrupt all managed nodes. Removing the last managed node stops the process and preserves the cache.

## NAT and forwarding

In [17NAS’s October 2026 visitor sample](https://17nas.com/nat-statistics.php?lang=en&period=2026-10), 78.5% of 5,251 mainland China observations showed endpoint-independent mapping, a characteristic shared by NAT1–3. These self-selected tests do not measure national household prevalence or hole-punch success rates. The project author has used Lucky successfully with all three types.


Run `gohomeeasy nat` without a config or daemon, or choose a server with `gohomeeasy nat stun.miwifi.com:3478`. The default is stun.voipgate.com:3478. The web UI streams the same diagnostic steps. The selected STUN service sees your source address and port. Use trusted services.

The test covers IPv4 UDP on the current path. It follows [RFC 5780 section 4](https://www.rfc-editor.org/rfc/rfc5780.html#section-4), checking filtering before contacting alternate endpoints, then comparing repeated mappings across two IPs and two ports on one socket.

- NAT1, NAT2 and NAT3 indicate independent mapping. Try traversal and verify from a separate network. Restrictive filters can require coordinated punching with the remote peer, which is outside this service.
- NAT4 means destination-dependent mapping. This UDP path cannot use a single STUN mapping for inbound access. Confirm on a single WAN and check router SNAT, port randomization and upstream NAT. Where readable, the tool checks matching /proc/net/nf_conntrack entries for local source rewriting and flags suspected false NAT4. It never changes firewall rules.
- Timeouts, missing alternate endpoints and changing public IPs are inconclusive. Filtering timeouts with successful direct checks may indicate NAT3 or a local firewall. Tests do not determine TCP behavior or globally disable nodes on other paths.

For built-in STUN, use an unused source port (`bind`) and a distinct authenticated proxy port (`target`). The STUN client keeps the mapping alive every 20 seconds. Only the gateway or Linux kernel forwards payloads. A loopback-only proxy cannot accept redirected traffic. Review interface and firewall access before saving. STUN nodes from beta.3 and earlier are paused until you save them again or submit the full node with `put`. Saving records `direct:true`.

### Main router redirects

For SS on 8000, set `bind=10000` and `target=8000`. Configure the WAN redirect to that local proxy. Keep normal STUN replies working.

- **Automatic OpenWrt redirects** are available in both wizards or via `"forward":"openwrt"`. A separate procd service manages redirects for the IPv4 `wan` zone. The web process runs unprivileged. Publication waits for synchronization. Managed proxies must listen first. For external proxies, verify the listening address, port and authentication yourself.
- **Changes and removal** retire unchanged rules created by this installation when editing ports, changing protocol, switching to manual, deleting a node or uninstalling through the installer. Stopping the service leaves persistent rules in place. Preview with `gohomeeasy redirect home1` using the actual ID. Append `--apply` for automatic mode or `--remove` for manual mode. Check `gohomeeasy status`. Manual mode requires a working redirect of your own.
- **If synchronization stalls**, commit or revert your own pending OpenWrt changes and allow time for retry. Edited or unverified rules and unmarked beta.4 entries may still expose ports. Review Network → Firewall → Port Forwards. Use manual mode for existing rules and custom zone names. Keep `/etc/gohomeeasy-fw.key` private and intact. If cleanup fails, resolve the issue and rerun uninstall.
- On Linux, `gohomeeasy redirect home1 --nft eth0` emits a dedicated IPv4 nftables table. Substitute your WAN interface. Save and inspect the output, validate with `nft -c -f FILE` and load with `nft -f FILE`. Use your distribution’s persistence mechanism and allow redirected traffic in INPUT. Remove only the dedicated table with `nft delete table ip TABLE`. Stopping the service does not remove system rules.

### NAS and other LAN hosts

Device Settings or CLI **3 → 1** applies a forwarding choice to all built-in TCP and UDP nodes after confirmation. Lucky and static nodes stay unchanged. Omit `forward` in `put` to inherit device settings on creation or keep existing rules when editing. New nodes without a device setting default to manual router forwarding. Scripts may specify `router`, `openwrt`, `manual` or `upnp` explicitly. For example, a new managed SS node with manual forwarding can be created with an unused ID.

```sh
gohomeeasy put <<'JSON'
{"id":"nas1","name":"Home NAS","managed":true,"type":"ss","mode":"tcp","forward":"manual","bind":18001,"target":28001,"stun":"stun.nextcloud.com:3478"}
JSON
gohomeeasy status
```

- With `manual`, forward WAN `bind` directly to NAS `target` using the same protocol (TCP 18001 to NAS TCP 28001 here). Replace old same-port rules. The app cannot create, verify or remove manual rules.
- With `upnp`, discovery is limited to the local private IPv4 default gateway on Linux. Only that gateway’s IGD advertisements and HTTP control URLs are accepted. The service requests a 600-second lease and renews at most 120 seconds apart. Conflicts, permanent-only mappings or unverified rules keep the node out of the subscription. Normal shutdown attempts to remove owned entries. After a power failure, allow the lease to expire.
- Confirm the suggested `lan_ip` from status on multi-interface or VPN hosts. A bridged VM should have its own LAN address. Port forwarding on one router cannot remove upstream NAT4. Use only one reporting device per cloud endpoint. Remove stale manual rules when retiring nodes and leave DMZ disabled.

## Nodes and CLI

Use a running daemon for these commands. Supply secrets through stdin or private files. A put replaces one node by ID. Use keys to view credentials. Rotate admin, read or write separately and update affected clients.

```sh
gohomeeasy status
gohomeeasy put < node.json
gohomeeasy cloud < cloud.json
gohomeeasy sync
gohomeeasy delete home
gohomeeasy rotate read
```

Example node.json

```json
{"id":"home","name":"Home","type":"ss","password":"replace-me","mode":"tcp","bind":18001,"target":8000,"stun":"stun.nextcloud.com:3478"}
```

Use mode static with ip and port for fixed addresses or DDNS. Use mode lucky to wait for a webhook. On the same host POST JSON to http://127.0.0.1:8787/ with Authorization header `Bearer LOCAL_WRITE_KEY` and body `{"id":"home","ip":"#{ip}","port":"#{port}"}`. The UI generates these values. Full legacy payloads can create Lucky nodes on the fly.

| Type | Configuration |
| --- | --- |
| ss | password, method defaults to chacha20-ietf-poly1305. One STUN node uses one transport |
| trojan | password, TCP with TLS |
| vless, vmess | uuid, TCP, set tls to true for TLS (recommended), VMess alterId 0 |
| hysteria2 | password, QUIC over UDP |

Use sni matching your certificate when the address changes. Advanced options such as Reality, WS, gRPC and plugins are outside the current profile. Use a compatible client and route only your home subnets through the proxy.

## Cloud setup and migration

Use [the cloud account guide](CLOUD_EN.md). The first-run wizard, local service and automatic deployments default to Clash. For manual installation choose one standalone script from the repository root. SS defaults to generic Base64 links and Clash defaults to a YAML proxies list for Mihomo. Both support all five node types.

- Cloudflare Workers: paste GoHomeEasy_CF_SS.js or GoHomeEasy_CF_Clash.js, bind KV_NAMESPACE and move any previously hardcoded key to a Worker Secret. [KV reads can lag across locations](https://developers.cloudflare.com/kv/concepts/how-kv-works/).
- AWS Lambda: paste GoHomeEasy_AWS_SS.js or GoHomeEasy_AWS_Clash.js into index.mjs on Node.js 24.x with index.handler. Use API Gateway for GET and POST at the same URL. Set TABLE_NAME to a DynamoDB table (default Subscription) with a string partition key id. Grant GetItem and [UpdateItem](https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/Expressions.UpdateExpressions.html) on this table. Older PutItem-only writers need a permission change.

Set SECRET_KEY for writes and READ_KEY for reads. Generate each independently with `openssl rand -hex 32`. For legacy deployments omitting READ_KEY falls back to SECRET_KEY and grants write capability to anyone who has the subscription. Separate them for new deployments.

For router uploads enter your HTTPS URL and SECRET_KEY in the UI or supply cloud.json as `{"url":"https://example.workers.dev/","key":"replace-with-cloud-write-key"}`. Use empty strings to disconnect. Each upload replaces the router snapshot, including credentials, and retries failures after 30 seconds. Use one router per cloud instance. Disconnecting leaves remote data intact. Protect local files, cloud storage and backups as plaintext credentials.

Lucky can still POST directly to the original cloud URL with Content-Type application/json and Authorization `Bearer YOUR_SECRET_KEY`. Give each rule a unique id and name.

```json
{"id":"home","name":"Home","ip":"#{ip}","port":"#{port}","method":"chacha20-ietf-poly1305","password":"replace-me"}
```

The legacy default id is default and type defaults to ss. Direct cloud updates require full credentials. POST `{"id":"home","delete":true}` to remove a direct entry. Direct entries override router entries with matching IDs. Duplicate names produce HTTP 409. Before the first new write, legacy data can be read in its original format. Back up and replay existing rules after upgrading.

Subscribe with `https://your-endpoint/?api_key=READ_KEY&format=clash`, substituting the actual key. Scan the QR code or paste the URL. Set format=base64 for legacy clients or format=raw for individual links. Use Bearer authorization instead of query keys where available. The local subscription endpoint uses the local Read key. Empty subscriptions return HTTP 204.

## Development

Go 1.23+ and Node.js 24. Regenerate all standalone scripts with `node cloud/build.mjs` after editing cloud/. The tests use local STUN peers, mock storage and a test HTTPS endpoint. Validate the actual firmware, cloud deployment and inbound connectivity separately.

```sh
go vet ./...
go test -race ./...
node cloud/build.mjs --check
node --test cloud/test.mjs
sh deploy/build.sh dist
```

Pass architecture names after dist to build a subset. Restart with `/etc/init.d/gohomeeasy restart` or `systemctl restart gohomeeasy`. Inspect logread or journalctl -u gohomeeasy.

<a id="space"></a>
## Storage

Measured binary sizes for GoHomeEasy v2.0.0-beta.2 and [official sing-box v1.14.11](https://github.com/SagerNet/sing-box/releases/tag/v1.14.11), in MiB. These are file sizes, not process memory.

| Platform | GoHomeEasy | Core | Combined | Temporary archive avoided |
| --- | ---: | ---: | ---: | ---: |
| ARM64 | 8.8 | 65.3 | 74.1 | 26.6 |
| x86-64 | 9.5 | 70.1 | 79.6 | 28.9 |
| ARMv7 | 9.3 | 63.4 | 72.6 | 22.8 |
| MIPS LE soft float | 10.4 | 73.3 | 83.6 | 21.7 |

Streaming writes only the selected executable and checks the complete archive digest before making it executable. Updates require space for a second core plus an 8 MiB reserve. Allow about 16 MiB in the temporary directory when installing GoHomeEasy itself. Select an existing proxy or use `gohomeeasy box system` to reuse `/usr/bin/sing-box` or `/usr/local/bin/sing-box` in a separate process with independent ports and configuration. The system manages updates for that binary.
