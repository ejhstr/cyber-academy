"""Portale Clienti (training target).

Two intentional access-control flaws:
  * /fattura?id=NNNN returns an invoice by id without checking it belongs to the
    logged-in user (CWE-639, IDOR);
  * /admin and /admin/export have no role check: any logged-in user reaches them
    (CWE-284, broken access control / forced browsing).

Login is real (password checked); the session cookie is a random token mapped to a
user id server-side. The weakness is in *authorization*, not authentication.
"""
import html
import http.cookies
import os
import secrets
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

DATA = "/app/data/"


def flag(name):
    try:
        with open(DATA + name) as f:
            return f.read().strip()
    except OSError:
        return "(non pronto)"


# accounts: id -> (user, password, display name)
USERS = {
    1002: ("mrossi", "autunno2025", "Mario Rossi"),
    1007: ("lbianchi", "bianchi!1", "Luca Bianchi"),
}

# invoices: id -> (owner id, customer label, amount, secret note)
# 1001 belongs to a client the logged-in user must NOT see: it carries the flag.
def invoices():
    return {
        5101: (1002, "Mario Rossi", "148,00", "Rinnovo hosting annuale."),
        5102: (1002, "Mario Rossi", "72,50", "Dominio .it, 2 anni."),
        5103: (1007, "Luca Bianchi", "1.240,00", "Consulenza dicembre."),
        5100: (9001, "Comune di Arzano - Settore IT", "18.900,00",
               "Contratto riservato. Codice di accesso al portale fornitori: " + flag("idor.txt")),
    }


CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#1e293b;background:#f8fafc}"
       "header{background:#1e3a5f;color:#fff;padding:14px 22px;display:flex;justify-content:space-between}"
       "header a{color:#cbd5e1;margin-left:16px;text-decoration:none}"
       "main{padding:22px;max-width:820px;margin:0 auto}"
       "table{border-collapse:collapse;width:100%;background:#fff}"
       "td,th{border:1px solid #e2e8f0;padding:8px 10px;text-align:left}"
       "input{padding:7px;width:220px}.btn{background:#1e3a5f;color:#fff;border:0;padding:8px 14px;cursor:pointer}"
       "pre{background:#0b1020;color:#d1fae5;padding:12px;border-radius:6px;overflow:auto}"
       "a{color:#1e3a5f}.muted{color:#64748b}")


def page(title, body, user=None):
    nav = "<a href='/'>Home</a>"
    if user:
        nav += "<a href='/fatture'>Le mie fatture</a><a href='/logout'>Esci (" + html.escape(user) + ")</a>"
    else:
        nav += "<a href='/login'>Accedi</a>"
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · Portale Clienti</title><style>" + CSS + "</style></head><body>"
            "<header><b>Ditta Verardi — Portale Clienti</b><nav>" + nav + "</nav></header>"
            "<main>" + body + "</main></body></html>")


SESSIONS = {}  # token -> user id


class H(BaseHTTPRequestHandler):
    server_version = "Portale/1.4"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("%s - %s\n" % (self.client_address[0], fmt % args))

    def uid(self):
        c = http.cookies.SimpleCookie(self.headers.get("Cookie", ""))
        if "sid" in c:
            return SESSIONS.get(c["sid"].value)
        return None

    def out(self, code, body, headers=None):
        b = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(b)))
        for k, v in (headers or []):
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(b)

    def redirect(self, where, headers=None):
        self.send_response(303)
        self.send_header("Location", where)
        for k, v in (headers or []):
            self.send_header(k, v)
        self.end_headers()

    def do_GET(self):
        u = urllib.parse.urlsplit(self.path)
        q = urllib.parse.parse_qs(u.query)
        uid = self.uid()
        name = USERS.get(uid, (None,))[0] if uid else None

        if u.path == "/":
            return self.out(200, page("Home",
                "<h2>Area riservata clienti</h2>"
                "<p>Accedi per consultare le tue fatture.</p>"
                "<p class='muted'>Per assistenza contatta l'ufficio amministrativo.</p>", name))

        if u.path == "/login":
            return self.out(200, page("Accedi",
                "<h2>Accedi</h2><form method='post' action='/login'>"
                "<p>Utente<br><input name='utente'></p>"
                "<p>Password<br><input name='password' type='password'></p>"
                "<button class='btn'>Entra</button></form>", name))

        if u.path == "/logout":
            return self.redirect("/", [("Set-Cookie", "sid=; Max-Age=0; Path=/")])

        if u.path == "/fatture":
            if not uid:
                return self.redirect("/login")
            rows = ""
            for fid, (owner, label, amount, _note) in sorted(invoices().items()):
                if owner == uid:
                    rows += ("<tr><td><a href='/fattura?id=" + str(fid) + "'>#" + str(fid) +
                             "</a></td><td>" + html.escape(label) + "</td><td>€ " + amount + "</td></tr>")
            return self.out(200, page("Fatture",
                "<h2>Le tue fatture</h2><table><tr><th>Numero</th><th>Intestatario</th>"
                "<th>Importo</th></tr>" + rows + "</table>"
                "<p class='muted'>Apri una fattura per vederne il dettaglio.</p>", name))

        if u.path == "/fattura":
            if not uid:
                return self.redirect("/login")
            try:
                fid = int(q.get("id", [""])[0])
            except ValueError:
                return self.out(400, page("Errore", "<h2>Numero non valido</h2>", name))
            inv = invoices().get(fid)
            if not inv:
                return self.out(404, page("Non trovata", "<h2>Fattura inesistente</h2>", name))
            owner, label, amount, note = inv
            # VULNERABLE (CWE-639): no check that `owner` == uid
            return self.out(200, page("Fattura #" + str(fid),
                "<h2>Fattura #" + str(fid) + "</h2>"
                "<table><tr><th>Intestatario</th><td>" + html.escape(label) + "</td></tr>"
                "<tr><th>Importo</th><td>€ " + amount + "</td></tr>"
                "<tr><th>Note</th><td>" + html.escape(note) + "</td></tr></table>"
                "<p class='muted'><a href='/fatture'>← Torna alle fatture</a></p>", name))

        if u.path == "/admin":
            # VULNERABLE (CWE-284): reachable by any logged-in user, no role check
            if not uid:
                return self.redirect("/login")
            rows = ""
            for i, (usr, _pw, disp) in sorted(USERS.items()):
                rows += "<tr><td>" + str(i) + "</td><td>" + usr + "</td><td>" + html.escape(disp) + "</td></tr>"
            return self.out(200, page("Admin",
                "<h2>Pannello amministrativo</h2>"
                "<p class='muted'>Solo personale autorizzato.</p>"
                "<table><tr><th>ID</th><th>Utente</th><th>Nome</th></tr>" + rows + "</table>"
                "<p><a href='/admin/export'>Esporta elenco completo</a></p>", name))

        if u.path == "/admin/export":
            if not uid:
                return self.redirect("/login")
            # VULNERABLE (CWE-284): the export carries an admin-only token
            return self.out(200, page("Export",
                "<h2>Esportazione</h2><pre>" +
                html.escape("# elenco fornitori + token amministrativo\nADMIN_TOKEN=" +
                            flag("admin.txt") + "\n") + "</pre>", name))

        return self.out(404, page("404", "<h2>404</h2>", name))

    def do_POST(self):
        u = urllib.parse.urlsplit(self.path)
        if u.path == "/login":
            ln = int(self.headers.get("Content-Length", 0))
            form = urllib.parse.parse_qs(self.rfile.read(ln).decode())
            usr = form.get("utente", [""])[0]
            pw = form.get("password", [""])[0]
            for i, (u2, p2, _d) in USERS.items():
                if usr == u2 and pw == p2:
                    tok = secrets.token_hex(16)
                    SESSIONS[tok] = i
                    return self.redirect("/fatture", [("Set-Cookie", "sid=" + tok + "; Path=/; HttpOnly")])
            return self.out(401, page("Accesso negato",
                "<h2>Credenziali errate</h2><p><a href='/login'>Riprova</a></p>"))
        return self.out(404, page("404", "<h2>404</h2>"))


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
