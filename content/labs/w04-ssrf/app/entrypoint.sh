#!/bin/sh
# Start the internal, loopback-only service in the background, then exec the
# public preview app as PID 1 so it receives the container's signals.
python3 -u /app/internal.py &
exec python3 -u /app/server.py
