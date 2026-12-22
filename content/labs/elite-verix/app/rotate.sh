#!/bin/sh
# rotazione log intranet (eseguito da root)
find /var/log -maxdepth 1 -name '*.log' -size +10M -exec truncate -s 0 {} \; 2>/dev/null
