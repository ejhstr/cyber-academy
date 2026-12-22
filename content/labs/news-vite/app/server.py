"""devkit — Vite-style dev server (training target).

Faithful GENERIC re-implementation of CVE-2026-140097 (CWE-116): a dev-server
file-serving ALLOW-LIST that is not enforced on a request-derived module id.
This is NOT the real product; it reproduces the bug class so the academy can
teach how the control is SUPPOSED to work and how to FIX it when misconfigured.

A development server serves a project's source files to the browser. The ONE
rule that keeps it safe is an allow-list: it may serve files ONLY from the
PROJECT ROOT.

    ROOT = /app/public            # the allow-list root

Two routes contrast the control:

  * GET /src/<name>  -- the CORRECT control. The request-derived <name> is
    joined to the root, the result is CANONICALIZED (realpath) and RE-CHECKED
    against the allow-list root BEFORE any file is opened. A path that resolves
    OUTSIDE the root is refused with 403. The control works:
        GET /src/main.js            -> /app/public/main.js        (200)
        GET /src/../data/token.txt  -> resolves to /app/data/...  (403)

  * GET /@id/__vite-browser-external:<suffix>  -- the virtual-module route, and
    the lesson's subject. It takes the request-derived <suffix>, resolves it
    against the root, and OPENS the file -- but it FORGETS to canonicalize the
    resolved path and re-check it against the allow-list first (CWE-116). So a
    suffix that escapes the root (e.g. "../data/token.txt") is served anyway.

The ONLY file placed outside the root for the lesson is a single CTF token at
/app/data/token.txt. There are NO other secrets and NO system files involved.
The documented request to the virtual-module route returns that token, proving
the allow-list was not enforced on the RESOLVED path. The token is read AT
REQUEST TIME; nothing is baked into the image.

Remediation (taught in the solution): canonicalize the resolved path and
re-check it against the allow-list root before opening -- exactly what the /src
route already does -- apply that check at the common point where a file is
opened, bind the dev server to localhost, never expose it to a network, and
keep secrets out of any served tree.
"""
import html
import os
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

# The project root: the ONE directory the dev server is allowed to serve from.
# This is the "allow-list" the lesson is about.
ROOT = "/app/public"

# The virtual-module route prefix. In a real Vite dev server, ids under
# "/@id/__vite-browser-external:" are internal "virtual modules"; here the route
# is the one that mishandles the request-derived suffix.
VMOD_PREFIX = "/@id/__vite-browser-external:"


def within_allowlist(resolved_path):
    """True if the CANONICAL resolved path stays inside the allow-list root.

    This is the re-check the correct control performs and the virtual-module
    route forgets.
    """
    root = os.path.realpath(ROOT)
    resolved = os.path.realpath(resolved_path)
    return resolved == root or resolved.startswith(root + os.sep)


def content_type(path):
    if path.endswith(".html"):
        return "text/html; charset=utf-8"
    if path.endswith(".js"):
        return "application/javascript; charset=utf-8"
    if path.endswith(".css"):
        return "text/css; charset=utf-8"
    if path.endswith(".json"):
        return "application/json; charset=utf-8"
    return "application/octet-stream"


CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#0f172a;background:#f8fafc}"
       "header{background:#1e293b;color:#fff;padding:14px 22px}"
       "main{padding:22px;max-width:880px;margin:0 auto}"
       "h2{margin-top:28px}pre{background:#0b1020;color:#7dd3fc;padding:12px;border-radius:8px;"
       "overflow:auto;white-space:pre-wrap;word-break:break-word}"
       "code{background:#e2e8f0;padding:1px 5px;border-radius:4px}"
       ".lang{border-top:1px solid #cbd5e1;padding-top:8px;margin-top:8px}"
       ".muted{color:#64748b}a{color:#0369a1}")


def page(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · devkit</title><style>" + CSS + "</style></head><body>"
            "<header><b>devkit</b> — dev server</header>"
            "<main>" + body + "</main></body></html>")


INFO = (
    "<h2>devkit — dev server</h2>"
    "<div class='lang'><p><b>IT.</b> Server di sviluppo in stile Vite. Serve i file del progetto al "
    "browser. La <b>radice del progetto</b> — l'unica area da cui può servire file, cioè "
    "la <i>allow-list</i> — è <code>/app/public</code>. Route principali:</p>"
    "<ul><li><code>GET /src/&lt;nome&gt;</code> — serve un modulo/sorgente dalla radice. Il "
    "percorso risolto viene canonicalizzato e ricontrollato contro la radice: ciò che esce da "
    "<code>/app/public</code> è rifiutato con <b>403</b>.</li>"
    "<li><code>GET /@id/__vite-browser-external:&lt;suffisso&gt;</code> — route dei "
    "<i>moduli virtuali</i> interni.</li></ul></div>"
    "<div class='lang'><p><b>EN.</b> A Vite-style development server. It serves the project's files "
    "to the browser. The <b>project root</b> — the only area it may serve from, i.e. the "
    "<i>allow-list</i> — is <code>/app/public</code>. Main routes:</p>"
    "<ul><li><code>GET /src/&lt;name&gt;</code> — serves a module/source from the root. The "
    "resolved path is canonicalized and re-checked against the root: anything outside "
    "<code>/app/public</code> is refused with <b>403</b>.</li>"
    "<li><code>GET /@id/__vite-browser-external:&lt;suffix&gt;</code> — the internal "
    "<i>virtual-module</i> route.</li></ul></div>"
    "<pre>curl -s http://10.66.52.10/src/main.js\n"
    "curl -s -o /dev/null -w '%{http_code}\\n' --path-as-is \\\n"
    "  http://10.66.52.10/src/../data/token.txt   # 403: fuori radice / out of root</pre>"
    "<p class='muted'>devkit/1.0 — strumento di sviluppo / development tooling</p>")


class H(BaseHTTPRequestHandler):
    server_version = "devkit/1.0"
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
        path = self.path.split("?", 1)[0]
        if path == "/":
            return self.out(200, page("Home", INFO))
        if path.startswith("/src/"):
            return self.serve_src(path[len("/src/"):])
        if path.startswith(VMOD_PREFIX):
            return self.serve_virtual_module(path[len(VMOD_PREFIX):])
        return self.out(404, page("404", "<h2>404 — non trovato / not found</h2>"))

    def serve_src(self, name):
        """CORRECT control: resolve under the root, CANONICALIZE, then RE-CHECK
        against the allow-list BEFORE opening the file."""
        name = urllib.parse.unquote(name)
        resolved = os.path.realpath(os.path.join(ROOT, name))   # canonicalize
        if not within_allowlist(resolved):                      # re-check allow-list
            return self.out(403, page("403",
                "<h2>403 — fuori dalla radice del progetto / outside the project root</h2>"
                "<p class='muted'>Il percorso risolto non è dentro la allow-list "
                "(<code>/app/public</code>). / The resolved path is not inside the allow-list "
                "(<code>/app/public</code>).</p>"))
        if not os.path.isfile(resolved):
            return self.out(404, page("404",
                "<h2>404 — modulo non trovato / module not found</h2>"))
        with open(resolved, "rb") as f:
            data = f.read()
        return self.raw(200, content_type(resolved), data)

    def serve_virtual_module(self, suffix):
        """VULNERABLE (CWE-116): the request-derived suffix is resolved against
        the root and the file is OPENED without canonicalizing the resolved path
        or re-checking it against the allow-list. A suffix that escapes the root
        (e.g. "../data/token.txt") is served anyway -- the one documented
        request reads /app/data/token.txt this way, at request time."""
        suffix = urllib.parse.unquote(suffix)
        target = os.path.join(ROOT, suffix)   # BUG: no realpath, no allow-list re-check
        try:
            with open(target, "rb") as f:
                data = f.read()
        except OSError as e:  # training target: surface, do not crash
            return self.out(404, page("404",
                "<h2>404 — modulo virtuale non risolto / virtual module not resolved</h2>"
                "<pre>" + html.escape(str(e)) + "</pre>"))
        return self.raw(200, "application/javascript; charset=utf-8", data)


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
