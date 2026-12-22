"""Portale Staff — caricamento file (training target).

A tiny "upload your avatar / documents" page for an internal staff portal.
Two intentional flaws combine into remote code execution:

  * POST /upload accepts a multipart/form-data file and saves it under
    /app/uploads/<filename> with NO real validation (CWE-434, Unrestricted
    Upload of File with Dangerous Type). A token "security" measure rejects
    names ending in .py — a blacklist, which is trivially bypassed.

  * GET /uploads/<name> has a dangerous "preview" feature: if <name> ends in
    .cgi the server EXECUTES the file with python3 and returns its stdout, on
    the pretext of "rendering" it (CWE-94, Code Injection). Any other name is
    served back as inert bytes and never executed.

So an attacker uploads a .cgi file (the .py blacklist does not stop it) and
then GETs it: the preview runs their code server-side, as the `web` user. The
payload reads the flag files AT REQUEST TIME; nothing is baked into the image.

The multipart parser below is deliberately minimal (enough for one uploaded
file); it is not a hardened implementation.
"""
import html
import os
import subprocess
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

UPLOADS = "/app/uploads"


def parse_multipart(body, boundary):
    """Minimal multipart/form-data parser: field name -> (filename|None, bytes)."""
    fields = {}
    sep = b"--" + boundary
    for chunk in body.split(sep):
        if chunk.startswith(b"--"):      # closing delimiter "--boundary--"
            continue
        if not chunk.strip():            # preamble / blank
            continue
        if chunk.startswith(b"\r\n"):    # CRLF after the boundary line
            chunk = chunk[2:]
        if chunk.endswith(b"\r\n"):      # CRLF before the next boundary
            chunk = chunk[:-2]
        head, _, content = chunk.partition(b"\r\n\r\n")
        disp = {}
        for line in head.split(b"\r\n"):
            if line.lower().startswith(b"content-disposition:"):
                for token in line.decode("latin-1").split(";"):
                    token = token.strip()
                    if "=" in token:
                        k, v = token.split("=", 1)
                        disp[k.strip()] = v.strip().strip('"')
        name = disp.get("name")
        if name:
            fields[name] = (disp.get("filename"), content)
    return fields


def list_uploads():
    try:
        return sorted(n for n in os.listdir(UPLOADS)
                      if os.path.isfile(os.path.join(UPLOADS, n)))
    except OSError:
        return []


CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#1e1b4b;background:#f5f3ff}"
       "header{background:#312e81;color:#fff;padding:14px 22px;display:flex;justify-content:space-between}"
       "header a{color:#c7d2fe;margin-left:16px;text-decoration:none}"
       "main{padding:22px;max-width:820px;margin:0 auto}"
       "input{padding:8px}"
       ".btn{background:#4f46e5;color:#fff;border:0;padding:9px 16px;cursor:pointer;border-radius:4px}"
       "pre{background:#0b1020;color:#e9d5ff;padding:12px;border-radius:6px;overflow:auto;"
       "white-space:pre-wrap;word-break:break-word}"
       "code{background:#e9e5ff;padding:1px 5px;border-radius:4px}"
       "ul{line-height:1.8}"
       "a{color:#4f46e5}.muted{color:#6b7280}"
       ".card{background:#fff;border:1px solid #ddd6fe;border-radius:8px;padding:16px}")


def page(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · Portale Staff</title><style>" + CSS + "</style></head><body>"
            "<header><b>Portale Staff — Area Caricamenti</b>"
            "<nav><a href='/'>Home</a></nav></header>"
            "<main>" + body + "</main></body></html>")


INTRO = ("<h2>Carica il tuo avatar o un documento</h2>"
         "<p>Carica un file (immagine del profilo o documento): lo salviamo e ne mostriamo "
         "un'<b>anteprima renderizzata</b> nell'area staff.</p>")

FORM = ("<form method='post' action='/upload' enctype='multipart/form-data' class='card'>"
        "<p><input type='file' name='file'> "
        "<button class='btn'>Carica</button></p>"
        "<p class='muted'>Dimensione massima consigliata: 2 MB. "
        "Per sicurezza i file <code>.py</code> non sono accettati.</p></form>")


class H(BaseHTTPRequestHandler):
    server_version = "Portale/1.2"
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

    def raw(self, code, ctype, data):
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        u = urllib.parse.urlsplit(self.path)

        if u.path == "/":
            items = list_uploads()
            if items:
                lst = "".join("<li><a href='/uploads/" + urllib.parse.quote(n) + "'>" +
                              html.escape(n) + "</a></li>" for n in items)
                gallery = "<h3>File caricati</h3><ul>" + lst + "</ul>"
            else:
                gallery = "<p class='muted'>Nessun file caricato per ora.</p>"
            return self.out(200, page("Home", INTRO + FORM + gallery))

        if u.path.startswith("/uploads/"):
            name = os.path.basename(urllib.parse.unquote(u.path[len("/uploads/"):]))
            if not name:
                return self.out(404, page("404", "<h2>404</h2>"))
            full = os.path.join(UPLOADS, name)
            if not os.path.isfile(full):
                return self.out(404, page("Non trovato",
                    "<h2>File non disponibile</h2>"
                    "<p class='muted'>Nessun file con questo nome.</p>"))
            if name.lower().endswith(".cgi"):
                # VULNERABLE (CWE-94): uploaded .cgi files are EXECUTED with
                # python3 to "render a preview". Together with the unrestricted
                # upload above, this is arbitrary server-side code execution.
                try:
                    proc = subprocess.run(["python3", full],
                                          capture_output=True, timeout=10)
                    data = proc.stdout + proc.stderr
                except Exception as e:  # training target: surface the error
                    data = ("anteprima non riuscita: " + str(e)).encode()
                return self.raw(200, "text/plain; charset=utf-8", data)
            # any other file is served inert and never executed
            with open(full, "rb") as f:
                data = f.read()
            return self.raw(200, "application/octet-stream", data)

        return self.out(404, page("404", "<h2>404 — pagina non trovata</h2>"))

    def do_POST(self):
        u = urllib.parse.urlsplit(self.path)
        if u.path == "/upload":
            ctype = self.headers.get("Content-Type", "")
            if "multipart/form-data" not in ctype:
                return self.out(400, page("Caricamento",
                    "<h2>Formato non valido</h2>"
                    "<p class='muted'>Usa un modulo multipart/form-data.</p>"))
            boundary = ""
            for token in ctype.split(";"):
                token = token.strip()
                if token.startswith("boundary="):
                    boundary = token[len("boundary="):].strip('"')
            if not boundary:
                return self.out(400, page("Caricamento", "<h2>Boundary mancante</h2>"))
            ln = int(self.headers.get("Content-Length", 0))
            body = self.rfile.read(ln)
            fields = parse_multipart(body, boundary.encode("latin-1"))
            if "file" not in fields or not fields["file"][0]:
                return self.out(400, page("Caricamento",
                    "<h2>Nessun file</h2>"
                    "<p class='muted'>Seleziona un file da caricare.</p>"))
            filename, content = fields["file"]
            filename = os.path.basename(filename or "")
            if not filename:
                return self.out(400, page("Caricamento", "<h2>Nome file non valido</h2>"))
            # TOKEN "security" (CWE-434): a blacklist that only blocks .py. It is
            # not an allow-list, so .cgi — which the preview also runs with
            # python3 — sails straight through.
            if filename.lower().endswith(".py"):
                return self.out(403, page("Caricamento rifiutato",
                    "<h2>Estensione non consentita</h2>"
                    "<p class='muted'>Per sicurezza non accettiamo file <code>.py</code>.</p>"
                    "<p><a href='/'>← Torna indietro</a></p>"))
            with open(os.path.join(UPLOADS, filename), "wb") as f:
                f.write(content)
            link = "/uploads/" + urllib.parse.quote(filename)
            return self.out(200, page("Caricato",
                "<h2>File caricato</h2>"
                "<p>Salvato come <code>" + html.escape(filename) + "</code>.</p>"
                "<p>Apri l'<a href='" + html.escape(link) + "'>anteprima</a> "
                "per vederne il contenuto renderizzato.</p>"
                "<p class='muted'><a href='/'>← Carica un altro file</a></p>"))
        return self.out(404, page("404", "<h2>404</h2>"))


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
