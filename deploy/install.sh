#!/bin/sh
# Run from an extracted, verified Linux package.
set -eu
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] || { echo "Run as root" >&2; exit 1; }
[ "$(uname -s)" = Linux ] || { echo "Linux only" >&2; exit 1; }
if [ -f /etc/rc.common ] && [ -f /lib/functions/procd.sh ]; then
    service=procd
    bin=/usr/bin/gohomeeasy
elif [ -d /run/systemd/system ] && command -v systemctl >/dev/null; then
    service=systemd
    bin=/usr/local/bin/gohomeeasy
else
    echo "No procd/systemd. Run ./gohomeeasy init and ./gohomeeasy serve manually." >&2
    exit 1
fi
./gohomeeasy help >/dev/null
umask 022
mkdir -p "$(dirname "$bin")"
umask 077
mkdir -p /etc/gohomeeasy
for item in /etc/gohomeeasy /etc/gohomeeasy/config.json /etc/gohomeeasy/config.json.lock; do
    if [ -L "$item" ]; then
        echo "Refusing a symlink at $item. Use a mounted directory for external storage." >&2
        exit 1
    fi
done
chmod 700 /etc/gohomeeasy
tmp="$bin.new.$$"
trap 'rm -f "$tmp"' EXIT
cp ./gohomeeasy "$tmp"
chmod 755 "$tmp"
mv -f "$tmp" "$bin"
if [ ! -e /etc/gohomeeasy/config.json ]; then
    "$bin" init >/dev/null
fi
if [ "${GHE_MANAGE_LAN:-0}" = 1 ]; then
    "$bin" web setup || echo "局域网管理暂未开启。"
fi
if ! id gohomeeasy >/dev/null 2>&1; then
    if command -v useradd >/dev/null; then
        useradd -r -M -d /nonexistent -s /bin/false gohomeeasy
    elif command -v adduser >/dev/null && [ "$service" = procd ]; then
        adduser -S -D -H -s /bin/false gohomeeasy
    fi
fi
if id gohomeeasy >/dev/null 2>&1; then
    chown -h gohomeeasy /etc/gohomeeasy /etc/gohomeeasy/config.json
    if [ -e /etc/gohomeeasy/config.json.lock ]; then
        chown -h gohomeeasy /etc/gohomeeasy/config.json.lock
    fi
elif [ "$service" = systemd ]; then
    echo "Create the system user gohomeeasy and rerun." >&2; exit 1
else
    echo "Warning: no useradd/adduser. procd will run as root." >&2
fi
if [ "$service" = procd ]; then
    cp openwrt.init /etc/init.d/gohomeeasy
    chmod 755 /etc/init.d/gohomeeasy
    /etc/init.d/gohomeeasy enable
    /etc/init.d/gohomeeasy restart
else
    cp gohomeeasy.service /etc/systemd/system/gohomeeasy.service
    chmod 644 /etc/systemd/system/gohomeeasy.service
    systemctl daemon-reload
    systemctl enable gohomeeasy
    systemctl restart gohomeeasy
fi
for i in 1 2 3 4 5; do
    if "$bin" status >/dev/null 2>&1; then
        shortcut=${bin%/*}/ghe
        if [ ! -e "$shortcut" ] && [ ! -L "$shortcut" ]; then ln -s "$bin" "$shortcut"; fi
        echo "✓ 服务已启动。输入 gohomeeasy 打开管理菜单，输入 gohomeeasy doctor 进行诊断。"
        exit 0
    fi
    sleep 1
done
echo "Service not ready. Check logread or journalctl -u gohomeeasy." >&2
exit 1
