#!/bin/bash
# Copies the license of everything that ends up in the app to a folder.
# Usage: builds/licenses.sh <folder> [name=source-folder ...]
set -eo pipefail

out=$1
shift

# copy_licenses <name> <source folder> [find options]
copy_licenses() {
  local name=$1 dir=$2 file rel found=
  shift 2
  while IFS= read -r file; do
    rel=${file#"$dir"/}
    mkdir -p "$out/$name/$(dirname "$rel")"
    install -m 644 "$file" "$out/$name/$rel"
    # a patent grant comes on top of a license
    [[ $(basename "$file") == [Pp][Aa][Tt][Ee][Nn][Tt][Ss]* ]] || found=1
  done < <(find "$dir" "$@" -type f \( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' -o -iname 'PATENTS*' \) ! -name '*.go')
  if [ -z "$found" ]; then
    echo "No license found for $name in $dir" >&2
    exit 1
  fi
}

copy_licenses fingertip "$PWD" -maxdepth 1

# Homebrew keeps Go's license one folder up
goroot=$(go env GOROOT)
[ -e "$goroot/LICENSE" ] || goroot=$(dirname "$goroot")
copy_licenses go "$goroot" -maxdepth 1

# only the modules that are built into the app on this platform
modules=$(go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}={{.Dir}}{{end}}{{end}}' . | sort -u)
for module in $modules; do
  copy_licenses "${module%%=*}" "${module#*=}"
done

for source in "$@"; do
  copy_licenses "${source%%=*}" "${source#*=}" -maxdepth 3
done
