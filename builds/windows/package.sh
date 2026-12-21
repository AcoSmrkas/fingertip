#!/bin/bash
# Makes the installer from the files that build.sh puts in builds/windows/app.
# Runs on Windows, in Git Bash, and needs WiX 3.
set -eo pipefail
cd "$(dirname "$0")"

wix=${WIX:?WiX 3 is not installed}/bin
version=$(sed -n 's/^const Version = "\([^"]*\)".*/\1/p' ../../main.go)

tmp_dir=$(mktemp -d)
trap 'rm -rf "$tmp_dir"' EXIT

"$wix/heat" dir app -nologo -gg -srd -sreg -scom -sfrag -cg Files -dr INSTALLDIR -var var.App -out "$tmp_dir/files.wxs"
"$wix/candle" -nologo -arch x64 -ext WixUtilExtension -dVersion="$version" -dApp=app -out "$tmp_dir/" \
  templates/fingertip.wxs templates/WixUI_HK.wxs "$tmp_dir/files.wxs"
# these checks are about sharing a profile between computers, which the local
# app data folder isn't
"$wix/light" -nologo -sice:ICE38 -sice:ICE64 -sice:ICE91 -ext WixUtilExtension -ext WixUIExtension \
  -spdb -out "Fingertip-v$version.msi" "$tmp_dir"/*.wixobj
echo "Created builds/windows/Fingertip-v$version.msi"
