#!/bin/sh
# Local builds by default. Only --publish uploads and creates a prerelease.
set -eu
cd "$(dirname "$0")/.."
tag=${1:-v2.0.0-beta.1}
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
cp README*.md GoHomeEasy_*.js "$out/"
url="https://github.com/$repo/releases/download/$tag/install.sh"
cat > "$out/INSTALL.txt" <<END
GoHomeEasy $tag
发布后可在路由器上以 root 身份运行，二选一。

curl -fsSL $url | sh
wget -qO- $url | sh

国内加速下载软件包（先从官方取得安装脚本）
curl -fsSL $url | sh -s -- --cn

只校验安装包，不安装
curl -fsSL $url | sh -s -- --verify

安装后运行 gohomeeasy 打开菜单。重新运行安装脚本可以升级、修复或卸载。
END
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
    "$out"/README*.md "$out"/GoHomeEasy_*.js
