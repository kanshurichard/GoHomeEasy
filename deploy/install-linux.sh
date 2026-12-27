#!/bin/sh
# Generated online installers embed release checksums here. No code from
# download mirrors is extracted until the selected archive has been verified.
set -eu
release=local
online=0
# BEGIN CHECKSUMS
checksums=''
# END CHECKSUMS

detect_arch() {
    [ "$(uname -s)" = Linux ] || { echo "请在 Linux 或 OpenWrt 上运行" >&2; exit 1; }
    case "$(uname -m)" in
        x86_64|amd64) arch=amd64 ;;
        i?86) arch=386 ;;
        aarch64|arm64) arch=arm64 ;;
        armv8l|armv7*) arch=armv7 ;;
        armv6*) arch=armv6 ;;
        armv5*) arch=armv5 ;;
        riscv64) arch=riscv64 ;;
        loongarch64|loong64) arch=loong64 ;;
        mips*)
            # Linux MIPS machine names can omit byte order and userland bitness.
            if command -v od >/dev/null; then
                bytes=$(od -An -tu1 -j4 -N2 /bin/sh | tr -d '[:space:]')
            elif command -v hexdump >/dev/null; then
                bytes=$(hexdump -s 4 -n 2 -e '2/1 "%u"' /bin/sh)
            else
                echo "MIPS 架构识别需要 od 或 hexdump" >&2; exit 1
            fi
            case "$bytes" in
                11) arch=mipsle ;; 12) arch=mips ;;
                21) arch=mips64le ;; 22) arch=mips64 ;;
                *) echo "无法识别固件位宽或字节序" >&2; exit 1 ;;
            esac ;;
        *) echo "暂不支持 $(uname -m)" >&2; exit 1 ;;
    esac
    name=gohomeeasy-linux-$arch
    file=$name.tar.gz
}

download_file() {
    if command -v curl >/dev/null; then
        curl -fSL --proto '=https' --proto-redir '=https' --connect-timeout 15 --max-time 600 --retry 2 -o "$2" "$1"
    elif command -v wget >/dev/null; then
        wget -O "$2" "$1"
    else
        echo "请先安装 curl 或 wget 及 CA 根证书" >&2; exit 1
    fi
}

remove_service() {
    echo "卸载将清理本程序自动创建且未被修改的 OpenWrt 规则。手动规则和旧版未标记规则请自行核对。"
    echo "将停止服务并删除 GoHomeEasy 程序，保留 /etc/gohomeeasy 下的配置、密钥和核心。"
    printf "输入 REMOVE 确认卸载，其他输入取消 › "
    read -r answer </dev/tty || exit 1
    [ "$answer" = REMOVE ] || exit 0
    if [ -f /etc/init.d/gohomeeasy ]; then
        /etc/init.d/gohomeeasy stop
        if [ -e /etc/gohomeeasy-fw.key ]; then
            if ! /usr/bin/gohomeeasy firewall-clean; then
                echo "规则清理失败，保留程序和启动项。请检查防火墙配置后重试卸载。" >&2
                return 1
            fi
        fi
        /etc/init.d/gohomeeasy disable
        rm -f /etc/init.d/gohomeeasy
        bin=/usr/bin/gohomeeasy
    elif [ -f /etc/systemd/system/gohomeeasy.service ]; then
        systemctl disable --now gohomeeasy.service
        rm -f /etc/systemd/system/gohomeeasy.service
        systemctl daemon-reload
        bin=/usr/local/bin/gohomeeasy
    else
        echo "没有找到本脚本安装的服务"; exit 1
    fi
    if [ "$(readlink "${bin%/*}/ghe" 2>/dev/null || true)" = "$bin" ]; then rm -f "${bin%/*}/ghe"; fi
    rm -f "$bin"
    echo "已卸载，配置仍然保留。"
}

install_main() {
    detect_arch
    menu=1
    source=github
    remove=0
    verify=0
    for arg in "$@"; do
        case "$arg" in
            --print) echo "$file"; return ;;
            --no-menu) menu=0 ;;
            --cn) source=cn ;;
            --verify) verify=1; menu=0 ;;
            --uninstall) remove=1 ;;
            *) echo "参数无效。支持 --print --verify --no-menu --cn --uninstall" >&2; exit 1 ;;
        esac
    done
    if [ "$verify" = 1 ] && [ "$remove" = 1 ]; then echo "--verify 和 --uninstall 不能同时使用" >&2; exit 1; fi
    if [ "$verify" = 0 ] && [ "$(id -u)" != 0 ]; then echo "请使用 root 身份运行" >&2; exit 1; fi
    if [ "$remove" = 1 ]; then remove_service; return; fi
    printf '\nGoHomeEasy %s · %s\n' "$release" "$arch"
    if [ "$menu" = 1 ] && [ -f /etc/gohomeeasy/config.json ] && ( : </dev/tty ) 2>/dev/null; then
        echo '从 beta.3 或更早版本升级时，旧版内置 STUN 节点会暂停。请核对防火墙，改为打洞端口直接转到代理端口，再编辑并保存节点。'
        printf '检测到已有配置。\n  1  升级或修复（保留配置）\n  2  打开管理菜单\n  3  卸载\n  0  退出\n请选择 › '
        read -r action </dev/tty
        case "$action" in
            1) : ;; 2) gohomeeasy menu </dev/tty; return ;;
            3) remove_service; return ;; *) return ;;
        esac
    fi
    umask 077
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    trap 'exit 1' HUP INT TERM
    if [ "$online" = 1 ]; then
        base=https://github.com/kanshurichard/GoHomeEasy/releases/download/$release
        if [ "$source" = cn ]; then base=https://ghproxy.net/$base; fi
        echo "正在从 $base 下载 $file"
        archive=$tmp/$file
        download_file "$base/$file" "$archive"
    else
        here=$(CDPATH= cd "$(dirname "$0")" && pwd)
        archive=$here/$file
        if [ -z "$checksums" ]; then checksums=$(cat "$here/SHA256SUMS"); fi
    fi
    [ -f "$archive" ] || { echo "找不到 $file" >&2; exit 1; }
    expected=$(printf '%s\n' "$checksums" | awk -v file="$file" '$2==file{print $1}')
    actual=$(sha256sum "$archive" | awk '{print $1}')
    [ "${#expected}" = 64 ] && [ "$expected" = "$actual" ] || { echo "SHA-256 校验失败，未安装" >&2; exit 1; }
    echo "✓ 安装包校验通过"
    if [ "$verify" = 1 ]; then return; fi
    tar -xzf "$archive" -C "$tmp"
    if [ "$menu" = 1 ] && ( : </dev/tty ) 2>/dev/null; then export GHE_MANAGE_LAN=1; fi
    sh "$tmp/$name/install.sh"
    rm -rf "$tmp"
    trap - EXIT
    if [ "$menu" = 1 ] && ( : </dev/tty ) 2>/dev/null; then
        PATH=/usr/local/bin:/usr/bin:$PATH
        GHE_WELCOME=1 gohomeeasy menu </dev/tty
    fi
}
install_main "$@"
