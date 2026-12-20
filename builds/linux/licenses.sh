#!/bin/bash
# Copies the licenses of the system libraries that the binaries use, on Debian
# and Ubuntu. linuxdeployqt puts those libraries in the AppImage, but it misses
# the licenses of most of them.
# Usage: builds/linux/licenses.sh <folder> <binary ...>
set -eo pipefail

out=$1
shift

# /lib is a link to /usr/lib, and dpkg knows a file by only one of the two paths
package_of() {
  local path=${1#/usr}
  { dpkg -S "/usr$path" 2> /dev/null || dpkg -S "$path"; } | head -n 1 | sed 's/[:,].*//'
}

libraries=$(ldd "$@" | awk '$2 == "=>" && $3 ~ /^\// {print $3}' | sort -u)
for library in $libraries; do
  package=$(package_of "$library")
  mkdir -p "$out/$package"
  install -m 644 "/usr/share/doc/$package/copyright" "$out/$package/copyright"
done

# the copyright files refer to these for the full text
mkdir -p "$out/common-licenses"
for file in /usr/share/common-licenses/*; do
  install -m 644 "$file" "$out/common-licenses/"
done
