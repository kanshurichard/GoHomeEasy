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
sh deploy/commands.sh "$tmp/install.sh" cn > "$tmp/commands"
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
