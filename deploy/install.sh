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
create_user=0
if ! id gohomeeasy >/dev/null 2>&1; then
    create_user=1
    if command -v useradd >/dev/null; then
        useradd -r -M -d /nonexistent -s /bin/false gohomeeasy
    elif [ "$service" = procd ] && [ -f /lib/functions.sh ] && grep -q '^user_add()' /lib/functions.sh && grep -q '^group_add_next()' /lib/functions.sh; then
        (
            set +u
            . /lib/functions.sh
            gid=$(group_add_next gohomeeasy)
            [ -n "$gid" ] && [ "$gid" != 0 ] || exit 1
            user_add gohomeeasy "" "$gid" gohomeeasy /nonexistent /bin/false
        )
    elif command -v adduser >/dev/null && [ "$service" = procd ]; then
        adduser -S -D -H -s /bin/false gohomeeasy
    fi
fi
if id gohomeeasy >/dev/null 2>&1; then
    [ "$(id -u gohomeeasy)" != 0 ] || { echo "Refusing a privileged service account." >&2; exit 1; }
    chown -h gohomeeasy /etc/gohomeeasy /etc/gohomeeasy/config.json
    # Upgrades from a root-only installation need the existing TLS key and core.
    if [ "$service" = procd ] && [ "$create_user" = 1 ]; then
        core=/etc/gohomeeasy/sing-box
        if [ -d "$core" ] && [ ! -L "$core" ]; then
            for item in "$core"/current "$core"/sing-box-*; do
                if [ -f "$item" ] && [ ! -L "$item" ]; then chown -h gohomeeasy "$item"; fi
            done
            chown -h gohomeeasy "$core"
        fi
        for item in /etc/gohomeeasy/config.json.https.pem /etc/gohomeeasy/*.crt /etc/gohomeeasy/*.key; do
            if [ -f "$item" ] && [ ! -L "$item" ]; then chown -h gohomeeasy "$item"; fi
        done
    fi
    if [ -e /etc/gohomeeasy/config.json.lock ]; then
        chown -h gohomeeasy /etc/gohomeeasy/config.json.lock
    fi
else
    echo "请先创建无登录权限的 gohomeeasy 系统账号，再重新安装。" >&2; exit 1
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
