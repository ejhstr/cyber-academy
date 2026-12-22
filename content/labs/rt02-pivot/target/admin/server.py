#!/usr/bin/env python3
"""Internal admin panel for the pivot lab (host 10.66.72.20, internal net only).

It serves the flag - read LIVE from disk on every request so the lab manager can
re-plant it - to ANY client that can reach it. There is no authentication: the
only access "control" is the network location (CWE-923). That is exactly why a
pivot through the dual-homed jump host defeats it.
Standard library only; no third-party dependencies.
"""
from http.server import BaseHTTPRequestHandler, HTTPServer

FLAG_PATH = "/srv/admin/flag.txt"

PAGE = """<!doctype html>
<html lang="it">
<head><meta charset="utf-8"><title>Intranet - Pannello amministrativo</title>
<style>body{{font-family:system-ui,Arial,sans-serif;max-width:640px;margin:3rem auto;padding:0 1rem;color:#1b1b1f;line-height:1.5}}
h1{{font-size:1.5rem}} code,pre{{background:#f4f4f6;padding:.15rem .35rem;border-radius:4px}}
.muted{{color:#666;font-size:.9rem}}</style></head>
<body>
<h1>Pannello amministrativo interno</h1>
<p class="muted">Host <code>intranet-admin</code> (10.66.72.20) - rete interna 10.66.72.0/24.</p>
<p><strong>Solo uso interno.</strong> Questo servizio non e esposto verso l'esterno:
l'unico controllo di accesso e la posizione in rete.</p>
<p class="muted"><em>Internal use only.</em> This service is not exposed outside: the
only access control is the network location.</p>
<hr>
<h2>Token di manutenzione / maintenance token</h2>
<pre>{flag}</pre>
</body>
</html>
"""


def read_flag():
    try:
        with open(FLAG_PATH, "r", encoding="utf-8", errors="replace") as fh:
            return fh.read().strip()
    except OSError:
        return "(flag non disponibile / flag unavailable)"


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        body = PAGE.format(flag=read_flag()).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


if __name__ == "__main__":
    HTTPServer(("0.0.0.0", 8080), Handler).serve_forever()
