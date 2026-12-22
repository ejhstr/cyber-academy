"""Ferramenta Bianchi online shop (training target).

Intentionally vulnerable: the login and the product search build SQL by pasting user input
(CWE-89). Everything else is ordinary: random session ids, escaped output.
"""
import hashlib, html, secrets, sqlite3, sys, urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from http.cookies import SimpleCookie

DATA = "/app/data/"
DB = "/tmp/negozio.db"
SESSIONS = {}


def read(name):
    try:
        with open(DATA + name) as f:
            return f.read().strip()
    except OSError:
        return "(not ready)"


def setup():
    db = sqlite3.connect(DB)
    db.executescript("""
    DROP TABLE IF EXISTS prodotti; DROP TABLE IF EXISTS utenti; DROP TABLE IF EXISTS segreti;
    CREATE TABLE prodotti(id INTEGER PRIMARY KEY, nome TEXT, descrizione TEXT, prezzo REAL);
    CREATE TABLE utenti(id INTEGER PRIMARY KEY, utente TEXT, password_md5 TEXT, ruolo TEXT);
    CREATE TABLE segreti(id INTEGER PRIMARY KEY, nome TEXT, valore TEXT);
    INSERT INTO prodotti(nome, descrizione, prezzo) VALUES
      ('Trapano a percussione', '750 W, mandrino 13 mm, valigetta inclusa', 89.90),
      ('Martello da carpentiere', 'Testa forgiata 500 g, manico in fibra', 14.50),
      ('Set cacciaviti', '12 pezzi, punte PH/PZ/taglio', 19.90),
      ('Livella laser', 'Croce autolivellante, portata 15 m', 64.00),
      ('Viti per legno', 'Scatola da 200, 4x40 mm, testa svasata', 6.20),
      ('Scala in alluminio', '5 gradini, portata 150 kg', 79.00),
      ('Guanti da lavoro', 'Taglia 9, rivestimento in nitrile', 4.90);
    INSERT INTO utenti(utente, password_md5, ruolo) VALUES
      ('admin', '79446a4546a92eacc83ed9674b3d1e4e', 'admin'),
      ('magazzino', '0227a00441f0bbe2002671d2c592c360', 'magazzino'),
      ('cassa', '44902a9b24a0162bb1fb69dbb9b16dc2', 'cassa');
    INSERT INTO segreti(nome, valore) VALUES
      ('api_fornitori', 'sk_live_51Hbianchi-ordini-2026'),
      ('flag', '');
    """)
    db.commit()
    db.close()


CSS = """body{font-family:sans-serif;margin:0;color:#1f2937}header{background:#b45309;color:#fff;padding:12px 20px;display:flex;gap:18px}
header a{color:#fff}main{padding:20px;max-width:900px}table{border-collapse:collapse;width:100%}td,th{border-bottom:1px solid #e5e7eb;padding:6px 8px;text-align:left}
.err{background:#fee2e2;color:#991b1b;padding:8px 12px;border-radius:6px;font-family:monospace}input{padding:6px}"""

PAGE = """<!doctype html><html lang="it"><head><meta charset="utf-8"><title>{title} · Ferramenta Bianchi</title>
<style>""" + CSS.replace("{", "{{").replace("}", "}}") + """</style></head><body><header><b>Ferramenta Bianchi</b><a href="/">Catalogo</a><a href="/login">Area riservata</a></header>
<main>{body}</main></body></html>"""


class H(BaseHTTPRequestHandler):
    server_version = "Bianchi-Shop/1.4"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("%s - %s\n" % (self.client_address[0], fmt % args))

    def send(self, code, body, extra=None):
        b = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(b)))
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(b)

    def user(self):
        c = SimpleCookie(self.headers.get("Cookie", ""))
        return SESSIONS.get(c["sid"].value) if "sid" in c else None

    def do_GET(self):
        u = urllib.parse.urlsplit(self.path)
        q = urllib.parse.parse_qs(u.query)
        if u.path == "/":
            return self.catalogue(q.get("q", [""])[0])
        if u.path == "/login":
            return self.send(200, PAGE.format(title="Accesso", body=LOGIN_FORM.format(msg="")))
        if u.path == "/area":
            who = self.user()
            if not who:
                return self.send(302, "", {"Location": "/login"})
            body = "<h2>Area riservata</h2><p>Utente: <b>%s</b> · ruolo: <b>%s</b></p>" % (html.escape(who[0]), html.escape(who[1]))
            if who[1] == "admin":
                body += "<p>Pannello amministratore. Chiave di sessione amministrativa: <code>%s</code></p>" % html.escape(read("login.txt"))
            else:
                body += "<p>Nessuna funzione disponibile per il tuo ruolo.</p>"
            return self.send(200, PAGE.format(title="Area", body=body))
        if u.path == "/logout":
            return self.send(302, "", {"Location": "/", "Set-Cookie": "sid=; Max-Age=0; Path=/"})
        if u.path == "/robots.txt":
            return self.send(200, "User-agent: *\nDisallow: /area\n")
        return self.send(404, PAGE.format(title="404", body="<h2>Pagina non trovata</h2>"))

    def do_POST(self):
        if self.path != "/login":
            return self.send(404, PAGE.format(title="404", body="<h2>Pagina non trovata</h2>"))
        n = min(int(self.headers.get("Content-Length", "0") or 0), 4096)
        f = urllib.parse.parse_qs(self.rfile.read(n).decode(errors="replace"))
        utente, password = f.get("utente", [""])[0], f.get("password", [""])[0]
        pw = hashlib.md5(password.encode()).hexdigest()
        # VULNERABLE: user input pasted into the query
        sql = "SELECT utente, ruolo FROM utenti WHERE utente='%s' AND password_md5='%s'" % (utente, pw)
        try:
            db = sqlite3.connect(DB)
            row = db.execute(sql).fetchone()
            db.close()
        except sqlite3.Error as e:
            return self.send(500, PAGE.format(title="Errore", body=LOGIN_FORM.format(
                msg="<p class='err'>Errore del database: %s</p>" % html.escape(str(e)))))
        if not row:
            return self.send(200, PAGE.format(title="Accesso", body=LOGIN_FORM.format(msg="<p class='err'>Credenziali non valide.</p>")))
        sid = secrets.token_hex(16)
        SESSIONS[sid] = (str(row[0]), str(row[1]))
        return self.send(302, "", {"Location": "/area", "Set-Cookie": "sid=%s; Path=/; HttpOnly" % sid})

    def catalogue(self, term):
        rows, err = [], ""
        try:
            db = sqlite3.connect(DB)
            db.execute("UPDATE segreti SET valore=? WHERE nome='flag'", (read("union.txt"),))
            db.commit()
            # VULNERABLE: the search term is pasted into the LIKE string
            sql = "SELECT nome, descrizione, prezzo FROM prodotti WHERE nome LIKE '%%%s%%'" % term
            rows = db.execute(sql).fetchall()
            db.close()
        except sqlite3.Error as e:
            err = "<p class='err'>Errore del database: %s</p>" % html.escape(str(e))
        trs = "".join("<tr><td>%s</td><td>%s</td><td>%s</td></tr>" % tuple(html.escape(str(c)) for c in r[:3]) for r in rows)
        body = ("<h2>Catalogo</h2><form><input name='q' value='%s' placeholder='Cerca un prodotto'> <button>Cerca</button></form>%s"
                "<table><tr><th>Prodotto</th><th>Descrizione</th><th>Prezzo €</th></tr>%s</table>") % (html.escape(term, quote=True), err, trs)
        return self.send(200, PAGE.format(title="Catalogo", body=body))


LOGIN_FORM = """<h2>Area riservata</h2>{msg}<form method="post" action="/login">
<p><input name="utente" placeholder="Utente" autocomplete="off"></p>
<p><input name="password" type="password" placeholder="Password"></p><p><button>Entra</button></p></form>"""

setup()
ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
