"""Portale Aziendale — autenticazione JWT (training target).

Un piccolo portale aziendale che rilascia un JSON Web Token (JWT, HS256) al
login. Il JWT è implementato A MANO sulla sola libreria standard di Python
(base64url + hmac + hashlib + json): NON c'è alcuna dipendenza da PyJWT.

A small company portal that issues a JSON Web Token (JWT, HS256) on login. The
JWT is implemented BY HAND on the Python standard library only
(base64url + hmac + hashlib + json): there is NO PyJWT dependency.

Difetto intenzionale (CWE-347, Improper Verification of Cryptographic
Signature): il VERIFICATORE del token si fida dell'algoritmo dichiarato
nell'header del token.

  * PRIMARIO — alg:none. Se l'header dice {"alg":"none"} il verificatore accetta
    il token SENZA controllare alcuna firma. Un attaccante forgia
        header    = {"typ":"JWT","alg":"none"}
        payload   = {"user":"admin","role":"admin"}
        signature = (vuota)
    cioè la stringa  base64url(header) + "." + base64url(payload) + "."  e viene
    accettato come amministratore.

  * SECONDARIO — segreto HMAC debole ("secret"). Poiché la chiave di firma è
    banale, un token HS256 catturato può anche essere crackato/rifirmato
    offline. Citato nella soluzione; il percorso deterministico è alg:none.

Endpoint:
    POST /login     (form o JSON: utente/password) -> token HS256 firmato, nel
                    corpo della risposta e in un cookie `token`, per una tabella
                    di utenti NON amministratori.
    GET  /api/me    -> restituisce le claim trasportate dal token presentato.
    GET  /admin     -> restituisce la flag SOLO se le claim dicono role==admin
                    (o user==admin). La flag è letta dal disco AL MOMENTO DELLA
                    RICHIESTA; nulla è cablato nell'immagine.

Il token è letto dall'header `Authorization: Bearer <token>` oppure, in mancanza
di quello, dal cookie `token`.
"""
import base64
import hashlib
import hmac
import html
import http.cookies
import json
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

DATA = "/app/data/"
FLAG_FILE = DATA + "flag.txt"

# DIFETTO SECONDARIO (CWE-347): segreto HMAC banalmente debole. Un deployment
# reale deve usare una chiave lunga e casuale; "secret" si trova per forza bruta,
# quindi un token catturato può essere rifirmato offline. L'exploit deterministico
# qui sotto non ne ha nemmeno bisogno.
# SECONDARY FLAW (CWE-347): a trivially weak HMAC secret. A real deployment must
# use a long random key; "secret" can be brute-forced, so a captured token can be
# re-signed offline. The deterministic exploit below does not even need it.
SECRET = b"secret"

# Tabella utenti cablata nel codice. Sono account normali, NON amministratori:
# il login rilascia un token con role=user. Esiste una riga `admin`, ma la sua
# password è lunga e casuale, quindi non puoi autenticarti come amministratore
# nel modo normale: devi invece forgiare un token (è il punto del laboratorio).
# In-code user table. These are ordinary, NON-admin accounts: logging in gives a
# role=user token. There is an `admin` row, but its password is long and random,
# so you cannot authenticate as the administrator the normal way — you must forge
# a token instead (that is the point of the lab).
USERS = {
    "mrossi":   {"password": "password123",        "role": "user",  "name": "Mario Rossi"},
    "lbianchi": {"password": "primavera!2025",      "role": "user",  "name": "Luca Bianchi"},
    "admin":    {"password": "S3b!qZ8kR2wUx5Lp#vN", "role": "admin", "name": "Amministratore"},
}


def read_flag():
    # lettura AL MOMENTO DELLA RICHIESTA: prende ciò che la piattaforma pianta come root
    # read AT REQUEST TIME: picks up whatever the platform planted as root
    try:
        with open(FLAG_FILE) as f:
            return f.read().strip()
    except OSError:
        return "(non pronto / not ready)"


# ---- JWT (HS256) implementato a mano sulla libreria standard --------------
# ---- JWT (HS256) implemented by hand on the standard library --------------

def b64url_encode(raw):
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode("ascii")


def b64url_decode(seg):
    pad = "=" * (-len(seg) % 4)
    return base64.urlsafe_b64decode(seg + pad)


def hs256_sign(signing_input, secret):
    mac = hmac.new(secret, signing_input.encode("ascii"), hashlib.sha256).digest()
    return b64url_encode(mac)


def make_token(claims):
    header = {"typ": "JWT", "alg": "HS256"}
    h = b64url_encode(json.dumps(header, separators=(",", ":")).encode())
    p = b64url_encode(json.dumps(claims, separators=(",", ":")).encode())
    return h + "." + p + "." + hs256_sign(h + "." + p, SECRET)


def verify_token(token):
    """Restituisce il dict delle claim se il token è "valido", altrimenti None.
    Return the claims dict if the token is "valid", else None.

    VULNERABILE (CWE-347): l'algoritmo è preso dall'header controllato
    dall'attaccante. Quando vale `none` la firma non viene controllata affatto.
    VULNERABLE (CWE-347): the algorithm is taken from the attacker-controlled
    header. When it is `none` the signature is not checked at all.
    """
    parts = token.split(".")
    if len(parts) != 3:               # header . payload . signature (anche vuota / possibly empty)
        return None
    h_b64, p_b64, sig = parts
    try:
        header = json.loads(b64url_decode(h_b64))
        claims = json.loads(b64url_decode(p_b64))
    except Exception:
        return None
    if not isinstance(header, dict) or not isinstance(claims, dict):
        return None
    alg = header.get("alg", "")
    # IL BUG / THE BUG: ci si fida dell'algoritmo dichiarato nell'header.
    if isinstance(alg, str) and alg.lower() == "none":
        return claims                 # accettato SENZA alcun controllo di firma / accepted with NO signature check
    if alg == "HS256":
        expected = hs256_sign(h_b64 + "." + p_b64, SECRET)
        if hmac.compare_digest(expected, sig):
            return claims
        return None
    return None                       # algoritmo sconosciuto -> rifiuta / unknown algorithm -> reject


# ---------------------------------------------------------------------------

CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#0f172a;background:#f1f5f9}"
       "header{background:#1e293b;color:#fff;padding:14px 22px;display:flex;justify-content:space-between}"
       "header a{color:#94a3b8;margin-left:16px;text-decoration:none}"
       "main{padding:22px;max-width:820px;margin:0 auto}"
       "input{padding:8px;width:260px;max-width:80%}"
       ".btn{background:#4338ca;color:#fff;border:0;padding:9px 16px;cursor:pointer;border-radius:4px}"
       "pre{background:#0b1020;color:#c7d2fe;padding:12px;border-radius:6px;overflow:auto;"
       "white-space:pre-wrap;word-break:break-word}"
       "code{background:#e2e8f0;padding:1px 5px;border-radius:4px}"
       "table{border-collapse:collapse;width:100%;background:#fff;margin:8px 0}"
       "td,th{border:1px solid #e2e8f0;padding:7px 10px;text-align:left}"
       "a{color:#4338ca}.muted{color:#64748b}"
       ".card{background:#fff;border:1px solid #e2e8f0;border-radius:8px;padding:16px}")


def page(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · Portale Aziendale</title><style>" + CSS + "</style></head><body>"
            "<header><b>Delta Servizi S.r.l. — Portale Aziendale / Company Portal</b>"
            "<nav><a href='/'>Home</a><a href='/login'>Accedi / Log in</a></nav></header>"
            "<main>" + body + "</main></body></html>")


HOME = ("<h2>Area riservata / Restricted area</h2>"
        "<p>Questo portale rilascia un <b>token JWT</b> all'accesso. Il token prova la tua "
        "identità nelle chiamate successive. / This portal issues a <b>JWT</b> on login. The "
        "token proves your identity on later calls.</p>"
        "<p><a href='/login'>Accedi per ricevere il tuo token / Log in to get your token →</a></p>"
        "<div class='card'><p class='muted'>Interfaccia di programmazione / API:</p>"
        "<table><tr><th>Endpoint</th><th>Descrizione / Description</th></tr>"
        "<tr><td><code>POST /login</code></td><td>Autenticazione (form o JSON: <code>utente</code>, "
        "<code>password</code>). Restituisce un token HS256. / Authentication (form or JSON). "
        "Returns an HS256 token.</td></tr>"
        "<tr><td><code>GET /api/me</code></td><td>Mostra le claim del token presentato. / Shows the "
        "claims of the presented token.</td></tr>"
        "<tr><td><code>GET /admin</code></td><td>Riservato agli amministratori "
        "(<code>role=admin</code>). / Administrators only.</td></tr></table>"
        "<p class='muted'>Presenta il token in <code>Authorization: Bearer &lt;token&gt;</code> "
        "o nel cookie <code>token</code>. / Present the token in "
        "<code>Authorization: Bearer &lt;token&gt;</code> or in the <code>token</code> cookie.</p>"
        "</div>")


LOGIN_FORM = ("<h2>Accedi / Log in</h2>"
              "<form method='post' action='/login' class='card'>"
              "<p>Utente / User<br><input name='utente'></p>"
              "<p>Password<br><input name='password' type='password'></p>"
              "<button class='btn'>Entra / Enter</button></form>"
              "<p class='muted'>Puoi anche autenticarti via JSON: / You can also authenticate via "
              "JSON:<br><code>curl -s -H 'Content-Type: application/json' "
              "-d '{\"utente\":\"...\",\"password\":\"...\"}' http://.../login</code></p>")


class H(BaseHTTPRequestHandler):
    server_version = "PortaleAuth/1.0"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("%s - %s\n" % (self.client_address[0], fmt % args))

    def send_html(self, code, body, extra_headers=None):
        b = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(b)))
        for k, v in (extra_headers or []):
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(b)

    def send_json(self, code, obj, extra_headers=None):
        b = json.dumps(obj, ensure_ascii=False, indent=2).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(b)))
        for k, v in (extra_headers or []):
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(b)

    def wants_json(self):
        return ("application/json" in self.headers.get("Accept", "")
                or "application/json" in self.headers.get("Content-Type", ""))

    def presented_token(self):
        # Authorization: Bearer <token> ha la precedenza, poi il cookie `token`.
        # Authorization: Bearer <token> takes precedence, then the `token` cookie.
        auth = self.headers.get("Authorization", "")
        if auth.startswith("Bearer "):
            tok = auth[len("Bearer "):].strip()
            if tok:
                return tok
        jar = http.cookies.SimpleCookie(self.headers.get("Cookie", ""))
        if "token" in jar:
            return jar["token"].value
        return None

    # ---- GET ----
    def do_GET(self):
        u = urllib.parse.urlsplit(self.path)

        if u.path == "/":
            return self.send_html(200, page("Home", HOME))

        if u.path == "/login":
            return self.send_html(200, page("Accedi / Log in", LOGIN_FORM))

        if u.path == "/api/me":
            tok = self.presented_token()
            claims = verify_token(tok) if tok else None
            if claims is None:
                return self.send_json(401, {
                    "errore": "nessun token valido presentato",
                    "error": "no valid token presented",
                })
            # restituisce le claim trasportate dal token / echo the token's claims
            return self.send_json(200, {"claims": claims})

        if u.path == "/admin":
            tok = self.presented_token()
            claims = verify_token(tok) if tok else None
            is_admin = bool(claims) and (claims.get("role") == "admin" or claims.get("user") == "admin")
            if not is_admin:
                msg_it = "Accesso negato: serve un token con role=admin."
                msg_en = "Access denied: an admin token (role=admin) is required."
                if self.wants_json():
                    return self.send_json(403, {"errore": msg_it, "error": msg_en})
                return self.send_html(403, page("Accesso negato / Access denied",
                    "<h2>Accesso negato / Access denied</h2>"
                    "<p>" + msg_it + " / " + msg_en + "</p>"
                    "<p class='muted'><a href='/login'>← Accedi / Log in</a></p>"))
            flag = read_flag()            # letta al momento della richiesta / read at request time
            if self.wants_json():
                return self.send_json(200, {"flag": flag,
                                            "messaggio": "Benvenuto, amministratore.",
                                            "message": "Welcome, administrator."})
            return self.send_html(200, page("Pannello admin / Admin panel",
                "<h2>Pannello amministrativo / Admin panel</h2>"
                "<p>Benvenuto, amministratore. / Welcome, administrator.</p>"
                "<p>Flag riservata / Confidential flag:</p>"
                "<pre>" + html.escape(flag) + "</pre>"))

        return self.send_html(404, page("404", "<h2>404 — pagina non trovata / page not found</h2>"))

    # ---- POST ----
    def do_POST(self):
        u = urllib.parse.urlsplit(self.path)
        if u.path != "/login":
            return self.send_html(404, page("404", "<h2>404</h2>"))

        ln = int(self.headers.get("Content-Length", 0) or 0)
        raw = self.rfile.read(ln) if ln > 0 else b""
        ctype = self.headers.get("Content-Type", "")
        if "application/json" in ctype:
            try:
                data = json.loads(raw.decode("utf-8") or "{}")
            except Exception:
                data = {}
            utente = str(data.get("utente", ""))
            password = str(data.get("password", ""))
        else:
            form = urllib.parse.parse_qs(raw.decode("utf-8", "replace"))
            utente = form.get("utente", [""])[0]
            password = form.get("password", [""])[0]

        account = USERS.get(utente)
        if not account or password != account["password"]:
            msg_it = "Credenziali errate."
            msg_en = "Invalid credentials."
            if self.wants_json():
                return self.send_json(401, {"errore": msg_it, "error": msg_en})
            return self.send_html(401, page("Accesso negato / Access denied",
                "<h2>" + msg_it + " / " + msg_en + "</h2>"
                "<p><a href='/login'>Riprova / Try again</a></p>"))

        claims = {"user": utente, "role": account["role"]}
        token = make_token(claims)
        cookie = ("Set-Cookie", "token=" + token + "; Path=/; HttpOnly")

        if self.wants_json():
            return self.send_json(200, {"token": token, "utente": utente,
                                        "ruolo": account["role"]}, [cookie])
        return self.send_html(200, page("Accesso riuscito / Logged in",
            "<h2>Accesso riuscito / Logged in</h2>"
            "<p>Benvenuto, " + html.escape(account["name"]) + ". Ecco il tuo token JWT. / "
            "Welcome, " + html.escape(account["name"]) + ". Here is your JWT.</p>"
            "<pre>" + html.escape(token) + "</pre>"
            "<p class='muted'>Claim / Claims: <code>" + html.escape(json.dumps(claims)) + "</code>. "
            "Usalo con <code>GET /api/me</code> e <code>GET /admin</code>. / "
            "Use it with <code>GET /api/me</code> and <code>GET /admin</code>.</p>"), [cookie])


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
