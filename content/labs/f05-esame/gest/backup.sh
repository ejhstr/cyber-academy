#!/bin/sh
# backup notturno delle fatture (eseguito da root)
tar czf /var/backups/gestionale/fatture-$(date +%u).tgz /home/officina/fatture 2>/dev/null
