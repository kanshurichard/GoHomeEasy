#!/bin/sh
# From the repository root: sh deploy/build.sh [output] [platform ...]
set -eu
release=${GHE_VERSION:-v2.0.0-beta.1}
case "$release" in v[0-9]*) : ;; *) exit 1 ;; esac
case "$release" in *[!A-Za-z0-9.-]*) exit 1 ;; esac
out=${1:-dist}
if [ "$#" -gt 0 ]; then shift; fi
if [ "$#" -eq 0 ]; then
    set -- amd64 arm64 armv7 armv6 armv5 mipsle mips 386 riscv64 loong64 mips64le mips64
fi
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
GOOS=$(go env GOHOSTOS) GOARCH=$(go env GOHOSTARCH) go build -o "$tmp/archive" deploy/archive.go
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
    go build -buildvcs=false -trimpath -ldflags="-s -w -X main.version=$release" -o "$tmp/$name/gohomeeasy" .
    cp deploy/install.sh deploy/openwrt.init deploy/gohomeeasy.service LICENSE "$tmp/$name/"
    # The command pins this archive's digest; link to release notes inside
    # the archive to avoid embedding a circular dependency.
    for guide in README*.md; do
        sed "s|(INSTALL.md)|(https://github.com/kanshurichard/GoHomeEasy/releases/tag/$release)|g;s|/download/v2.0.0-beta.1/|/download/$release/|g" "$guide" > "$tmp/$name/$guide"
    done
    cp "$(go list -m -f '{{.Dir}}' golang.org/x/sys)/LICENSE" "$tmp/$name/LICENSE-x-sys"
    cp "$(go list -m -f '{{.Dir}}' golang.org/x/term)/LICENSE" "$tmp/$name/LICENSE-x-term"
    cp "$(go list -m -f '{{.Dir}}' github.com/skip2/go-qrcode)/LICENSE" "$tmp/$name/LICENSE-qrcode"
    awsdir=$(go list -m -f '{{.Dir}}' github.com/aws/aws-sdk-go-v2)
    smithy=$(go list -m -f '{{.Dir}}' github.com/aws/smithy-go)
    cp "$awsdir/LICENSE.txt" "$tmp/$name/LICENSE-aws"
    cp "$awsdir/NOTICE.txt" "$tmp/$name/NOTICE-aws"
    cp "$smithy/LICENSE" "$tmp/$name/LICENSE-smithy"
    cp "$smithy/NOTICE" "$tmp/$name/NOTICE-smithy"
    cp -R docs AGENTS.md GoHomeEasy_*.js "$tmp/$name/"
    "$tmp/archive" "$tmp/$name" "$out/$name.tar.gz"
    rm -rf "$tmp/$name"
done
cp -R deploy/install-router.sh docs README*.md AGENTS.md GoHomeEasy_*.js "$out/"
script=$PWD/deploy/install-linux.sh
cd "$out"
if command -v sha256sum >/dev/null; then
    sha256sum gohomeeasy-linux-*.tar.gz > SHA256SUMS
else
    shasum -a 256 gohomeeasy-linux-*.tar.gz > SHA256SUMS
fi

for mode in 0 1; do
    if [ "$mode" = 0 ]; then dest=install-linux.sh; else dest=install.sh; fi
    awk -v ver="$release" -v mode="$mode" '
        /^release=local$/ { print "release=" ver; next }
        /^online=0$/ { print "online=" mode; next }
        /^checksums=/ {
            print "checksums=\047"
            while ((getline line < "SHA256SUMS") > 0) print line
            print "\047"
            next
        }
        {print}
    ' "$script" > "$dest"
    chmod +x "$dest"
done
