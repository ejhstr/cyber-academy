#!/bin/sh
# Installs Kali packages. One that has disappeared from Kali is skipped and listed in
# /etc/academy-missing-tools, so it cannot stop the whole box from being built.
set -eu
export DEBIAN_FRONTEND=noninteractive
apt-get update
have=
for p in "$@"; do
  if apt-cache show "$p" >/dev/null 2>&1; then
    have="$have $p"
  else
    echo "$p" >> /etc/academy-missing-tools
    echo "!! not in this Kali release, skipped: $p"
  fi
done
# shellcheck disable=SC2086
apt-get install -y --no-install-recommends $have
apt-get clean
rm -rf /var/lib/apt/lists/*
