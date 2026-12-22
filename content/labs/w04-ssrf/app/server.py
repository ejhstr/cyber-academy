"""Anteprima Link (training target).

A "URL preview" micro-service for Rivera Web. The endpoint

    GET /fetch?url=<URL>

performs a SERVER-SIDE request to the user-supplied URL and returns its body, so
the user can preview a link without opening it.

Intentional flaw (CWE-918, Server-Side Request Forgery): there is NO allow-list
and NO blocking of internal addresses or of non-HTTP schemes. The server can be
turned into a proxy against itself:

  * /fetch?url=http://127.0.0.1:8080/flag   -> reaches an internal service bound
    to loopback (started by the entrypoint) that the attacker cannot reach
    directly, but that the app itself can;
  * /fetch?url=file:///app/data/secret.txt  -> reads a local file, because the
    generic urllib client also understands the file:// scheme.

The fetched resource is read AT REQUEST TIME (urllib opens it on each call); no
flag value is baked into the image.
"""
import html
import sys
import urllib.parse
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#0f172a;background:#f1f5f9}"
       "header{background:#0f3d3e;color:#fff;padding:14px 22px;display:flex;justify-content:space-between}"
       "header a{color:#99f6e4;margin-left:16px;text-decoration:none}"
       "main{padding:22px;max-width:820px;margin:0 auto}"
       "input{padding:8px;width:420px;max-width:80%}"
       ".btn{background:#0f766e;color:#fff;border:0;padding:9px 16px;cursor:pointer;border-radius:4px}"
       "pre{background:#0b1020;color:#d1fae5;padding:12px;border-radius:6px;overflow:auto;"
       "white-space:pre-wrap;word-break:break-word}"
       "code{background:#e2e8f0;padding:1px 5px;border-radius:4px}"
       "a{color:#0f766e}.muted{color:#64748b}"
       ".card{background:#fff;border:1px solid #e2e8f0;border-radius:8px;padding:16px}")


def render(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · Anteprima Link</title><style>" + CSS + "</style></head><body>"
            "<header><b>Anteprima Link — Rivera Web</b>"
            "<nav><a href='/'>Home</a></nav></header>"
            "<main>" + body + "</main></body></html>")


FORM = ("<form method='get' action='/fetch' class='card'>"
        "<p>Incolla un collegamento: ne recuperiamo il contenuto dai nostri server "
        "e te lo mostriamo in anteprima.</p>"
        "<p><input name='url' placeholder='https://example.com/pagina'> "
        "<button class='btn'>Anteprima</button></p>"
        "<p class='muted'>Esempio: <code>/fetch?url=https://example.com/</code></p></form>")


def do_fetch(raw_url):
    # VULNERABLE (CWE-918): no scheme allow-list, no block of loopback / private /
    # link-local addresses. Whatever URL arrives is fetched server-side, at request
    # time, and its body is returned verbatim.
    with urllib.request.urlopen(raw_url, timeout=5) as resp:
        ctype = resp.headers.get("Content-Type", "application/octet-stream")
        body = resp.read(65536)
    return ctype, body


class H(BaseHTTPRequestHandler):
    server_version = "Anteprima/1.0"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("%s - %s\n" % (self.client_address[0], fmt % args))

    def out(self, code, body):
        b = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def do_GET(self):
        u = urllib.parse.urlsplit(self.path)
        q = urllib.parse.parse_qs(u.query)

        if u.path == "/":
            return self.out(200, render("Home",
                "<h2>Anteprima di un collegamento</h2>" + FORM))

        if u.path == "/fetch":
            url = q.get("url", [""])[0].strip()
            if not url:
                return self.out(400, render("Anteprima",
                    "<h2>Manca il collegamento</h2>"
                    "<p class='muted'>Indica un URL nel parametro <code>url</code>.</p>" + FORM))
            try:
                ctype, body = do_fetch(url)
            except Exception as e:  # training target: surface the error to the user
                return self.out(502, render("Anteprima non riuscita",
                    "<h2>Impossibile recuperare il collegamento</h2>"
                    "<pre>" + html.escape(str(e)) + "</pre>"
                    "<p><a href='/'>← Riprova</a></p>"))
            text = body.decode("utf-8", "replace")
            return self.out(200, render("Anteprima",
                "<h2>Anteprima</h2>"
                "<p class='muted'>URL richiesto: " + html.escape(url) +
                " · tipo: " + html.escape(ctype) + "</p>"
                "<pre>" + html.escape(text) + "</pre>"
                "<p><a href='/'>← Nuova anteprima</a></p>"))

        return self.out(404, render("404", "<h2>404 — pagina non trovata</h2>"))


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
