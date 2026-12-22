"""Portale Soci — saluto personalizzato (training target).

A tiny "personalised greeting" preview tool for the Circolo Aurora members'
portal. The home page lets you type a name and preview the welcome line the
portal would show that member:

    GET /preview?name=<NAME>   ->   "Ciao <NAME>!"

Intentional flaw (CWE-1336 Server-Side Template Injection, CWE-94 Code
Injection): the greeting is produced by BUILDING a Jinja2 template string out of
the user input and rendering it —

    Template("Ciao " + name + "!").render()

— instead of passing `name` as a template VARIABLE
(Template("Ciao {{ name }}!").render(name=name)). So whatever the user types
becomes part of the template SOURCE and is evaluated server-side by Jinja2.

  * /preview?name={{7*7}}   -> renders "Ciao 49!"   (detection: the engine
    computed the arithmetic, so it is evaluating the input as a template);
  * /preview?name={{ cycler.__init__.__globals__.os.popen('cat /app/data/flag.txt').read() }}
    -> the expression climbs from a default Jinja2 global (`cycler`) to the
       `os` module through its module __globals__ and runs a command: arbitrary
       remote code execution as the `web` user.

Nothing is baked into the image: the RCE payload reads the flag file from disk
AT REQUEST TIME (os.popen('cat ...') runs on each request). The app itself never
opens the flag file — the injected template expression does.
"""
import html
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from jinja2 import Template

CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#451a03;background:#fffbeb}"
       "header{background:#b45309;color:#fff;padding:14px 22px;display:flex;justify-content:space-between}"
       "header a{color:#fde68a;margin-left:16px;text-decoration:none}"
       "main{padding:22px;max-width:820px;margin:0 auto}"
       "input{padding:8px;width:320px;max-width:80%}"
       ".btn{background:#d97706;color:#fff;border:0;padding:9px 16px;cursor:pointer;border-radius:4px}"
       "pre{background:#0b1020;color:#fde68a;padding:12px;border-radius:6px;overflow:auto;"
       "white-space:pre-wrap;word-break:break-word}"
       "code{background:#fef3c7;padding:1px 5px;border-radius:4px}"
       ".saluto{font-size:1.5rem;font-weight:600;margin:14px 0}"
       "a{color:#b45309}.muted{color:#78716c}"
       ".card{background:#fff;border:1px solid #fcd34d;border-radius:8px;padding:16px}")


def page(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · Portale Soci</title><style>" + CSS + "</style></head><body>"
            "<header><b>Circolo Aurora — Portale Soci</b>"
            "<nav><a href='/'>Home</a></nav></header>"
            "<main>" + body + "</main></body></html>")


FORM = ("<form method='get' action='/preview' class='card'>"
        "<p>Scrivi il nome del socio: generiamo l'anteprima del suo "
        "<b>saluto di benvenuto</b>.</p>"
        "<p><input name='name' placeholder='Mario'> "
        "<button class='btn'>Anteprima saluto</button></p>"
        "<p class='muted'>Esempio: <code>/preview?name=Mario</code></p></form>")


def greet(name):
    # VULNERABLE (CWE-1336 Server-Side Template Injection -> CWE-94 Code
    # Injection): the user input is concatenated INTO the template SOURCE and
    # then rendered, instead of being passed as data. The safe form would be
    #     Template("Ciao {{ name }}!").render(name=name)
    # Here everything the member types is parsed and EVALUATED as Jinja2.
    return Template("Ciao " + name + "!").render()


class H(BaseHTTPRequestHandler):
    server_version = "Portale/1.1"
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
            return self.out(200, page("Home",
                "<h2>Generatore di saluti personalizzati</h2>" + FORM))

        if u.path == "/preview":
            name = q.get("name", [""])[0]
            if not name:
                return self.out(400, page("Anteprima",
                    "<h2>Manca il nome</h2>"
                    "<p class='muted'>Indica un nome nel parametro <code>name</code>.</p>" + FORM))
            try:
                saluto = greet(name)
            except Exception as e:  # training target: surface the template error
                return self.out(500, page("Anteprima non riuscita",
                    "<h2>Errore nel generare il saluto</h2>"
                    "<pre>" + html.escape(str(e)) + "</pre>"
                    "<p><a href='/'>← Riprova</a></p>"))
            # the rendered greeting is trusted and shown as-is (the developer
            # thinks "it's my own template") -- which is exactly what makes the
            # evaluated expression visible to the attacker.
            return self.out(200, page("Anteprima",
                "<h2>Anteprima del saluto</h2>"
                "<p class='saluto'>" + saluto + "</p>"
                "<p class='muted'>Hai chiesto l'anteprima per: "
                "<code>" + html.escape(name) + "</code></p>"
                "<p><a href='/'>← Nuova anteprima</a></p>"))

        return self.out(404, page("404", "<h2>404 — pagina non trovata</h2>"))


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
