#!/bin/sh
# Builds and publishes the npm packages for a release from GoReleaser's
# dist/ output: the platform packages first, then @adamsaul314/pluck, which
# depends on them. Versions already on npm are skipped, so a failed release
# can simply be re-run.
#
#   sh npm/publish.sh <version without v> [--dry-run]
set -eu
if [ $# -lt 1 ]; then
  echo "usage: sh npm/publish.sh <version without v> [--dry-run]" >&2
  exit 2
fi
version=$1
shift
# Prereleases (1.2.0-beta.1) go to the "next" dist-tag, so a plain
# `npm i @adamsaul314/pluck` keeps installing the latest stable release.
case $version in
*-*) set -- --tag next "$@" ;;
esac
cd "$(dirname "$0")/.."
node npm/build.mjs "$version" dist dist/npm

publish() {
  dir=$1
  shift
  name=$(node -p "require('./$dir/package.json').name")
  if npm view "$name@$version" version >/dev/null 2>&1; then
    echo "$name@$version is already on npm; skipping"
    return
  fi
  (cd "$dir" && npm publish --access public --provenance "$@")
}
for dir in dist/npm/pluck-*; do
  publish "$dir" "$@"
done
publish dist/npm/pluck "$@"
