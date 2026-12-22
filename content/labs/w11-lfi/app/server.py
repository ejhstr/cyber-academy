"""minicms — a tiny page-rendering CMS (training target).

Generic re-implementation of a Local File Inclusion / path-traversal bug
(CWE-22, Improper Limitation of a Pathname to a Restricted Directory). This is
NOT a real product; it reproduces the bug class so the academy can teach how a
file-serving parameter MUST be canonicalized and confined to the web root, and
how to FIX it.

The site is a minuscule CMS. The page to render is selected by a query
parameter:

    GET /?page=<name>   ->  reads /app/public/pages/<name>.txt and includes it

The web root (the ONE tree the CMS is allowed to read from) is:

    ROOT  = /app/public           # the web root
    PAGES = /app/public/pages     # the page templates live here

How it is SUPPOSED to work: a legitimate name maps to a template inside the
pages directory and renders normally.

    GET /?page=home     -> /app/public/pages/home.txt        (renders)
    GET /?page=about    -> /app/public/pages/about.txt       (renders)

Where the flaw comes from (CWE-22): the request-derived <name> is joined to the
pages directory and the resulting file is OPENED directly -- the server never
CANONICALIZES the resolved path and never RE-CHECKS that it stays inside the web
root before opening it. So a name that walks out of the tree escapes it:

    GET /?page=../../data/flag
        -> os.path.join("/app/public/pages", "../../data/flag.txt")
        -> resolves to /app/data/flag.txt  (OUTSIDE the web root)  -- served

The ONLY sensitive file placed outside the web root for the lesson is a single
CTF flag at /app/data/flag.txt. There are NO other secrets and NO system files
involved: the objective reads the lab's own flag, nothing else. (In the real
world the same bug reaches /etc/passwd, application configs, keys, and so on --
mentioned only abstractly in the lesson.) The flag is read AT REQUEST TIME;
nothing is baked into the image.

Remediation (taught in the solution): after joining the name to the pages
directory, CANONICALIZE the resolved path (os.path.realpath) and RE-CHECK that
it is still inside the web root BEFORE opening it; prefer an ALLOW-LIST of known
page names; and keep secrets out of any served tree so a path mistake cannot
reach them.
"""
import html
import os
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

# The web root: the ONE directory tree the CMS is allowed to read from.
ROOT = "/app/public"
# The page templates live one level below the web root.
PAGES = "/app/public/pages"


def within_root(resolved_path):
    """True if the CANONICAL resolved path stays inside the web root.

    This is the re-check the CMS FORGETS to perform before opening the file.
    The remediation is simply to call it (see the solution).
    """
    root = os.path.realpath(ROOT)
    resolved = os.path.realpath(resolved_path)
    return resolved == root or resolved.startswith(root + os.sep)


CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#0f172a;background:#f8fafc}"
       "header{background:#0f3d3e;color:#fff;padding:14px 22px}"
       "nav{background:#134e4a;padding:8px 22px}nav a{color:#99f6e4;margin-right:16px;"
       "text-decoration:none}nav a:hover{text-decoration:underline}"
       "main{padding:22px;max-width:880px;margin:0 auto}"
       "h2{margin-top:24px}article{background:#fff;border:1px solid #cbd5e1;border-radius:8px;"
       "padding:16px}"
       "pre{background:#0b1020;color:#5eead4;padding:12px;border-radius:8px;overflow:auto;"
       "white-space:pre-wrap;word-break:break-word}"
       "code{background:#e2e8f0;padding:1px 5px;border-radius:4px}"
       ".lang{border-top:1px solid #cbd5e1;padding-top:8px;margin-top:8px}"
       ".muted{color:#64748b}a{color:#0f766e}")


def shell(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · minicms</title><style>" + CSS + "</style></head><body>"
            "<header><b>minicms</b> — portale documentale / document portal</header>"
            "<nav><a href='/?page=home'>home</a><a href='/?page=about'>about</a></nav>"
            "<main>" + body + "</main></body></html>")


class H(BaseHTTPRequestHandler):
    server_version = "minicms/1.0"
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
        parsed = urllib.parse.urlsplit(self.path)
        if parsed.path != "/":
            return self.out(404, shell("404", "<h2>404 — non trovato / not found</h2>"))
        qs = urllib.parse.parse_qs(parsed.query)
        # default page is "home" -- the CMS always renders something
        name = qs.get("page", ["home"])[0]
        return self.render_page(name)

    def render_page(self, name):
        """VULNERABLE (CWE-22): the request-derived page name is joined to the
        pages directory and the file is OPENED without canonicalizing the
        resolved path or re-checking it stays inside the web root. A name that
        walks out of the tree (e.g. "../../data/flag") escapes the web root and
        is served anyway -- the one documented request reads /app/data/flag.txt
        this way, at request time.

        THE FIX (see the solution): canonicalize and re-check before opening --
            target = os.path.realpath(os.path.join(PAGES, name + ".txt"))
            if not within_root(target):
                return self.out(403, ...)        # out of root -> refuse
        -- and/or restrict `name` to an allow-list of known pages.
        """
        name = urllib.parse.unquote(name)
        target = os.path.join(PAGES, name + ".txt")   # BUG: no realpath, no root re-check
        try:
            with open(target, "r", encoding="utf-8", errors="replace") as f:
                content = f.read()
        except OSError:  # training target: surface a clean 404, do not crash
            return self.out(404, shell("404",
                "<h2>404 — pagina non trovata / page not found</h2>"
                "<p class='muted'>Pagina richiesta / requested page: "
                "<code>" + html.escape(name) + "</code></p>"))
        body = ("<h2>" + html.escape(name) + "</h2>"
                "<article><pre>" + html.escape(content) + "</pre></article>")
        return self.out(200, shell(name, body))


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
