#!/bin/sh
# Local builds by default. Only --publish uploads and creates a prerelease.
set -eu
cd "$(dirname "$0")/.."
tag=${1:-v2.0.0-beta.2}
case "$tag" in v[0-9]*) : ;; *) echo "Expected vX.Y.Z or vX.Y.Z-beta.N" >&2; exit 1 ;; esac
case "$tag" in *[!A-Za-z0-9.-]*) exit 1 ;; esac
mode=${2:---local}
case "$mode" in --local|--publish) : ;; *) exit 1 ;; esac
repo=kanshurichard/GoHomeEasy
if [ "$mode" = --publish ]; then
    command -v gh >/dev/null
    [ -z "$(git status --porcelain)" ] || { echo "Commit changes before publishing" >&2; exit 1; }
    gh auth status >/dev/null 2>&1
fi
go vet ./...
go test ./...
node cloud/build.mjs --check
node --test cloud/test.mjs
out=dist/$tag
mkdir -p "$out"
GHE_VERSION="$tag" sh deploy/build.sh "$out"
sh deploy/test-install.sh "$out"
sh deploy/test-commands.sh
sh deploy/update-guides.sh --check
cp INSTALL.md "$out/INSTALL.md"
cp INSTALL.md "$out/INSTALL.txt"
if command -v sha256sum >/dev/null; then
    digest=$(sha256sum "$out/install.sh" | awk '{print $1}')
else
    digest=$(shasum -a 256 "$out/install.sh" | awk '{print $1}')
fi
printf '%s %s\n' "$tag" "$digest" > "$out/channel.txt"
if [ "$mode" = --local ]; then
    echo "仅生成本地文件 ${out}，未上传。"
    exit 0
fi
# No branch is overwritten. Explicitly publish an annotated source tag and prerelease.
git tag -a "$tag" -m "GoHomeEasy $tag"
git push "https://github.com/$repo.git" "refs/tags/$tag"
gh release create "$tag" --repo "$repo" --verify-tag --prerelease \
    --title "GoHomeEasy $tag" --notes-file "$out/INSTALL.txt" \
    "$out"/install*.sh "$out"/gohomeeasy-linux-*.tar.gz "$out"/SHA256SUMS \
    "$out"/README*.md "$out"/GoHomeEasy_*.js "$out"/INSTALL.md "$out"/docs/GoHomeEasy-AWS.json
echo "预发布完成。验证远端 install.sh 后，将 $out/channel.txt 同步到 feature/router-backend 分支的 deploy/channel.txt 即可切换版本。"
