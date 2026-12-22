#!/bin/sh
# Internal admin panel on :8080 as the container's main process.
# Reachable only from the internal network 10.66.72.0/24 - i.e. only through a
# pivot on the jump host.
exec python3 /srv/admin/server.py
