#!/bin/sh
# Start the internal "admin bot" (a periodic victim that opens the guestbook,
# like a cron job) in the background, then run the web server in the foreground
# as the container's main process. Both run as the unprivileged 'web' user.
python3 -u /app/bot.py &
exec python3 -u /app/server.py
