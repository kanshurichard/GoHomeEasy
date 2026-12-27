#!/bin/sh
# Run only in a disposable, private Linux network, PID and mount namespace.
set -eu
[ "$$" = 1 ] || exit 1
mount --make-rprivate /
mount -t proc proc /proc
root=$(mktemp -d)
trap 'kill ${watch:-} ${app:-} 2>/dev/null || :; umount "$root/proc" 2>/dev/null && rm -rf "$root"' EXIT
tar -xf "$1" -C "$root"
mkdir -p "$root/tmp/run" "$root/tmp/lock" "$root/tmp/.uci" "$root/dev" "$root/proc" "$root/etc/gohomeeasy"
mount -t proc proc "$root/proc"
touch "$root/dev/null"
tar -xzf dist/gohomeeasy-linux-amd64.tar.gz --strip-components=1 -C "$root/usr/bin" gohomeeasy-linux-amd64/gohomeeasy
ip link set lo up
unshare -n sleep 300 &
peer=$!
sleep 1
test "$(readlink /proc/$peer/ns/net)" != "$(readlink /proc/self/ns/net)"
ip link add testwan type veth peer name sender
ip link set sender netns "$peer"
ip address add 10.19.0.1/24 dev testwan
nsenter -t "$peer" -n ip addr add 10.19.0.2/24 dev sender
nsenter -t "$peer" -n ip link set sender up
ip link set testwan up
ow() { chroot "$root" /bin/sh -c 'PATH=/usr/sbin:/usr/bin:/sbin:/bin; export PATH; exec "$@"' sh "$@"; }
ghe() { ow gohomeeasy "$@"; }
ow sh -c 'set -e; . /lib/functions.sh; user_add gohomeeasy "" "$(group_add_next gohomeeasy)" gohomeeasy /nonexistent /bin/false'
uid=$(ow id -u gohomeeasy)
gid=$(ow id -g gohomeeasy)
[ "$uid" -gt 0 ]
ghe init >/dev/null
chown -R "$uid:$gid" "$root/etc/gohomeeasy"
cat > "$root/etc/config/firewall" <<'FW'
config defaults
	option input 'ACCEPT'
	option output 'ACCEPT'
	option forward 'REJECT'

config zone
	option name 'wan'
	list device 'testwan'
	option input 'REJECT'
	option output 'ACCEPT'
	option forward 'REJECT'

# Keep the customer's existing redirect exactly as it is.
config redirect 'customer'
	option name 'My Proxy'
	option src 'wan'
	option proto 'tcp'
	option src_dport '14000'
	option dest_port '8400'
	option target 'DNAT'
FW
cp "$root/etc/config/firewall" "$root/tmp/baseline"
ow fw4 start
chroot "$root" /usr/bin/gohomeeasy firewall-watch &
watch=$!
chroot --userspec="$uid:$gid" "$root" /usr/bin/gohomeeasy serve &
app=$!
sleep 1
await_rule() {
    for i in $(seq 1 22); do
        if ow nft list chain inet fw4 dstnat_wan 2>/dev/null | grep -E "$1" >/dev/null; then return; fi
        sleep 1
    done
    ghe status
    ow nft list chain inet fw4 dstnat_wan || :
    exit 1
}
put() {
    echo "{\"id\":\"$1\",\"mode\":\"$2\",\"bind\":$3,\"target\":$4,\"password\":\"fixture-only\",\"forward\":\"openwrt\",\"stun\":\"127.0.0.1:3478\"}" | ghe put
}
await_rule 'tcp dport 14000 .*redirect to :?8400'
put home tcp 10000 8000
await_rule 'tcp dport 10000 .*redirect to :?8000'
python3 deploy/test-redirect.py "$peer" tcp 10000 8000
ghe redirect home --remove
for i in $(seq 1 12); do cmp -s "$root/etc/config/firewall" "$root/tmp/baseline" && break; sleep 1; done
cmp "$root/etc/config/firewall" "$root/tmp/baseline"
ghe redirect home --apply
await_rule 'tcp dport 10000 .*redirect to :?8000'
put home udp 10001 8001
await_rule 'udp dport 10001 .*redirect to :?8001'
python3 deploy/test-redirect.py "$peer" udp 10001 8001
if ow nft list chain inet fw4 dstnat_wan | grep -q 'dport 10000 '; then exit 1; fi
put duplicate tcp 14000 8401
sleep 5
ghe status | grep -q '冲突'
ghe delete duplicate
ghe delete home
await_rule 'tcp dport 14000 .*redirect to :?8400'
for i in $(seq 1 12); do cmp -s "$root/etc/config/firewall" "$root/tmp/baseline" && break; sleep 1; done
cmp "$root/etc/config/firewall" "$root/tmp/baseline"
# Respect unrelated changes being prepared in LuCI. Retry once committed/reverted.
ow uci set firewall.customer.name=Pending
put home tcp 10002 8002
sleep 4
cmp "$root/etc/config/firewall" "$root/tmp/baseline"
test "$(ow uci get firewall.customer.name)" = Pending
ow uci revert firewall.customer.name
await_rule 'tcp dport 10002 .*redirect to :?8002'
# Stop both procd instances, as on uninstall, then exercise cleanup twice.
kill "$app" "$watch"
wait "$app"
wait "$watch"
app=
watch=
# Exercise the packaged uninstall path. Only procd and the tty are fixtures.
cp dist/install-linux.sh "$root/tmp/uninstall.sh"
printf '#!/bin/sh\nexit 0\n' > "$root/etc/init.d/gohomeeasy"
chmod 755 "$root/etc/init.d/gohomeeasy"
printf 'REMOVE\n' > "$root/dev/tty"
if ow sh /tmp/uninstall.sh --verify --uninstall; then exit 1; fi
test -x "$root/usr/bin/gohomeeasy"
ow sh /tmp/uninstall.sh --uninstall
test ! -e "$root/usr/bin/gohomeeasy"
test ! -e "$root/etc/init.d/gohomeeasy"
test -f "$root/etc/gohomeeasy/config.json"
kill "$peer"
cmp "$root/etc/config/firewall" "$root/tmp/baseline"
if ow nft list chain inet fw4 dstnat_wan | grep -q 'dport 10002 '; then exit 1; fi
await_rule 'tcp dport 14000 .*redirect to :?8400'
echo 'OpenWrt UCI + fw4: non-root app, create, replace, conflict, delete and uninstall cleanup passed.'
