FROM python:3.12-slim-bookworm@sha256:632b142d1919e68b62ff253ce73cec78dc0ea7ae7809f096f50e36311ac3d0b2
ENV DEBIAN_FRONTEND=noninteractive
# Red Team path - capstone: recon -> RCE -> loot on a single web host.
#   HTTP (:80) exposes a "network diagnostics" panel whose /ping endpoint builds
#   a shell command from user input (CWE-78). The injected command runs as the
#   unprivileged `web` user and its output is returned in the HTTP response.
# The flag lives OUTSIDE anything the server serves (/opt/secrets/flag.txt), is
# owned by web:web (0640) and is reachable ONLY by running a command as `web`,
# i.e. through the injection. python:3.12-slim-bookworm is Debian-based and HAS
# python3. `ping` comes from iputils-ping (works unprivileged in the container).
RUN apt-get update && apt-get install -y --no-install-recommends iputils-ping \
 && rm -rf /var/lib/apt/lists/* \
 && useradd -r -s /usr/sbin/nologin web \
 && mkdir -p /app /opt/secrets \
 && chmod 755 /app /opt /opt/secrets \
 # Placeholder flag so the path/owner/mode exist in the image. The lab manager
 # re-plants the real value at start/reset (docker exec as root). It is NOT
 # served by any route: only an injected `cat` as the web user reads it.
 && printf '%s\n' 'ACADEMY{placeholder-rt05-rce}' > /opt/secrets/flag.txt \
 && chown web:web /opt/secrets/flag.txt && chmod 0640 /opt/secrets/flag.txt
COPY server.py /app/server.py
USER web
CMD ["python3", "-u", "/app/server.py"]
