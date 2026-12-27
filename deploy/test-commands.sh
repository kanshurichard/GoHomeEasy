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
cat > "$tmp/ssh" <<'SH'
#!/bin/sh
[ "$1" = -t ] && [ "$2" = root@router.test ] || exit 1
sh -c "$3"
SH
chmod +x "$tmp/ssh" "$tmp/curl"
export PATH="$tmp:$PATH"
sh deploy/commands.sh "$tmp/install.sh" cn > "$tmp/commands"
grep '^(' "$tmp/commands" > "$tmp/router"
grep '^printf ' "$tmp/commands" > "$tmp/mac"
grep '^ssh -t ' "$tmp/commands" | cut -d "'" -f2 > "$tmp/windows-remote"
cmp "$tmp/router" "$tmp/windows-remote"
sh -e "$tmp/router"
printf 'router.test\nrouter.test\n' | sh -e "$tmp/mac"
printf 'github\n--cn\ngithub\n--cn\n' > "$tmp/expected"
cmp "$tmp/expected" "$tmp/installed"
cmp "$tmp/expected" "$tmp/source"
echo '# untrusted modification' >> "$tmp/install.sh"
if sh -e "$tmp/router" > "$tmp/log" 2>&1; then exit 1; fi
cmp "$tmp/expected" "$tmp/installed"
echo "Release commands passed, tampered installer rejected"
