#!/usr/bin/env bash
# Only for historical comparison and generating MySQL V33 test fixtures.
set -euo pipefail
cd "$(dirname "$0")/.."
export TMPDIR="$PWD/.scratch/temp"
mkdir -p "$TMPDIR"
revision=e64549e4ada6866a70dc6b571bbf55a2784b11aa
if [[ $(git rev-parse --verify 'refs/tags/v1.6.0^{commit}') != "$revision" ]]; then
    echo "需要指向 $revision 的 v1.6.0 标签" >&2
    exit 1
fi
base="$TMPDIR/java-$revision"
jar=bookMarkService/web/target/bookmark-web-1.0-SNAPSHOT.jar
if [[ ! -f $base/$jar ]]; then
    work=$(mktemp -d "$TMPDIR/java-build.XXXXXXXX")
    trap 'rm -rf -- "$work"' EXIT
    git archive "$revision" bookMarkService bookmark_front/public/static/version.json | tar -x -C "$work"
    (cd "$work/bookMarkService" && JAVA_TOOL_OPTIONS="-Djava.io.tmpdir=$TMPDIR" mvn -q clean install) >&2
    test -f "$work/$jar"
    mv -T "$work" "$base" || test -f "$base/$jar"
fi
echo "$base"
