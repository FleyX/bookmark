#!/usr/bin/env bash
# Build a standalone site, or a local Linux image for one target architecture.
set -euo pipefail
cd "$(dirname "$0")/../.."
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
mkdir -p "$TMPDIR"
work=$(mktemp -d "$TMPDIR/build-site.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
output=${1:-$TMPDIR/bookmark}
image=
if [[ $output == --release ]]; then
    arches=(amd64 arm64)
elif [[ $output == --image ]]; then
    arch=${2:?指定 amd64 或 arm64}
    [[ $arch == amd64 || $arch == arm64 ]]
    image=${3:-bookmark-go:local}
    arches=("$arch")
elif [[ $output != /* ]]; then
    output="$PWD/$output"
fi

# Keep the development checkout untouched.
cp -r backend/{cmd,internal,go.mod,go.sum,release.go} "$work/"
cp backend/version.json "$work/"
site="$work/cmd/bookmark"
(cd frontend && pnpm build --outDir "$site/web")
# start-local.sh may have left a ZIP in Vite's public directory.
rm -f "$site/web/static/bookmarkBrowserPlugin.zip" "$site/web/static/version.json"
node extension/scripts/package-plugin.mjs "$site/plugin" "$work/version.json" https://bookmark.invalid
build() {
    (cd "$work" && CGO_ENABLED=0 go build -tags integrated -trimpath -ldflags="-s -w" -o "$1" ./cmd/bookmark)
}

if [[ $output != --release && -z $image ]]; then
    build "$output"
    exit
fi
for target in "${arches[@]}"; do
    mkdir -p "$work/image/$target"
    GOOS=linux GOARCH="$target" build "$work/image/$target/bookmark"
done
if [[ -n $image ]]; then
    docker buildx build --load --platform "linux/$arch" -t "$image" -f Dockerfile "$work/image"
else
    # The release workflow sends only these two files to BuildKit.
    mkdir -p "$TMPDIR/site-image"
    cp -r "$work/image/." "$TMPDIR/site-image/"
fi
