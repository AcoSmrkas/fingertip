#!/bin/bash
# Builds fingertip.exe and hnsd.exe for Windows in builds/windows/app. Runs on
# Debian or Ubuntu. package.sh then makes the installer, on Windows.
#
# hnsd, Unbound and OpenSSL are built from source and linked into one binary,
# like on macOS.
set -eo pipefail

# make sure path is correct
# so that pwd points to main repo directory
[[ -e builds/windows/build.sh ]] || { echo >&2 "Please cd into fingertip repo before running this script."; exit 1; }

hnsd_commit=0cb70e565b1b659bf85484e1a445825be306fda1
openssl_version=3.5.10
openssl_sha256=809c73022dfbda5dc7c6c6908cb838d59cbbace61c02f4e6b5cbf0b3c456ca03
unbound_version=1.26.3
unbound_sha256=9a5d920d9bfbfda561a9e14fad286f3d76906d037c5a152c75c895539da5df04

host=x86_64-w64-mingw32
jobs=${JOBS:-$(nproc)}
app=$(pwd)/builds/windows/app

tmp_dir=$(mktemp -d)
trap 'rm -rf "$tmp_dir"' EXIT

# libraries that aren't part of Windows
foreign_libs() {
  $host-objdump -p "$1" | sed -n 's/.*DLL Name: //p' |
    grep -viE '^(advapi32|bcrypt|crypt32|gdi32|iphlpapi|kernel32|msvcrt|ole32|psapi|shell32|user32|userenv|ws2_32)\.dll$' || true
}

# fetch <name> <url> <sha256>
fetch() {
  curl -fsSL -o "$tmp_dir/$1.tar.gz" "$2"
  echo "$3  $tmp_dir/$1.tar.gz" | sha256sum -c - > /dev/null
  mkdir "$tmp_dir/$1"
  tar -xf "$tmp_dir/$1.tar.gz" -C "$tmp_dir/$1" --strip-components 1
}

build_hnsd() {
  local deps=$tmp_dir/deps

  echo "Building OpenSSL $openssl_version ..."
  fetch openssl "https://github.com/openssl/openssl/releases/download/openssl-$openssl_version/openssl-$openssl_version.tar.gz" $openssl_sha256
  (
    cd "$tmp_dir/openssl"
    # only admins can write to the openssldir
    ./Configure mingw64 --cross-compile-prefix=$host- --prefix="$deps" --libdir=lib \
      --openssldir="C:/Program Files/Common Files/SSL" \
      no-shared no-module no-tests no-apps no-docs no-autoload-config
    make -j "$jobs" build_libs
    make install_dev
  ) > "$tmp_dir/openssl.log" 2>&1 || { tail -40 "$tmp_dir/openssl.log"; exit 1; }

  echo "Building Unbound $unbound_version ..."
  fetch unbound "https://nlnetlabs.nl/downloads/unbound/unbound-$unbound_version.tar.gz" $unbound_sha256
  (
    cd "$tmp_dir/unbound"
    # configure insists on expat, but only a tool that isn't built needs it
    mkdir -p "$tmp_dir/no-expat/include"
    touch "$tmp_dir/no-expat/include/expat.h"
    ./configure --host=$host --prefix="$deps" --with-ssl="$deps" --with-libexpat="$tmp_dir/no-expat" \
      --with-libunbound-only --disable-shared --enable-static
    make -j "$jobs"
    make install
  ) > "$tmp_dir/unbound.log" 2>&1 || { tail -40 "$tmp_dir/unbound.log"; exit 1; }

  echo "Building hnsd ..."
  echo "1 24 \"$app/../hnsd.manifest\"" > "$tmp_dir/hnsd.rc"
  git clone -q https://github.com/handshake-org/hnsd "$tmp_dir/hnsd"
  (
    cd "$tmp_dir/hnsd"
    git checkout -q $hnsd_commit
    ./autogen.sh
    # without UTF-8 it crashes if the user name has letters that aren't in the
    # system's character set
    $host-windres -o "$tmp_dir/manifest.o" "$tmp_dir/hnsd.rc"
    ./configure --host=$host --with-unbound="$deps" LIBS="-L$deps/lib -lssl -lcrypto -lcrypt32 -lgdi32 -lws2_32"
    make -j "$jobs" LDFLAGS=-all-static LIB_UNBOUND="$tmp_dir/manifest.o -L$deps/lib -lunbound"
  ) > "$tmp_dir/hnsd.log" 2>&1 || { tail -40 "$tmp_dir/hnsd.log"; exit 1; }

  $host-strip -o "$app/hnsd.exe" "$tmp_dir/hnsd/hnsd.exe"
}

rm -rf "$app"
mkdir "$app"
build_hnsd

# after OpenSSL, which adds its own prefix to CC
export GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=$host-gcc
builds/licenses.sh "$app/Licenses" hnsd="$tmp_dir/hnsd" openssl="$tmp_dir/openssl" unbound="$tmp_dir/unbound"
mkdir "$app/Licenses/mingw-w64"
install -m 644 /usr/share/doc/mingw-w64-common/copyright "$app/Licenses/mingw-w64/"

echo "Building fingertip ..."
# Go adds the icon and the manifest from this file
$host-windres -I builds/windows -O coff -o rsrc_windows_amd64.syso builds/windows/fingertip.rc
go build -trimpath -ldflags "-H windowsgui -extldflags -static" -o "$app/fingertip.exe"

for file in "$app/fingertip.exe" "$app/hnsd.exe"; do
  if [ -n "$(foreign_libs "$file")" ]; then
    echo "$file needs libraries that Windows doesn't have:" >&2
    foreign_libs "$file" >&2
    exit 1
  fi
done
