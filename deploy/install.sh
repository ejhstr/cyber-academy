#!/usr/bin/env bash
# Installs the academy binary and a systemd *user* service (no root needed).
# Run it again after an update: it replaces the binary and restarts the service.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$HOME/.local/bin"
UNIT_DIR="$HOME/.config/systemd/user"
UNIT="$UNIT_DIR/academy.service"

[ "$(id -u)" != 0 ] || { echo "run it as your own user, without sudo: the service is yours"; exit 1; }
# these have a meaning in the service file and in the shell that starts the service
plain() { case "$1" in *[\"\\%\$\`]*|*$'\n'*) echo "cannot use this value in a systemd service: $1"; exit 1;; esac; }
plain "$ROOT"; plain "$HOME"
case "$HOME" in *\ *) echo "your home folder has a space in its name: run the server by hand with: $ROOT/bin/academy serve"; exit 1;; esac

[ -x "$ROOT/bin/academy" ] || { echo "build first: make build"; exit 1; }
command -v systemctl >/dev/null || { echo "systemd not found: run the server by hand with: $ROOT/bin/academy serve"; exit 1; }
mkdir -p "$BIN" "$UNIT_DIR"
install -m 0755 "$ROOT/bin/academy" "$BIN/academy"

# Without the docker group the interface still works, only the labs cannot start.
in_docker=no
if id -nG "$USER" | tr ' ' '\n' | grep -qx docker; then in_docker=yes; fi

# `sg` gives the service the docker group right after usermod, without logging out first
start="$BIN/academy serve"
if [ "$in_docker" = yes ] && [ -x /usr/bin/sg ]; then
  start="/usr/bin/sg docker -c \"$BIN/academy serve\""
fi

# Settings: what the environment says now, otherwise what the installed service already has.
settings=""
for name in ACADEMY_TAILSCALE ACADEMY_PORT ACADEMY_DATA ACADEMY_IDLE_MINUTES ACADEMY_NEWS_HOURS; do
  value="${!name-$(sed -n "s/^Environment=\"$name=\(.*\)\"\$/\1/p" "$UNIT" 2>/dev/null || true)}"
  plain "$value"
  [ -z "$value" ] || settings+="Environment=\"$name=$value\""$'\n'
done

cat > "$UNIT" <<UNIT
[Unit]
Description=Cyber Academy (self-hosted security training)
After=network-online.target

[Service]
Environment="ACADEMY_CONTENT=$ROOT/content"
# To change a setting run the installer again, for example: ACADEMY_TAILSCALE=1 ./deploy/install.sh
${settings}ExecStart=$start
Restart=on-failure
RestartSec=5
# keep the platform itself small: labs run in Docker, outside this limit
MemoryMax=256M
Environment=GOMEMLIMIT=200MiB
Nice=5

[Install]
WantedBy=default.target
UNIT

systemctl --user daemon-reload
systemctl --user enable academy.service
systemctl --user restart academy.service
echo "✔ service installed and started"
echo "  labs and lessons are read from $ROOT/content: keep this folder,"
echo "  or run this script again after moving it"

case ":$PATH:" in *":$BIN:"*) ;; *) echo "! add $BIN to your PATH (e.g. in ~/.bashrc): export PATH=\"\$HOME/.local/bin:\$PATH\"";; esac

need=()
command -v docker >/dev/null || need+=("install Docker first: https://docs.docker.com/engine/install/")
[ "$in_docker" = yes ] || need+=("sudo usermod -aG docker $USER   # lets the academy start lab containers (this group is as powerful as root)")
[ "$(loginctl show-user "$USER" -p Linger --value 2>/dev/null)" = "yes" ] || need+=("sudo loginctl enable-linger $USER   # starts the service at boot, before you log in")
if [ ${#need[@]} -gt 0 ]; then
  echo; echo "To do yourself, once (then run this script again):"
  printf '  %s\n' "${need[@]}"
fi
sleep 1
"$BIN/academy" url || true
