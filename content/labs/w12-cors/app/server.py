"""Portale Cliente — API JSON con sessione (training target).

Un piccolo portale con una API JSON e una "sessione": l'app tratta un valore
dimostrativo fisso (cookie `session` oppure `Authorization: Bearer <token>`)
come un utente gia' autenticato. Un endpoint sensibile restituisce la flag a una
richiesta autenticata.

A small portal with a JSON API and a "session": the app treats a fixed demo
value (the `session` cookie, or `Authorization: Bearer <token>`) as an
already-logged-in user. A sensitive endpoint returns the flag to an
authenticated request.

Difetto intenzionale (CWE-942, Permissive Cross-domain Policy / CWE-346,
Origin Validation Error): la API **riflette** l'header `Origin` della richiesta
dentro `Access-Control-Allow-Origin` e insieme imposta
`Access-Control-Allow-Credentials: true`, per QUALSIASI origine.

Intentional flaw (CWE-942, Permissive Cross-domain Policy / CWE-346, Origin
Validation Error): the API **reflects** the request's `Origin` header into
`Access-Control-Allow-Origin` and at the same time sets
`Access-Control-Allow-Credentials: true`, for ANY origin.

Perche' e' pericoloso / Why it is dangerous:
    Con questa coppia di header il browser consente a una pagina ospitata su un
    sito qualunque (es. https://evil.example) di leggere la risposta di una
    richiesta cross-origin fatta **con i cookie della vittima**. Se la vittima e'
    loggata, il sito malevolo legge i suoi dati autenticati (qui: la flag).

    This header pair lets a page hosted on any site (e.g. https://evil.example)
    read the response of a cross-origin request made **with the victim's
    cookies**. If the victim is logged in, the malicious site reads their
    authenticated data (here: the flag).

Config SICURA a confronto / SAFE config by contrast:
    Un server corretto tiene una **allow-list** server-side di origini fidate,
    non riflette mai un `Origin` arbitrario, e non combina MAI
    `Access-Control-Allow-Origin: *` (o un origin riflesso) con
    `Access-Control-Allow-Credentials: true`. Lo scope va deciso per rotta.

    A correct server keeps a server-side **allow-list** of trusted origins, never
    reflects an arbitrary `Origin`, and NEVER combines
    `Access-Control-Allow-Origin: *` (or a reflected origin) with
    `Access-Control-Allow-Credentials: true`. Scope is decided per route.

Endpoint / Endpoints:
    GET  /                 pagina pubblica (NON contiene la flag). Imposta il
                           cookie `session` dimostrativo, cosi' il browser che
                           visita il portale risulta "loggato".
                           public page (does NOT contain the flag). Sets the demo
                           `session` cookie, so a browser visiting the portal is
                           "logged in".
    GET  /api/me           profilo dell'utente della sessione (nome, email); nessuna flag.
                           the session user's profile (name, email); no flag.
    GET  /api/account      ENDPOINT SENSIBILE: restituisce la flag, letta dal
                           disco AL MOMENTO DELLA RICHIESTA, SOLO a una richiesta
                           autenticata (401 altrimenti).
                           SENSITIVE ENDPOINT: returns the flag, read from disk AT
                           REQUEST TIME, ONLY to an authenticated request
                           (401 otherwise).
    OPTIONS <qualsiasi>    preflight CORS: riflette l'Origin e consente le credenziali.
                           CORS preflight: reflects the Origin and allows credentials.

La flag non e' cablata nell'immagine: viene letta da /app/data/flag.txt a ogni
richiesta, cosi' la piattaforma puo' piantare un valore casuale come root.
The flag is not baked into the image: it is read from /app/data/flag.txt on each
request, so the platform can plant a random value as root.
"""
import html
import http.cookies
import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

DATA = "/app/data/"
FLAG_FILE = DATA + "flag.txt"

# Sessione dimostrativa: un valore fisso che l'app tratta come "utente loggato".
# In un sistema vero sarebbe un id di sessione casuale legato a un login reale;
# qui e' fisso di proposito, cosi' il laboratorio e' deterministico e il browser
# della "vittima" risulta sempre autenticato.
# Demo session: a fixed value the app treats as "logged-in user". In a real
# system this would be a random session id tied to an actual login; here it is
# fixed on purpose, so the lab is deterministic and the "victim" browser is
# always authenticated.
SESSION_COOKIE = "session"
DEMO_SESSION = "demo-7f3a9c2b5e1d4068"

# Utente dietro la sessione dimostrativa (nessun dato sensibile qui: la flag sta
# solo in /api/account). / User behind the demo session (no sensitive data here:
# the flag lives only in /api/account).
DEMO_USER = {"user": "mrossi", "name": "Mario Rossi", "email": "m.rossi@cliente.example"}


def read_flag():
    # lettura AL MOMENTO DELLA RICHIESTA / read AT REQUEST TIME
    try:
        with open(FLAG_FILE) as f:
            return f.read().strip()
    except OSError:
        return "(non pronto / not ready)"


CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#0f172a;background:#f1f5f9}"
       "header{background:#0f766e;color:#fff;padding:14px 22px;display:flex;justify-content:space-between}"
       "header a{color:#99f6e4;margin-left:16px;text-decoration:none}"
       "main{padding:22px;max-width:820px;margin:0 auto}"
       "pre{background:#0b1020;color:#99f6e4;padding:12px;border-radius:6px;overflow:auto;"
       "white-space:pre-wrap;word-break:break-word}"
       "code{background:#e2e8f0;padding:1px 5px;border-radius:4px}"
       "a{color:#0d9488}.muted{color:#64748b}"
       ".card{background:#fff;border:1px solid #cbd5e1;border-radius:8px;padding:16px}")


def page(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " &middot; Portale Cliente</title><style>" + CSS + "</style></head><body>"
            "<header><b>Portale Cliente &mdash; Area Riservata</b>"
            "<nav><a href='/'>Home</a></nav></header>"
            "<main>" + body + "</main></body></html>")


HOME = ("<h2>Benvenuto nel Portale Cliente</h2>"
        "<p class='muted'>Per la demo sei gia' autenticato: il portale ha impostato per te "
        "un cookie di sessione.</p>"
        "<div class='card'>"
        "<h3>API disponibili</h3>"
        "<ul>"
        "<li><code>GET /api/me</code> &mdash; il tuo profilo (nome, email).</li>"
        "<li><code>GET /api/account</code> &mdash; i dettagli riservati del tuo account.</li>"
        "</ul>"
        "<p class='muted'>Le API accettano la sessione via cookie <code>session</code> "
        "oppure header <code>Authorization: Bearer &lt;token&gt;</code>.</p>"
        "</div>"
        "<p class='muted'>Questa pagina pubblica non contiene dati riservati.</p>")


class H(BaseHTTPRequestHandler):
    server_version = "Portale/1.0"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("%s - %s\n" % (self.client_address[0], fmt % args))

    def is_authenticated(self):
        """La sessione e' valida se il bearer token o il cookie `session`
        corrispondono al valore dimostrativo.
        The session is valid if the bearer token or the `session` cookie match
        the demo value."""
        auth = self.headers.get("Authorization", "")
        if auth.startswith("Bearer ") and auth[len("Bearer "):].strip() == DEMO_SESSION:
            return True
        raw = self.headers.get("Cookie", "")
        if raw:
            jar = http.cookies.SimpleCookie()
            try:
                jar.load(raw)
            except http.cookies.CookieError:
                return False
            if SESSION_COOKIE in jar and jar[SESSION_COOKIE].value == DEMO_SESSION:
                return True
        return False

    def send_cors(self):
        """DIFETTO (CWE-942 / CWE-346): se la richiesta porta un header `Origin`,
        lo RIFLETTE in `Access-Control-Allow-Origin` e dichiara
        `Access-Control-Allow-Credentials: true`, per QUALSIASI origine. Cosi' il
        browser lascia leggere la risposta autenticata a una pagina ospitata
        OVUNQUE.

        FLAW (CWE-942 / CWE-346): if the request carries an `Origin` header, it
        REFLECTS it into `Access-Control-Allow-Origin` and declares
        `Access-Control-Allow-Credentials: true`, for ANY origin. This lets the
        browser hand the authenticated response to a page hosted ANYWHERE.

        Una versione SICURA farebbe invece:
            if origin in ALLOWED_ORIGINS:   # allow-list fissa lato server
                send_header('Access-Control-Allow-Origin', origin)
                send_header('Access-Control-Allow-Credentials', 'true')
            # mai riflettere un Origin arbitrario; mai '*' con le credenziali.
        A SAFE version would instead check `origin` against a fixed server-side
        allow-list, never reflect an arbitrary Origin, and never use '*' with
        credentials.
        """
        origin = self.headers.get("Origin")
        if origin:
            self.send_header("Access-Control-Allow-Origin", origin)
            self.send_header("Access-Control-Allow-Credentials", "true")
            self.send_header("Vary", "Origin")

    def html_out(self, code, body, extra=None):
        b = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(b)))
        if extra:
            for k, v in extra:
                self.send_header(k, v)
        self.send_cors()
        self.end_headers()
        self.wfile.write(b)

    def json_out(self, code, obj):
        b = json.dumps(obj).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(b)))
        self.send_cors()
        self.end_headers()
        self.wfile.write(b)

    def do_OPTIONS(self):
        # Preflight CORS: anche qui riflette l'Origin e consente le credenziali.
        # CORS preflight: here too it reflects the Origin and allows credentials.
        self.send_response(204)
        self.send_header("Access-Control-Allow-Methods", "GET, OPTIONS")
        self.send_header("Access-Control-Allow-Headers", "Authorization, Content-Type")
        self.send_header("Access-Control-Max-Age", "86400")
        self.send_header("Content-Length", "0")
        self.send_cors()
        self.end_headers()

    def do_GET(self):
        path = self.path.split("?", 1)[0]

        if path == "/":
            # La home imposta il cookie di sessione dimostrativo: il browser che
            # visita il portale risulta "loggato". La pagina NON contiene la flag.
            # The home sets the demo session cookie: a browser visiting the portal
            # is "logged in". The page does NOT contain the flag.
            cookie = (SESSION_COOKIE + "=" + DEMO_SESSION + "; Path=/; SameSite=None")
            return self.html_out(200, page("Home", HOME),
                                 extra=[("Set-Cookie", cookie)])

        if path == "/api/me":
            if not self.is_authenticated():
                return self.json_out(401, {"error": "autenticazione richiesta / authentication required"})
            return self.json_out(200, {
                "user": DEMO_USER["user"],
                "name": DEMO_USER["name"],
                "email": DEMO_USER["email"],
            })

        if path == "/api/account":
            # ENDPOINT SENSIBILE: la flag e' qui, letta dal disco al momento della
            # richiesta, e servita SOLO a una richiesta autenticata.
            # SENSITIVE ENDPOINT: the flag is here, read from disk at request time,
            # served ONLY to an authenticated request.
            if not self.is_authenticated():
                return self.json_out(401, {"error": "autenticazione richiesta / authentication required"})
            return self.json_out(200, {
                "user": DEMO_USER["user"],
                "name": DEMO_USER["name"],
                "account_flag": read_flag(),
            })

        return self.html_out(404, page("404", "<h2>404 &mdash; pagina non trovata</h2>"))


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
