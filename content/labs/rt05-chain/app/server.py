"""NetDiag — pannello diagnostica di rete (training target).

Capstone del percorso red team: ricognizione -> RCE -> loot su un unico host.

Difetto intenzionale (uno solo, chiaro):
  * GET /ping?host=<h> costruisce un comando di shell CONCATENANDO il parametro
    `host` e lo esegue tramite una shell (CWE-78, OS command injection). L'output
    del comando — incluso tutto quello che l'attaccante aggiunge con `;` — torna
    tale e quale nel corpo della risposta HTTP.

Il servizio gira come utente non privilegiato `web`. La flag del capstone sta in
/opt/secrets/flag.txt, FUORI da qualunque cosa questo server serva: nessuna rotta
legge file dal disco. Il file appartiene a web:web (mode 0640), quindi l'UNICO
modo per leggerlo e' eseguire un comando come utente `web`, cioe' tramite
l'iniezione. La flag viene piantata su disco all'avvio/reset: nel codice non c'e'
nulla di segreto.
"""
import html
import subprocess
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#0f172a;background:#f8fafc}"
       "header{background:#1e293b;color:#fff;padding:14px 22px;display:flex;justify-content:space-between}"
       "header a{color:#93c5fd;margin-left:16px;text-decoration:none}"
       "main{padding:22px;max-width:820px;margin:0 auto}"
       "input{padding:7px;font-family:inherit}"
       ".btn{background:#2563eb;color:#fff;border:0;padding:8px 16px;cursor:pointer;border-radius:4px}"
       "pre{background:#0b1020;color:#bfe3ff;padding:12px;border-radius:6px;overflow:auto;"
       "white-space:pre-wrap;word-break:break-word}"
       "code{background:#e2e8f0;padding:1px 5px;border-radius:4px}"
       "a{color:#2563eb}.muted{color:#64748b}"
       ".card{background:#fff;border:1px solid #e2e8f0;border-radius:8px;padding:16px}")


def page(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · NetDiag</title><style>" + CSS + "</style></head><body>"
            "<header><b>NetDiag — diagnostica di rete</b>"
            "<nav><a href='/'>Home</a><a href='/ping'>Ping</a></nav></header>"
            "<main>" + body + "</main></body></html>")


HOME = ("<h2>Strumenti di diagnostica</h2>"
        "<p>Pannello interno dell'assistenza di rete. Da qui gli operatori verificano la "
        "raggiungibilita' degli host della rete aziendale.</p>"
        "<ul><li><a href='/ping'>Test di raggiungibilita' (ping di un host)</a></li></ul>"
        "<p class='muted'>Internal network diagnostics panel. Operators use it to check "
        "host reachability on the corporate network. Only the reachability test is live.</p>")


class H(BaseHTTPRequestHandler):
    server_version = "NetDiag/1.0"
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
            return self.out(200, page("Home", HOME))

        if u.path == "/ping":
            host = q.get("host", [""])[0]
            res = ""
            if host:
                # VULNERABLE (CWE-78): the `host` parameter is concatenated straight
                # into a shell command line. getoutput() runs the whole string via
                # /bin/sh -c, so a shell metacharacter (e.g. `;`) appends the
                # attacker's own command, whose output comes back below.
                cmd = "ping -c 1 -W 1 " + host
                out = subprocess.getoutput(cmd)
                res = ("<h3>Comando eseguito</h3><pre>" + html.escape(cmd) + "</pre>"
                       "<h3>Output</h3><pre>" + html.escape(out or "(nessun output)") + "</pre>")
            return self.out(200, page("Ping",
                "<h2>Test di raggiungibilita'</h2>"
                "<form class='card'>"
                "<p>Host da verificare: "
                "<input name='host' value='" + html.escape(host, quote=True) +
                "' placeholder='es. 10.66.75.10' size='34'> "
                "<button class='btn'>Esegui ping</button></p>"
                "<p class='muted'>Enter a host to ping. The server runs "
                "<code>ping -c 1 -W 1 &lt;host&gt;</code> and shows the output.</p>"
                "</form>" + res))

        return self.out(404, page("404", "<h2>404 — pagina non trovata</h2>"))


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
