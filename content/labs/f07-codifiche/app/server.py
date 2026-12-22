"""Scuola di Crittografia Lumen (training target).

An intro encoding exercise. The server reads the planted flag at request time and
shows a single "messaggio cifrato": the flag run, IN THIS ORDER, through
  1) ROT13            (letters shifted by 13)
  2) hex-encode       (the ROT13 text's bytes as lowercase hex pairs)
  3) base64-encode    (the hex string's bytes, base64)
The page shows ONLY the final base64 string. The student deduces the layers and
peels them back:  base64 -d  ->  hex -r  ->  ROT13  ->  ACADEMY{...}

Nothing here is secret or clever: encoding is not encryption. Anyone can reverse it.
"""
import base64
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

DATA = "/app/data/"

# ROT13 table (letters only; digits, braces and punctuation pass through unchanged)
ROT13 = str.maketrans(
    "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz",
    "NOPQRSTUVWXYZABCDEFGHIJKLMnopqrstuvwxyzabcdefghijklm",
)


def read(name):
    try:
        with open(DATA + name) as f:
            return f.read().strip()
    except OSError:
        return "(not ready)"


def encode(plain):
    """flag -> ROT13 -> hex -> base64 (the three layers, in order)."""
    rot = plain.translate(ROT13)             # layer 1: ROT13
    hexed = rot.encode().hex()               # layer 2: hex-encode (lowercase pairs)
    b64 = base64.b64encode(hexed.encode())   # layer 3: base64-encode
    return b64.decode()


CSS = ("body{font-family:sans-serif;margin:0;color:#1f2937}"
       "header{background:#4338ca;color:#fff;padding:12px 20px}"
       "main{padding:20px;max-width:760px}"
       "pre{background:#111827;color:#e5e7eb;padding:14px;border-radius:8px;"
       "white-space:pre-wrap;word-break:break-all;font-size:15px}"
       "code{background:#eef2ff;padding:1px 5px;border-radius:4px}")

PAGE = ("""<!doctype html><html lang="it"><head><meta charset="utf-8">"""
        """<title>{title} · Scuola di Crittografia Lumen</title>"""
        """<style>""" + CSS + """</style></head><body>"""
        """<header><b>Scuola di Crittografia Lumen</b> · Esercizio base</header>"""
        """<main>{body}</main></body></html>""")

BODY = """<h1>Messaggio cifrato / Encrypted message</h1>
<p><b>IT:</b> Il nostro corriere ha intercettato questo messaggio. Non è davvero
"cifrato": è solo passato attraverso più <b>codifiche</b> una sopra l'altra.
Riconosci ogni strato e torna indietro fino al testo in chiaro.</p>
<p><b>EN:</b> Our courier intercepted this message. It is not really "encrypted":
it was only run through several <b>encodings</b>, one on top of the other.
Recognise each layer and peel it back to the plaintext.</p>
<pre>{blob}</pre>
<p><b>IT:</b> Il risultato finale è nel formato <code>ACADEMY&#123;...&#125;</code>.
&nbsp; <b>EN:</b> The final result is in the form <code>ACADEMY&#123;...&#125;</code>.</p>"""


class H(BaseHTTPRequestHandler):
    server_version = "LumenCripto/1.0"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("%s - %s\n" % (self.client_address[0], fmt % args))

    def send(self, code, body, ctype="text/html; charset=utf-8"):
        b = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def do_GET(self):
        path = self.path.split("?")[0]
        if path == "/":
            # read the flag AT REQUEST TIME, then re-encode it fresh every time
            blob = encode(read("flag.txt"))
            page = PAGE.replace("{title}", "Messaggio").replace("{body}", BODY.format(blob=blob))
            return self.send(200, page)
        if path == "/robots.txt":
            return self.send(200, "User-agent: *\nDisallow:\n", "text/plain")
        return self.send(404, PAGE.replace("{title}", "404").replace("{body}", "<h2>404</h2>"))


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
