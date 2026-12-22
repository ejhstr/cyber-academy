"""NotaBene — Bacheca personale (training target).

Un piccolo portale che RICORDA le preferenze di visualizzazione (tema, lingua)
tra una visita e l'altra. Le preferenze vivono lato client in un cookie `prefs`:
il server le SERIALIZZA con pickle, le codifica in base64 e le mette nel cookie;
a ogni richiesta rilegge il cookie e le DESERIALIZZA per "ricordare" le tue
scelte e mostrartele.

A small portal that REMEMBERS your display preferences (theme, language) across
visits. Preferences live client-side in a `prefs` cookie: the server SERIALIZES
them with pickle, base64-encodes them and puts them in the cookie; on every
request it reads the cookie back and DESERIALIZES it to "remember" your choices
and show them to you.

Difetto intenzionale (CWE-502, Deserialization of Untrusted Data): il cookie è
dato CONTROLLATO DAL CLIENT, eppure il server lo passa a `pickle.loads` senza
alcuna validazione. pickle NON è un formato dati innocuo: durante la
deserializzazione può COSTRUIRE oggetti ed ESEGUIRE codice (opcode REDUCE). Un
oggetto con un metodo __reduce__ opportuno trasforma il "ricorda le preferenze"
in esecuzione di comandi sul server (RCE).

Intentional flaw (CWE-502, Deserialization of Untrusted Data): the cookie is
CLIENT-CONTROLLED data, yet the server feeds it to `pickle.loads` with no
validation. pickle is NOT a harmless data format: while deserializing it can
CONSTRUCT objects and RUN code (the REDUCE opcode). An object with a crafted
__reduce__ turns "remember my preferences" into command execution on the
server (RCE).

RCE DETERMINISTICA E VERIFICABILE (l'output torna nella RISPOSTA HTTP, senza
dipendere dallo stdout del server): il payload è una classe il cui __reduce__
restituisce  (subprocess.check_output, (['cat', '/app/data/flag.txt'],)).
Quando il server esegue `pickle.loads`, pickle CHIAMA check_output(...) e il
RISULTATO (i byte della flag) DIVENTA l'oggetto deserializzato. La pagina poi
mostra `str(prefs)`, quindi la flag compare nel corpo della risposta.

DETERMINISTIC, VERIFIABLE RCE (output comes back in the HTTP RESPONSE, no
reliance on the server's stdout): the payload is a class whose __reduce__
returns  (subprocess.check_output, (['cat', '/app/data/flag.txt'],)).  When the
server runs `pickle.loads`, pickle CALLS check_output(...) and the RESULT (the
flag bytes) BECOMES the deserialized object. The page then renders `str(prefs)`,
so the flag appears in the response body.

La flag è letta dal disco AL MOMENTO DELLA RICHIESTA (da `cat`, come utente
`web`); nulla è cablato nell'immagine. Esiste un percorso NORMALE funzionante:
un dict legittimo serializzato rende semplicemente il tema scelto.

The flag is read from disk AT REQUEST TIME (by `cat`, as the `web` user);
nothing is baked into the image. A working NORMAL path exists: a legitimate
serialized dict simply renders the chosen theme.
"""
import base64
import html
import http.cookies
import pickle
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

# Preferenze predefinite per un nuovo visitatore / default prefs for a new visitor
DEFAULT_PREFS = {"theme": "chiaro", "lang": "it"}

# Temi disponibili -> (sfondo, testo, accento) / available themes -> (bg, fg, accent)
THEMES = {
    "chiaro": ("#f8fafc", "#0f172a", "#0f766e"),
    "scuro":  ("#0b1020", "#e2e8f0", "#2dd4bf"),
    "seppia": ("#f4ecd8", "#433422", "#a8741a"),
}


def pack_prefs(prefs):
    """Come il server 'ricorda' le preferenze: oggetto -> pickle -> base64 -> cookie.
    How the server 'remembers' prefs: object -> pickle -> base64 -> cookie."""
    return base64.b64encode(pickle.dumps(prefs)).decode("ascii")


def load_prefs(cookie_value):
    """VULNERABILE (CWE-502): deserializza dati controllati dal client.
    VULNERABLE (CWE-502): deserializes client-controlled data.

    base64 NON è sicurezza, è solo codifica. `pickle.loads` su input non fidato
    può costruire oggetti arbitrari ed eseguire codice (RCE). Qui non c'è alcun
    controllo: qualunque cosa arrivi nel cookie viene spickled.
    base64 is NOT security, just encoding. `pickle.loads` on untrusted input can
    build arbitrary objects and run code (RCE). There is no check here: whatever
    arrives in the cookie gets unpickled.
    """
    raw = base64.b64decode(cookie_value)      # solo decodifica / just decode
    return pickle.loads(raw)                  # <-- IL BUG / THE BUG (CWE-502)


def page(title, body, prefs):
    """Pagina HTML completa; applica il tema letto dalle preferenze.
    Full HTML page; applies the theme read from the preferences."""
    theme_name = prefs.get("theme") if isinstance(prefs, dict) else None
    bg, fg, accent = THEMES.get(theme_name, THEMES["chiaro"])
    css = (
        "body{font-family:system-ui,sans-serif;margin:0;background:" + bg + ";color:" + fg + "}"
        "header{background:" + accent + ";color:#fff;padding:14px 22px;"
        "display:flex;justify-content:space-between}"
        "header a{color:#f0fdfa;margin-left:16px;text-decoration:none}"
        "main{padding:22px;max-width:820px;margin:0 auto}"
        "input,select{padding:8px}"
        ".btn{background:" + accent + ";color:#fff;border:0;padding:9px 16px;"
        "cursor:pointer;border-radius:4px}"
        "pre{background:#0b1020;color:#99f6e4;padding:12px;border-radius:6px;overflow:auto;"
        "white-space:pre-wrap;word-break:break-word}"
        "code{background:rgba(127,127,127,.18);padding:1px 5px;border-radius:4px}"
        ".card{background:rgba(127,127,127,.08);border:1px solid rgba(127,127,127,.25);"
        "border-radius:8px;padding:16px}"
        "a{color:" + accent + "}.muted{opacity:.7}"
    )
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · NotaBene</title><style>" + css + "</style></head><body>"
            "<header><b>NotaBene — Bacheca personale / Personal board</b>"
            "<nav><a href='/'>Home</a><a href='/preferenze'>Preferenze / Preferences</a></nav>"
            "</header><main>" + body + "</main></body></html>")


def home_body(prefs, error=None):
    """Mostra il tema corrente e RISTAMPA l'oggetto deserializzato (str(prefs)).
    Shows the current theme and ECHOES the deserialized object (str(prefs))."""
    if isinstance(prefs, dict):
        theme_val = prefs.get("theme", "chiaro")
        lang_val = prefs.get("lang", "it")
    else:
        # Il cookie ha deserializzato qualcosa che non è un dict (es. l'esito di
        # un payload): lo mostriamo comunque.
        # The cookie deserialized to something that is not a dict (e.g. a
        # payload's result): we still display it.
        theme_val = prefs
        lang_val = "?"

    parts = [
        "<h2>Bentornato / Welcome back</h2>",
        "<p>Ho ricordato le tue preferenze dal cookie <code>prefs</code>. / "
        "I remembered your preferences from the <code>prefs</code> cookie.</p>",
        "<div class='card'>",
        "<p>Tema attuale / Current theme: <b>" + html.escape(str(theme_val)) + "</b>"
        " &middot; Lingua / Language: <b>" + html.escape(str(lang_val)) + "</b></p>",
        "<p class='muted'>Stato caricato dal cookie (preferenze deserializzate) / "
        "State loaded from the cookie (deserialized preferences):</p>",
        # ECHO: è QUI che la flag compare quando __reduce__ ha eseguito il comando.
        # ECHO: this is WHERE the flag shows up once __reduce__ ran the command.
        "<pre>" + html.escape(str(prefs)) + "</pre>",
        "</div>",
    ]
    if error:
        parts.append("<p class='muted'>Cookie non leggibile (" + html.escape(error) +
                     "), uso i valori predefiniti. / Cookie unreadable, using defaults.</p>")
    parts.append("<p><a href='/preferenze'>Modifica le tue preferenze / "
                 "Change your preferences &rarr;</a></p>")
    return "".join(parts)


def prefs_form(prefs):
    cur = prefs.get("theme", "chiaro") if isinstance(prefs, dict) else "chiaro"
    opts = "".join(
        "<option value='" + t + "'" + (" selected" if t == cur else "") + ">" + t + "</option>"
        for t in THEMES
    )
    cur_lang = prefs.get("lang", "it") if isinstance(prefs, dict) else "it"
    lang_opts = "".join(
        "<option value='" + l + "'" + (" selected" if l == cur_lang else "") + ">" + l + "</option>"
        for l in ("it", "en")
    )
    return ("<h2>Preferenze / Preferences</h2>"
            "<form method='post' action='/preferenze' class='card'>"
            "<p>Tema / Theme<br><select name='theme'>" + opts + "</select></p>"
            "<p>Lingua / Language<br><select name='lang'>" + lang_opts + "</select></p>"
            "<button class='btn'>Salva / Save</button></form>"
            "<p class='muted'>Le preferenze vengono salvate nel cookie <code>prefs</code> "
            "(oggetto serializzato, codificato in base64). / Preferences are saved in the "
            "<code>prefs</code> cookie (a serialized object, base64-encoded).</p>")


class H(BaseHTTPRequestHandler):
    server_version = "NotaBene/1.1"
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

    def redirect(self, where, extra_headers=None):
        self.send_response(303)
        self.send_header("Location", where)
        for k, v in (extra_headers or []):
            self.send_header(k, v)
        self.end_headers()

    def prefs_cookie(self):
        jar = http.cookies.SimpleCookie(self.headers.get("Cookie", ""))
        if "prefs" in jar:
            return jar["prefs"].value
        return None

    def do_GET(self):
        u = urllib.parse.urlsplit(self.path)

        if u.path == "/":
            cookie_value = self.prefs_cookie()
            error = None
            extra = []
            if cookie_value:
                try:
                    # VULNERABILE: il cookie del client viene deserializzato con pickle.
                    # VULNERABLE: the client cookie is deserialized with pickle.
                    prefs = load_prefs(cookie_value)
                except Exception as e:  # cookie corrotto -> torna ai default / corrupt -> defaults
                    prefs = dict(DEFAULT_PREFS)
                    error = str(e)
            else:
                # Primo accesso: pianta un cookie di preferenze predefinito.
                # First visit: plant a default preferences cookie.
                prefs = dict(DEFAULT_PREFS)
                extra = [("Set-Cookie", "prefs=" + pack_prefs(prefs) + "; Path=/")]
            return self.send_html(200, page("Home", home_body(prefs, error), prefs), extra)

        if u.path == "/preferenze":
            cookie_value = self.prefs_cookie()
            try:
                prefs = load_prefs(cookie_value) if cookie_value else dict(DEFAULT_PREFS)
            except Exception:
                prefs = dict(DEFAULT_PREFS)
            if not isinstance(prefs, dict):
                prefs = dict(DEFAULT_PREFS)
            return self.send_html(200, page("Preferenze / Preferences", prefs_form(prefs), prefs))

        return self.send_html(404, page("404",
            "<h2>404 — pagina non trovata / page not found</h2>", DEFAULT_PREFS))

    def do_POST(self):
        u = urllib.parse.urlsplit(self.path)
        if u.path == "/preferenze":
            ln = int(self.headers.get("Content-Length", 0) or 0)
            form = urllib.parse.parse_qs(self.rfile.read(ln).decode("utf-8", "replace")) if ln else {}
            theme = form.get("theme", ["chiaro"])[0]
            lang = form.get("lang", ["it"])[0]
            if theme not in THEMES:
                theme = "chiaro"
            if lang not in ("it", "en"):
                lang = "it"
            # Percorso NORMALE: il server serializza un dict legittimo nel cookie.
            # NORMAL path: the server serializes a legitimate dict into the cookie.
            prefs = {"theme": theme, "lang": lang}
            cookie = ("Set-Cookie", "prefs=" + pack_prefs(prefs) + "; Path=/")
            return self.redirect("/", [cookie])
        return self.send_html(404, page("404", "<h2>404</h2>", DEFAULT_PREFS))


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
