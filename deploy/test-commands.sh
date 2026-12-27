#!/bin/sh
# Run generated Linux commands with an inert installer, no live downloads.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tmp=$(cd "$tmp" && pwd)
export GHE_TMP=$tmp
cat > "$tmp/install.sh" <<'SH'
#!/bin/sh
echo "${1:-github}" >> "$GHE_TMP/installed"
SH
cat > "$tmp/curl" <<'SH'
#!/bin/sh
case $4 in
    https://ghproxy.net/https://raw.githubusercontent.com/*) echo --cn ;;
    https://raw.githubusercontent.com/*) echo github ;;
    *) exit 1 ;;
esac >> "$GHE_TMP/source"
cp "$GHE_TMP/install.sh" "$3"
SH
cat > "$tmp/route" <<'SH'
#!/bin/sh
echo "gateway: ${GHE_GATEWAY-192.168.20.1}"
SH
cat > "$tmp/ssh" <<'SH'
#!/bin/sh
[ "$1" = -t ] || exit 1
echo "$2" >> "$GHE_TMP/hosts"
sh -c "$3"
SH
chmod +x "$tmp/ssh" "$tmp/curl" "$tmp/route"
export PATH="$tmp:$PATH"
sh deploy/commands.sh "$tmp/install.sh" cn "$tmp/install.sh" > "$tmp/commands"
grep '^(cd ' "$tmp/commands" > "$tmp/router"
grep '^(g=' "$tmp/commands" > "$tmp/mac"
grep '^& ' "$tmp/commands" | sed -e "s/^.*'[(]cd /(cd /" -e "s/)' }$/)/" > "$tmp/windows-remote"
cmp "$tmp/router" "$tmp/windows-remote"
sh -e "$tmp/router"
printf '\nnot-an-ip\n192.168.20.8\n' | sh -e "$tmp/mac"
head -1 "$tmp/mac" > "$tmp/first"
printf '\n10.0.0.9\n' | GHE_GATEWAY='' sh -e "$tmp/first"
printf 'q\n' | sh -e "$tmp/first"
printf 'root@192.168.20.1\nroot@192.168.20.8\nroot@10.0.0.9\n' > "$tmp/expected-hosts"
cmp "$tmp/hosts" "$tmp/expected-hosts"
printf 'github\n--cn\ngithub\n--cn\ngithub\n' > "$tmp/expected"
cmp "$tmp/expected" "$tmp/installed"
cmp "$tmp/expected" "$tmp/source"
echo '# untrusted modification' >> "$tmp/install.sh"
if sh -e "$tmp/router" > "$tmp/log" 2>&1; then exit 1; fi
cmp "$tmp/expected" "$tmp/installed"
echo "Release commands passed, tampered installer rejected"

# A stale CDN response cannot override the mirror hint. A malicious or
# inconsistent hint cannot authorize its own installer.
hash=$(sha256sum "$tmp/install.sh" | awk '{print $1}')
printf 'v1.0 %s\n' "$hash" > "$tmp/live"
printf 'v0.9 %s\n' "$hash" > "$tmp/stale"
cat > "$tmp/curl" <<'SH'
#!/bin/sh
while [ "$1" != -o ]; do shift; done
case "$3" in
    */releases/download/v1.0/install.sh) cp "$GHE_TMP/install.sh" "$2" ;;
    https://ghproxy.net/*) cp "$GHE_TMP/live" "$2" ;;
    https://fastly.jsdelivr.net/*) cp "$GHE_TMP/stale" "$2" ;;
    https://cdn.jsdelivr.net/*) test -z "${MISMATCH:-}" && cp "$GHE_TMP/live" "$2" ;;
    *) exit 1 ;;
esac
SH
sh deploy/entry-cn.sh --cn
if MISMATCH=1 sh deploy/entry-cn.sh --cn >"$tmp/mismatch.log" 2>&1; then exit 1; fi
echo --cn >> "$tmp/expected"
cmp "$tmp/expected" "$tmp/installed"
echo 'Mirror channel cross-check passed'
