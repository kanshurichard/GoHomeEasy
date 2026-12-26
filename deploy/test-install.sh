#!/bin/sh
# Integration test for staged installers, without root or a real router.
set -eu
dist=$(cd "${1:-dist}" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/bin" "$tmp/router"
export GHE_FIXTURES="$dist" PATH="$tmp/bin:$PATH"
cat > "$tmp/bin/uname" <<'SH'
#!/bin/sh
case "$1" in -s) echo Linux ;; -m) echo "${MACHINE:-x86_64}" ;; esac
SH
cat > "$tmp/bin/curl" <<'SH'
#!/bin/sh
while [ "$1" != -o ]; do shift; done
case "$3" in
    https://github.com/kanshurichard/GoHomeEasy/releases/download/*|https://ghproxy.net/https://github.com/kanshurichard/GoHomeEasy/releases/download/*) : ;;
    *) exit 1 ;;
esac
cp "$GHE_FIXTURES/${3##*/}" "$2"
SH
cat > "$tmp/bin/ssh" <<'SH'
#!/bin/sh
case "$1" in -M) exit 0 ;; esac
[ "$3" = -O ] && exit 0
[ "$3" = -T ] && [ "$4" = root@router.test ] || exit 1
case "$5" in
    *--verify|*--print) cd "$GHE_MOCK";exec sh -c "$5" ;;
    *) exit 1 ;;
esac
SH
chmod +x "$tmp"/bin/*
export GHE_MOCK="$tmp/router"
[ "$(MACHINE=aarch64 sh "$dist/install-linux.sh" --print)" = gohomeeasy-linux-arm64.tar.gz ]
sh "$dist/install-linux.sh" --verify
sh "$dist/install.sh" --verify
cat "$dist/install.sh" | sh -s -- --cn --verify
sh "$dist/install-router.sh" router.test --verify
cp "$dist/install-linux.sh" "$tmp/"
echo bad > "$tmp/gohomeeasy-linux-amd64.tar.gz"
if sh "$tmp/install-linux.sh" --verify >"$tmp/tamper.log" 2>&1; then echo "Accepted a bad archive" >&2;exit 1; fi
grep -q 'SHA-256' "$tmp/tamper.log"
echo "Installer and tamper tests passed."
