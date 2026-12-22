"""NetTools diagnostic panel (training target).

Two intentional flaws:
  * /ping passes the host straight to a shell (CWE-78, command injection);
  * /view reads a page by name without constraining the path (CWE-22, path traversal / LFI).
The admin flag is only reachable through RCE; the LFI flag is a file outside the web pages.
"""
import html, os, subprocess, sys, urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

PAGES = "/app/pages/"
DATA = "/app/data/"


def read(name):
    try:
        with open(DATA + name) as f:
            return f.read().strip()
    except OSError:
        return "(not ready)"


CSS = ("body{font-family:sans-serif;margin:0;color:#0f172a}header{background:#0f766e;color:#fff;padding:12px 20px}"
       "main{padding:20px;max-width:860px}pre{background:#0b1020;color:#d1fae5;padding:12px;border-radius:8px;overflow:auto}"
       "input{padding:6px}a{color:#0f766e}nav a{margin-right:14px}")


def page(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · NetTools</title><style>" + CSS + "</style></head><body>"
            "<header><b>NetTools</b> — pannello diagnostica</header><main>"
            "<nav><a href='/'>Home</a><a href='/ping'>Ping</a><a href='/view?p=aiuto.txt'>Guida</a></nav>" +
            body + "</main></body></html>")


class H(BaseHTTPRequestHandler):
    server_version = "NetTools/0.9"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("%s - %s\n" % (self.client_address[0], fmt % args))

    def out(self, code, body, ctype="text/html; charset=utf-8"):
        b = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def do_GET(self):
        u = urllib.parse.urlsplit(self.path)
        q = urllib.parse.parse_qs(u.query)
        if u.path == "/":
            return self.out(200, page("Home",
                "<h2>Strumenti di rete</h2><p>Pannello interno per l'assistenza. "
                "Verifica la raggiungibilità di un host o consulta le pagine di aiuto.</p>"
                "<ul><li><a href='/ping'>Ping di un host</a></li>"
                "<li><a href='/view?p=aiuto.txt'>Pagine di aiuto</a></li></ul>"))
        if u.path == "/ping":
            host = q.get("host", [""])[0]
            res = ""
            if host:
                # VULNERABLE: the host is interpolated into a shell command line
                cmd = "ping -c 1 -W 1 " + host
                try:
                    p = subprocess.run(["/bin/sh", "-c", cmd], capture_output=True, text=True, timeout=8)
                    res = "<h3>Comando</h3><pre>" + html.escape(cmd) + "</pre><h3>Output</h3><pre>" + \
                          html.escape((p.stdout + p.stderr) or "(nessun output)") + "</pre>"
                except subprocess.TimeoutExpired:
                    res = "<pre>timeout</pre>"
            return self.out(200, page("Ping",
                "<h2>Ping</h2><form><input name='host' value='" + html.escape(host, quote=True) +
                "' placeholder='es. 10.66.22.10' size='40'> <button>Esegui</button></form>" + res))
        if u.path == "/view":
            name = q.get("p", ["aiuto.txt"])[0]
            # VULNERABLE: the page name is joined to the folder with no containment check
            path = PAGES + name
            try:
                with open(path, "rb") as f:
                    data = f.read(65536)
                body = "<h2>" + html.escape(name) + "</h2><pre>" + html.escape(data.decode("utf-8", "replace")) + "</pre>"
            except OSError as e:
                body = "<h2>Errore</h2><pre>" + html.escape(str(e)) + "</pre>"
            return self.out(200, page("Pagina", body))
        return self.out(404, page("404", "<h2>404</h2>"))


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
