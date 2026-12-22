FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ENV DEBIAN_FRONTEND=noninteractive
# Red Team pivot lab - INTERNAL target host (attached to 10.66.72.0/24 ONLY).
#   It has no interface on the edge/DMZ network, so the attacker cannot reach it
#   directly: the only way in is a pivot through the dual-homed jump host.
#   Its single service is an internal admin panel (python http) on :8080 that
#   serves the flag to any client that can reach it on the internal network.
# Only what this host needs: python3 for the admin panel. No SSH: it is unreachable
# except via the pivot, and the lesson is reaching it, not logging in locally.
RUN apt-get update && apt-get install -y --no-install-recommends \
      python3 ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /srv/admin \
 # placeholder flag so path/owner/mode exist in the image; the lab manager re-plants
 # the real value at start/reset. The admin panel reads it LIVE from disk on each request.
 && printf '%s\n' 'ACADEMY{placeholder-rt02-pivot}' > /srv/admin/flag.txt \
 && chown root:root /srv/admin/flag.txt && chmod 0644 /srv/admin/flag.txt
COPY admin/server.py /srv/admin/server.py
RUN chmod 0644 /srv/admin/server.py
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
CMD ["/entrypoint.sh"]
