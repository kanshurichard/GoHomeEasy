#!/bin/sh
# From the repository root: sh deploy/build.sh [output] [platform ...]
set -eu
out=${1:-dist}
if [ "$#" -gt 0 ]; then shift; fi
if [ "$#" -eq 0 ]; then
    set -- amd64 arm64 armv7 armv6 armv5 mipsle mips 386 riscv64 loong64 mips64le mips64
fi
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export CGO_ENABLED=0 GOOS=linux GOMIPS=softfloat GOMIPS64=softfloat COPYFILE_DISABLE=1
for arch do
    case "$arch" in
        armv[567]) export GOARCH=arm GOARM="${arch#armv},softfloat" ;;
        amd64|arm64|mipsle|mips|386|riscv64|loong64|mips64le|mips64) export GOARCH="$arch" ;;
        *) echo "Unknown target $arch" >&2; exit 1 ;;
    esac
    name=gohomeeasy-linux-$arch
    echo "Building $name"
    mkdir "$tmp/$name"
    go build -buildvcs=false -trimpath -ldflags="-s -w" -o "$tmp/$name/gohomeeasy" .
    cp deploy/install.sh deploy/openwrt.init deploy/gohomeeasy.service LICENSE README*.md "$tmp/$name/"
    cp "$(go list -m -f '{{.Dir}}' golang.org/x/sys)/LICENSE" "$tmp/$name/LICENSE-x-sys"
    tar -czf "$out/$name.tar.gz" -C "$tmp" "$name"
    rm -rf "$tmp/$name"
done
cp deploy/install-linux.sh "$out/"
cd "$out"
if command -v sha256sum >/dev/null; then
    sha256sum gohomeeasy-linux-*.tar.gz > SHA256SUMS
else
    shasum -a 256 gohomeeasy-linux-*.tar.gz > SHA256SUMS
fi
