#!/bin/bash
# Builds Fingertip.app. "build.sh dmg" also packages it as a disk image.
#
# hnsd, Unbound and OpenSSL are built from source and linked into one binary.
# Homebrew's libraries would only run on the macOS version they were built on.
set -eo pipefail

# make sure path is correct
# so that pwd points to main repo directory
[[ -e builds/macos/build.sh ]] || { echo >&2 "Please cd into fingertip repo before running this script."; exit 1; }

# the oldest version that Go 1.27 supports
export MACOSX_DEPLOYMENT_TARGET=13.0

hnsd_commit=0cb70e565b1b659bf85484e1a445825be306fda1
openssl_version=3.5.10
openssl_sha256=809c73022dfbda5dc7c6c6908cb838d59cbbace61c02f4e6b5cbf0b3c456ca03
unbound_version=1.26.3
unbound_sha256=9a5d920d9bfbfda561a9e14fad286f3d76906d037c5a152c75c895539da5df04

jobs=${JOBS:-$(sysctl -n hw.ncpu)}
app=$(pwd)/builds/macos/Fingertip.app
hnsd_path=$app/Contents/MacOS/hnsd
fingertip_path=$app/Contents/MacOS/fingertip
licenses=$app/Contents/Resources/Licenses

tmp_dir=$(mktemp -d)
trap 'rm -rf "$tmp_dir"' EXIT

# libraries that aren't part of macOS
foreign_libs() {
  otool -L "$1" | tail -n +2 | awk '{print $1}' | grep -vE '^(/usr/lib|/System)/' || true
}

# the oldest macOS version that a binary runs on
min_version() {
  otool -l "$1" | awk '/minos/ {print $2; exit}'
}

# fetch <name> <url> <sha256>
fetch() {
  curl -fsSL -o "$tmp_dir/$1.tar.gz" "$2"
  echo "$3  $tmp_dir/$1.tar.gz" | shasum -a 256 -c - > /dev/null
  mkdir "$tmp_dir/$1"
  tar -xf "$tmp_dir/$1.tar.gz" -C "$tmp_dir/$1" --strip-components 1
}

build_hnsd() {
  local deps=$tmp_dir/deps

  echo "Building OpenSSL $openssl_version ..."
  fetch openssl "https://github.com/openssl/openssl/releases/download/openssl-$openssl_version/openssl-$openssl_version.tar.gz" $openssl_sha256
  (
    cd "$tmp_dir/openssl"
    ./Configure "darwin64-$(uname -m)-cc" --prefix="$deps" --libdir=lib --openssldir=/private/etc/ssl \
      no-shared no-module no-tests no-apps no-docs no-autoload-config
    make -j "$jobs" build_libs
    make install_dev
  ) > "$tmp_dir/openssl.log" 2>&1 || { tail -40 "$tmp_dir/openssl.log"; exit 1; }

  echo "Building Unbound $unbound_version ..."
  fetch unbound "https://nlnetlabs.nl/downloads/unbound/unbound-$unbound_version.tar.gz" $unbound_sha256
  (
    cd "$tmp_dir/unbound"
    ./configure --prefix="$deps" --with-ssl="$deps" --with-libexpat="$(xcrun --show-sdk-path)/usr" \
      --with-libunbound-only --disable-shared --enable-static
    make -j "$jobs"
    make install
  ) > "$tmp_dir/unbound.log" 2>&1 || { tail -40 "$tmp_dir/unbound.log"; exit 1; }

  echo "Building hnsd ..."
  git clone -q https://github.com/handshake-org/hnsd "$tmp_dir/hnsd"
  (
    cd "$tmp_dir/hnsd"
    git checkout -q $hnsd_commit
    ./autogen.sh
    ./configure --with-unbound="$deps" LIBS="-L$deps/lib -lssl -lcrypto -lexpat"
    make -j "$jobs"
  ) > "$tmp_dir/hnsd.log" 2>&1 || { tail -40 "$tmp_dir/hnsd.log"; exit 1; }

  cp "$tmp_dir/hnsd/hnsd" "$hnsd_path.new"
  mv "$hnsd_path.new" "$hnsd_path"
}

rm -rf "$licenses.new"
if [ ! -e "$hnsd_path" ] || [ ! -e "$licenses/hnsd" ] || [ -n "$(foreign_libs "$hnsd_path")" ] ||
  [ "$(min_version "$hnsd_path")" != "$MACOSX_DEPLOYMENT_TARGET" ]; then
  build_hnsd
  builds/licenses.sh "$licenses.new" hnsd="$tmp_dir/hnsd" openssl="$tmp_dir/openssl" unbound="$tmp_dir/unbound"
else
  builds/licenses.sh "$licenses.new"
  cp -R "$licenses/hnsd" "$licenses/openssl" "$licenses/unbound" "$licenses.new/"
fi
rm -rf "$licenses"
mv "$licenses.new" "$licenses"

echo "Building fingertip ..."
go build -trimpath -o "$fingertip_path.new"
mv "$fingertip_path.new" "$fingertip_path"

for file in "$fingertip_path" "$hnsd_path"; do
  if [ -n "$(foreign_libs "$file")" ]; then
    echo "$file needs libraries that macOS doesn't have:" >&2
    foreign_libs "$file" >&2
    exit 1
  fi
  min=$(min_version "$file")
  if [ "$min" != "$MACOSX_DEPLOYMENT_TARGET" ]; then
    echo "$file needs macOS $min, want $MACOSX_DEPLOYMENT_TARGET" >&2
    exit 1
  fi
done

if [ "$1" = dmg ]; then
  echo "Packaging ..."
  version=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' main.go)
  dmg=builds/macos/Fingertip-v$version.dmg
  mkdir "$tmp_dir/dmg"
  rsync -a --exclude .gitignore --exclude Frameworks "$app" "$tmp_dir/dmg/"
  # without a Developer ID this only protects against damage, but Apple
  # silicon doesn't run unsigned code at all
  codesign --force --sign - "$tmp_dir/dmg/Fingertip.app/Contents/MacOS/hnsd"
  codesign --force --sign - "$tmp_dir/dmg/Fingertip.app"
  codesign --verify --deep --strict "$tmp_dir/dmg/Fingertip.app"
  ln -s /Applications "$tmp_dir/dmg/Applications"
  hdiutil create -quiet -ov -volname "Fingertip $version" -srcfolder "$tmp_dir/dmg" -format UDZO "$dmg"
  echo "Created $dmg"
fi
