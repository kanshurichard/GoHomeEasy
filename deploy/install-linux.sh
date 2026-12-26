#!/bin/sh
# Select a local GoHomeEasy package. sing-box uses its own runtime detection.
set -eu
cd "$(dirname "$0")"
[ "$(uname -s)" = Linux ] || { echo "Linux only" >&2; exit 1; }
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
        # ELF class and data encoding of the actual firmware userland.
        bytes=$(od -An -tu1 -j4 -N2 /bin/sh | tr -d '[:space:]')
        case "$bytes" in
            11) arch=mipsle ;;
            12) arch=mips ;;
            21) arch=mips64le ;;
            22) arch=mips64 ;;
            *) echo "Cannot identify MIPS ABI. Check /bin/sh ELF class and byte order." >&2; exit 1 ;;
        esac ;;
    *) echo "Unsupported architecture" >&2; exit 1 ;;
esac
name=gohomeeasy-linux-$arch
echo "$name.tar.gz"
[ "${1:-}" = "--print" ] && exit 0
[ "$(id -u)" = 0 ] || { echo "Run as root" >&2; exit 1; }
expected=$(awk -v file="$name.tar.gz" '$2==file{print $1}' SHA256SUMS)
actual=$(sha256sum "$name.tar.gz" | awk '{print $1}')
[ -n "$expected" ] && [ "$expected" = "$actual" ] || { echo "Checksum failed" >&2; exit 1; }
umask 077
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tar -xzf "$name.tar.gz" -C "$tmp"
sh "$tmp/$name/install.sh"
