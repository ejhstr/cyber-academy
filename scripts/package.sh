#!/usr/bin/env bash
# Packs the program and its content into the download of a release, for who does not want to build it.
# Usage: make package (it builds bin/academy first)
set -euo pipefail
cd "$(dirname "$0")/.."
name=cyber-academy-linux-x86_64
[ -x bin/academy ] || { echo "build first: make build" >&2; exit 1; }
file -b bin/academy | grep -q 'x86-64' || { echo "bin/academy is not for x86-64" >&2; exit 1; }

# The program uses the C library of the computer it runs on: refuse one too new for Ubuntu 22.04 and Debian 12.
need=$(objdump -T bin/academy | grep -oE 'GLIBC_[0-9.]+' | sort -Vu | tail -n 1)
[ "$(printf '%s\nGLIBC_2.35\n' "$need" | sort -V | tail -n 1)" = GLIBC_2.35 ] || { echo "bin/academy needs $need: build it on an older system" >&2; exit 1; }
# Some new systems (Ubuntu 26.04 on GitHub) make programs that only recent processors can run: refuse those too.
if readelf -n bin/academy | grep 'x86-64-v[2-9]' >&2; then
  echo "bin/academy does not run on older processors: build it on an older system" >&2; exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/cyber-academy/bin" dist
install -m 0755 bin/academy "$work/cyber-academy/bin/academy"
# only files that are in the repository, so nothing private of this folder can end up in the download
git ls-files -z -- content deploy docs '*.md' LICENSE LICENSES THIRD_PARTY_LICENSES.txt ':!docs/images' ':!web' ':!.github' |
  tar --null --files-from=- -cf - | tar -xf - -C "$work/cyber-academy"
# same files in, same archive out: fixed order, owner and date
tar -C "$work" --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$(git log -1 --format=%ct)" -cf - cyber-academy |
  gzip -9n > "dist/$name.tar.gz"
(cd dist && sha256sum "$name.tar.gz" > "$name.tar.gz.sha256")
ls -l dist
