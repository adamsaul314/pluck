#!/bin/sh
# Builds and publishes the npm packages for a release from GoReleaser's
# dist/ output: the platform packages first, then @adamsaul314/pluck, which
# depends on them.
#
#   sh npm/publish.sh <version without v> [--dry-run]
set -eu
version=$1
shift
# Prereleases (1.2.0-beta.1) go to the "next" dist-tag, so a plain
# `npm i @adamsaul314/pluck` keeps installing the latest stable release.
case $version in
*-*) set -- --tag next "$@" ;;
esac
node npm/build.mjs "$version" dist dist/npm
for dir in dist/npm/pluck-*; do
  (cd "$dir" && npm publish --access public --provenance "$@")
done
(cd dist/npm/pluck && npm publish --access public --provenance "$@")
