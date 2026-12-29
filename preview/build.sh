#!/bin/sh
# Build an offline browser demo without adding the simulator to the router.
set -eu
cd "$(dirname "$0")/.."
root=$PWD
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/cli" dist/preview
cp preview/*.js preview/*.css preview/*.html "$tmp/"
cd "$tmp"
python3 "$root/preview/makecli.py" "$root"
(
    cd cli
    gofmt -w main.go
    GOOS=js GOARCH=wasm go build -buildvcs=false -trimpath -ldflags="-s -w" -o ../menu.wasm .
    go list -m -f '{{.Dir}}' github.com/skip2/go-qrcode > ../qrcode-path
)
python3 "$root/preview/pack.py" "$root"
printf '%s\n' "$root/dist/preview/GoHomeEasy.html"
