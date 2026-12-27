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
sh deploy/test-commands.sh
for guide in README*.md; do
    sed "s|/download/v2.0.0-beta.1/|/download/$tag/|g" "$guide" > "$out/$guide"
done
cp GoHomeEasy_*.js "$out/"
sh deploy/commands.sh "$out" "$tag" > "$out/INSTALL.md"
cp "$out/INSTALL.md" "$out/INSTALL.txt"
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
