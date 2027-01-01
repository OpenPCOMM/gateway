#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-only
#
# Put the web page of the PCOMM repository into the directory page.
#
#   tools/get-page.sh [DIRECTORY | --latest]
#
#   DIRECTORY   A page that you built, usually PCOMM/build/web/page. Without
#               it, the script downloads the release in page-version.txt and
#               compares it with page-sha256.txt.
#   --latest    Download the page of the newest commit in PCOMM.
set -eu
cd "$(dirname "$0")/.."
source=${1:-}
find page -mindepth 1 ! -name README.md -delete
releases=https://github.com/OpenPCOMM/PCOMM/releases/download
if [ "$source" = --latest ]; then
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  curl -fsSL --retry 3 --output-dir "$work" --remote-name-all \
    "$releases/latest-build/openpcomm-web.zip" "$releases/latest-build/SHA256SUMS"
  (cd "$work" && grep ' openpcomm-web.zip$' SHA256SUMS | sha256sum --check --quiet)
  unzip -q "$work/openpcomm-web.zip" -d page
  exit 0
fi
if [ -n "$source" ]; then
  cp -R "$source"/. page/
  exit 0
fi
archive=$(mktemp)
trap 'rm -f "$archive"' EXIT
curl -fsSL --retry 3 -o "$archive" \
  "$releases/web-v$(cat page-version.txt)/openpcomm-web.zip"
echo "$(cat page-sha256.txt)  $archive" | sha256sum --check --quiet
unzip -q "$archive" -d page
