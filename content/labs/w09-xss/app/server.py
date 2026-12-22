"""Bacheca di Supporto — messaggi pubblici (training target).

A public "support guestbook": anyone can POST a short message and every visitor
sees all stored messages on the home page. The one intentional flaw:

  * GET /  (and GET /messaggi) renders every stored message body **unescaped**
    straight into the HTML (CWE-79, Stored / Persistent Cross-Site Scripting).
    A message that contains <script>...</script> therefore runs in the browser
    of anyone who later views the page.

There is no real browser in this lab. Instead a tiny internal "admin bot"
(bot.py, started in the background by the entrypoint — same idea as a cron job)
plays the victim: every few seconds it opens this page and, when it finds a
stored payload that exfiltrates document.cookie to our own /steal sink, it does
exactly what a victim browser's JavaScript would do — GET /steal?c=<the admin's
real session-cookie value>.

Two helper endpoints make the attack observable without a browser:

  * GET /steal?c=<value>  appends <value> to /app/data/stolen.log. This is the
    "collector" the payload points at (here it is baked into the same app so the
    lab is self-contained and needs no external attacker server).
  * GET /stolen           returns /app/data/stolen.log, so the attacker can read
    whatever cookies the victim leaked.

The administrator's session-cookie VALUE is the flag. It is read fresh from
/app/data/admin_cookie.txt by the bot at request time, so the value planted by
the platform at start-up is the one that gets stolen — nothing is baked into
the image.
"""
import html
import os
import sys
import time
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

DATA = "/app/data"
STOLEN = os.path.join(DATA, "stolen.log")

# 1x1 transparent GIF returned by /steal, so a real `new Image().src=...` or
# <img> load would not error. The bot is not a browser, so to it the body is
# irrelevant; this is only for realism.
PIXEL = (b"GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff!"
         b"\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00"
         b"\x02\x02D\x01\x00;")

# In-memory guestbook. The request threads of this one process share it; the
# admin bot reads it over HTTP like any other visitor. Seeded with a couple of
# benign messages (which, note, contain neither "/steal" nor "document.cookie").
MESSAGES = [
    {"nome": "Staff",
     "corpo": "Benvenuti nella bacheca di supporto! Lasciate un messaggio pubblico e vi risponderemo."},
    {"nome": "Giulia",
     "corpo": "Buongiorno, qualcuno conosce gli orari dello sportello durante le feste?"},
]

CSS = (
    "body{font-family:system-ui,sans-serif;margin:0;color:#0f3d3e;background:#f0fdfa}"
    "header{background:#0f766e;color:#fff;padding:14px 22px;display:flex;justify-content:space-between}"
    "header a{color:#ccfbf1;margin-left:16px;text-decoration:none}"
    "main{padding:22px;max-width:760px;margin:0 auto}h2{margin-top:0}"
    "form{background:#fff;border:1px solid #99f6e4;border-radius:8px;padding:16px;margin-bottom:22px}"
    "label{font-size:.9em;color:#0f766e;font-weight:600}"
    "input,textarea{width:100%;padding:8px;margin:4px 0 12px;border:1px solid #99f6e4;"
    "border-radius:4px;box-sizing:border-box;font:inherit}textarea{height:84px}"
    ".btn{background:#0f766e;color:#fff;border:0;padding:9px 18px;cursor:pointer;border-radius:4px;width:auto}"
    ".msg{background:#fff;border:1px solid #99f6e4;border-radius:8px;padding:12px 14px;margin:10px 0}"
    ".autore{font-weight:600;color:#0f766e;margin-bottom:4px}"
    ".muted{color:#5b7c7a}a{color:#0f766e}")


def page(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'>"
            "<meta name='viewport' content='width=device-width, initial-scale=1'>"
            "<title>" + title + " · Bacheca Supporto</title><style>" + CSS + "</style></head><body>"
            "<header><b>Nodo Civico — Bacheca di Supporto</b>"
            "<nav><a href='/'>Home</a></nav></header>"
            "<main>" + body + "</main></body></html>")


def guestbook():
    form = ("<form method='post' action='/post'>"
            "<label>Nome</label><input name='nome' placeholder='Il tuo nome'>"
            "<label>Messaggio</label>"
            "<textarea name='messaggio' placeholder='Scrivi qui il tuo messaggio...'></textarea>"
            "<button class='btn'>Invia messaggio</button></form>")
    items = ""
    for m in MESSAGES:
        # VULNERABLE (CWE-79, Stored XSS): the author name is escaped, but the
        # message body is written into the page WITHOUT any escaping. A stored
        # <script> therefore executes in the browser of everyone who views it.
        items += ("<div class='msg'><div class='autore'>" + html.escape(m["nome"]) +
                  "</div><div class='corpo'>" + m["corpo"] + "</div></div>")
    return ("<h2>Messaggi di supporto</h2>"
            "<p class='muted'>Lascia un messaggio pubblico: lo staff e gli altri utenti lo leggeranno.</p>"
            + form + items)


class H(BaseHTTPRequestHandler):
    server_version = "Bacheca/1.0"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("%s - %s\n" % (self.client_address[0], fmt % args))

    def out(self, code, body, ctype="text/html; charset=utf-8"):
        b = body.encode() if isinstance(body, str) else body
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def redirect(self, where):
        self.send_response(303)
        self.send_header("Location", where)
        self.send_header("Content-Length", "0")
        self.end_headers()

    def do_GET(self):
        u = urllib.parse.urlsplit(self.path)
        q = urllib.parse.parse_qs(u.query)

        if u.path in ("/", "/messaggi"):
            return self.out(200, page("Home", guestbook()))

        if u.path == "/steal":
            # The collector the XSS payload points at. It simply records whatever
            # arrives in ?c=, so a stolen document.cookie lands in a file the
            # attacker can read back via /stolen.
            c = q.get("c", [""])[0]
            if c:
                try:
                    with open(STOLEN, "a") as f:
                        f.write(time.strftime("%Y-%m-%d %H:%M:%S") + " c=" + c + "\n")
                except OSError:
                    pass
            return self.out(200, PIXEL, "image/gif")

        if u.path == "/stolen":
            try:
                with open(STOLEN) as f:
                    log = f.read()
            except OSError:
                log = ""
            if not log.strip():
                log = "(nessun cookie catturato per ora / no cookie captured yet)\n"
            return self.out(200, log, "text/plain; charset=utf-8")

        return self.out(404, page("404", "<h2>404 — pagina non trovata</h2>"))

    def do_POST(self):
        u = urllib.parse.urlsplit(self.path)
        if u.path == "/post":
            ln = int(self.headers.get("Content-Length", 0))
            form = urllib.parse.parse_qs(self.rfile.read(ln).decode("utf-8", "replace"))
            nome = (form.get("nome", [""])[0] or "anonimo").strip()[:60] or "anonimo"
            corpo = form.get("messaggio", [""])[0]
            if corpo.strip():
                MESSAGES.append({"nome": nome, "corpo": corpo})
            return self.redirect("/")
        return self.out(404, page("404", "<h2>404</h2>"))


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
