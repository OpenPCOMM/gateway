#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-only
#
# Build the packages for all systems in the directory out. First use
# tools/get-page.sh.
#
#   tools/build.sh [LABEL]
#
#   LABEL   The version in the file names and in the program, for example
#           latest. The default is the number in VERSION.
set -eu
cd "$(dirname "$0")/.."
version=${1:-$(cat VERSION)}
test -f page/index.html || { echo "First start tools/get-page.sh." >&2; exit 1; }
rm -rf out
mkdir out
for target in windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 linux/amd64 linux/arm64; do
  system=${target%/*}
  name=openpcomm-gateway-$version-$(echo "$target" | sed 's|darwin|macos|; s|/|-|')
  program=openpcomm-gateway
  if [ "$system" = windows ]; then program=$program.exe; fi
  mkdir "out/$name"
  CGO_ENABLED=0 GOOS=$system GOARCH=${target#*/} go build -trimpath \
    -ldflags "-s -w -X main.version=$version" -o "out/$name/$program" .
  cp README.md LICENSE THIRD-PARTY.md "out/$name"
  (cd out && zip -qr "$name.zip" "$name")
  rm -r "out/$name"
done
(cd out && sha256sum ./*.zip | sed 's|\./||' > SHA256SUMS)
