"""Lumen customer portal (training target). Intentionally trusts an unsigned cookie."""
import base64, json, sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from http.cookies import SimpleCookie

DATA = "/app/data/"

def read(name):
    try:
        with open(DATA + name) as f:
            return f.read().strip()
    except OSError:
        return "(not ready)"

PAGE = """<!doctype html><html lang="it"><head><meta charset="utf-8"><title>{title}</title>
<link rel="stylesheet" href="/static/style.css"></head><body><header><b>Lumen Grafica</b> · Portale clienti</header>
<main>{body}</main><script src="/static/app.js"></script></body></html>"""

JS = """// Portale clienti v2.1
const API = '/api/v1/stato';
// TODO(marco): rimuovere il vecchio endpoint /api/v0/utenti appena migrati i clienti
fetch(API).then(r => r.json()).then(d => console.log('stato', d));
"""

CSS = "body{font-family:sans-serif;margin:0}header{background:#c2410c;color:#fff;padding:12px 20px}main{padding:20px}"

class H(BaseHTTPRequestHandler):
    server_version = "LumenPortal/2.1"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("%s - %s\n" % (self.client_address[0], fmt % args))

    def send(self, code, body, ctype="text/html; charset=utf-8", extra=None):
        b = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(b)))
        self.send_header("X-Debug-Token", read("header.txt"))  # left on by mistake
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(b)

    def session(self):
        c = SimpleCookie(self.headers.get("Cookie", ""))
        if "sessione" not in c:
            return None
        try:
            return json.loads(base64.b64decode(c["sessione"].value + "=="))
        except Exception:
            return None

    def do_GET(self):
        p = self.path.split("?")[0]
        if p == "/":
            return self.send(200, PAGE.format(title="Portale clienti", body=
                "<h1>Benvenuto</h1><p>Accedi per vedere i tuoi progetti.</p><p><a href='/login'>Accedi</a></p>"
                "<!-- build 2.1.4 -->"))
        if p == "/static/app.js":
            return self.send(200, JS, "application/javascript")
        if p == "/static/style.css":
            return self.send(200, CSS, "text/css")
        if p == "/robots.txt":
            return self.send(200, "User-agent: *\nDisallow: /admin\n", "text/plain")
        if p == "/api/v1/stato":
            return self.send(200, json.dumps({"stato": "ok", "versione": "2.1.4"}), "application/json")
        if p == "/api/v0/utenti":
            return self.send(410, json.dumps({"errore": "endpoint dismesso"}), "application/json")
        if p in ("/dev", "/dev/"):
            return self.send(200, PAGE.format(title="dev", body="<h2>Appunti di sviluppo</h2><pre>" + read("dev.txt") + "</pre>"))
        if p == "/login":
            tok = base64.b64encode(json.dumps({"utente": "ospite", "ruolo": "ospite"}).encode()).decode()
            return self.send(302, "", extra={"Location": "/area", "Set-Cookie": "sessione=%s; Path=/" % tok})
        if p == "/area":
            s = self.session()
            if not s:
                return self.send(302, "", extra={"Location": "/login"})
            return self.send(200, PAGE.format(title="Area", body="<h2>Ciao %s</h2><p>Ruolo: %s</p><p>Nessun progetto attivo.</p>"
                % (s.get("utente", "?"), s.get("ruolo", "?"))))
        if p == "/admin":
            s = self.session()
            if not s or s.get("ruolo") != "admin":
                return self.send(403, PAGE.format(title="Vietato", body="<h2>403</h2><p>Solo amministratori.</p>"))
            return self.send(200, PAGE.format(title="Admin", body="<h2>Pannello amministrazione</h2><p>" + read("admin.txt") + "</p>"))
        return self.send(404, PAGE.format(title="404", body="<h2>404</h2>"))

ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
