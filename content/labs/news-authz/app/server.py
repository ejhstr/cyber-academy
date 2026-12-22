"""Geoportale Comunale — servizio OWS (training target).
   Municipal geo-portal — OWS service (training target).

Riproduce CVE-2026-129243 (GeoServer, CWE-863 Incorrect Authorization, KEV;
advisory GHSA-rv5g-g2r9-58rj): un bypass di autorizzazione dovuto a una
*confusione di parsing* fra il DISPATCHER e il livello di SICUREZZA.

Reproduces CVE-2026-129243 (GeoServer, CWE-863 Incorrect Authorization, KEV;
advisory GHSA-rv5g-g2r9-58rj): an authorization bypass caused by a *parsing
confusion* between the DISPATCHER and the SECURITY layer.

Meccanismo reale / real mechanism
---------------------------------
In GeoServer un parametro `service` CON UN PREFISSO (es. `service=x/WFS`) veniva
RISOLTO al servizio WFS dal dispatcher, ma la SICUREZZA controllava il nome NON
RISOLTO `x/WFS`. Nessuna regola corrispondeva, quindi le operazioni riservate in
service-security giravano SENZA controllo di ruolo. La configurazione di default
riserva CreateStoredQuery/DropStoredQuery agli amministratori, perciò utenti
ANONIMI potevano creare/eliminare le stored query WFS.

In GeoServer a `service` parameter WITH A PREFIX (e.g. `service=x/WFS`) was
RESOLVED to the WFS service by the dispatcher, but SECURITY checked the
UNRESOLVED name `x/WFS`. No rule matched, so operations restricted in
service-security ran WITH NO role check. The default config restricts
CreateStoredQuery/DropStoredQuery to administrators, so ANONYMOUS users could
create/delete WFS stored queries.

Re-implementazione generica / generic re-implementation
-------------------------------------------------------
Endpoint:  GET /ows?service=<svc>&request=<op>

  * DISPATCHER (resolve_service): risolve `service` prendendo la parte DOPO
    L'ULTIMO '/'  ->  `x/admin` diventa `admin`, `admin` resta `admin`.
    resolves `service` by taking the part AFTER THE LAST '/'  ->  `x/admin`
    becomes `admin`, `admin` stays `admin`.

  * SICUREZZA / SECURITY (authorize): autorizza usando il valore `service`
    GREZZO / NON RISOLTO contro un ruleset (service-security).
    authorizes using the RAW / UNRESOLVED `service` value against a ruleset.

  * Regola di default / default rule: sotto il servizio `admin`, le operazioni
    `ReadSecret` e `DumpConfig` richiedono il ruolo admin. L'anonimo non ha ruoli.
    under service `admin`, operations `ReadSecret` and `DumpConfig` require the
    admin role. Anonymous has no role.

IL BUG / THE BUG: la sicurezza controlla il grezzo `x/admin` (nessuna regola ->
trattato come NON ristretto -> consentito) mentre il dispatcher esegue
l'operazione RISOLTA `admin`. Un attaccante anonimo scavalca il controllo.
Security checks the raw `x/admin` (no rule -> treated as UNRESTRICTED ->
allowed) while the dispatcher runs the RESOLVED `admin` operation. An anonymous
attacker bypasses the check.

  service=admin&request=ReadSecret     -> 403 per l'anonimo: la regola combacia
                                          (service-security riserva ReadSecret).
                                          403 for anonymous: the rule matches.
  service=x/admin&request=ReadSecret   -> la sicurezza vede `x/admin` (nessuna
                                          regola, consentito), il dispatcher
                                          risolve `admin` ed ESEGUE ReadSecret ->
                                          restituisce la flag.
                                          security sees `x/admin` (no rule,
                                          allowed), the dispatcher resolves
                                          `admin` and RUNS ReadSecret -> returns
                                          the flag.
  request=GetCapabilities              -> operazione PUBBLICA, sempre disponibile
                                          (per contrasto). public op, always on.

La flag è letta da /app/data/flag.txt AL MOMENTO DELLA RICHIESTA; nulla è cablato
nell'immagine. / The flag is read from /app/data/flag.txt AT REQUEST TIME;
nothing is baked into the image.
"""
import base64
import html
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

DATA = "/app/data/"
FLAG_FILE = DATA + "flag.txt"

# Account amministratore. L'autenticazione (HTTP Basic) è l'UNICO modo "legittimo"
# per ottenere il ruolo admin. La password è lunga e casuale: NON si indovina, il
# laboratorio è il bypass di autorizzazione, non il login.
# Administrator account. Authentication (HTTP Basic) is the ONLY "legitimate" way
# to get the admin role. The password is long and random: it is NOT guessable —
# the lab is the authorization bypass, not the login.
ADMIN_USER = "admin"
ADMIN_PASS = "G7x#Pm2$Qv9!Lt4zR8wB1nC"


def read_flag():
    # lettura AL MOMENTO DELLA RICHIESTA: prende ciò che la piattaforma pianta come root
    # read AT REQUEST TIME: picks up whatever the platform plants as root
    try:
        with open(FLAG_FILE) as f:
            return f.read().strip()
    except OSError:
        return "(non pronto / not ready)"


# --- Ruleset di service-security -------------------------------------------
# --- Service-security ruleset ----------------------------------------------
# Chiave = NOME DEL SERVIZIO. Ogni voce mappa un'operazione ai ruoli ammessi.
# QUESTO ruleset viene consultato con la stringa `service` GREZZA / NON RISOLTA
# presa dalla richiesta: è il difetto. (Analogo alla config di default di
# GeoServer che riserva CreateStoredQuery/DropStoredQuery agli amministratori.)
# Key = SERVICE NAME. Each entry maps an operation to the roles allowed to run
# it. THIS ruleset is consulted with the RAW / UNRESOLVED `service` string taken
# from the request: that is the flaw. (Analogous to GeoServer's default config
# restricting CreateStoredQuery/DropStoredQuery to administrators.)
RESTRICTED = {
    "admin": {
        "ReadSecret": {"admin"},   # legge il segreto / reads the secret (flag)
        "DumpConfig": {"admin"},   # esporta la config / dumps the config
    },
}


def resolve_service(raw_service):
    """DISPATCHER: risolve il nome del servizio prendendo la parte dopo l'ultimo
    '/'. `x/admin` -> `admin`, `admin` -> `admin`. Così un prefisso qualsiasi non
    cambia il servizio eseguito.
    DISPATCHER: resolves the service name by taking the part after the last '/'.
    `x/admin` -> `admin`, `admin` -> `admin`. So any prefix does not change the
    service that actually runs."""
    return raw_service.rsplit("/", 1)[-1]


def authorize(raw_service, operation, roles):
    """SICUREZZA / SECURITY. Restituisce True se l'operazione è consentita.

    VULNERABILE (CWE-863): la ricerca nel ruleset usa `raw_service`, cioè il
    valore GREZZO / NON RISOLTO. Se nessuna regola corrisponde (es. `x/admin`),
    l'operazione è trattata come NON ristretta e passa senza controllo di ruolo.
    VULNERABLE (CWE-863): the ruleset lookup uses `raw_service`, i.e. the RAW /
    UNRESOLVED value. If no rule matches (e.g. `x/admin`), the operation is
    treated as UNRESTRICTED and passes with no role check."""
    rule = RESTRICTED.get(raw_service)        # <-- GREZZO / RAW: `x/admin` manca -> None
    if rule is None:
        return True                            # nessuna regola -> consentito / no rule -> allowed  (IL BUG / THE BUG)
    allowed = rule.get(operation)
    if allowed is None:
        return True                            # operazione non ristretta / operation not restricted
    return bool(set(roles) & allowed)          # serve uno dei ruoli ammessi / needs one of the allowed roles


def caller_roles(handler):
    """Ruoli del chiamante. Anonimo = nessun ruolo. / Caller roles. Anonymous = none.
    Il ruolo admin si ottiene solo autenticandosi (HTTP Basic). / The admin role
    is obtained only by authenticating (HTTP Basic)."""
    auth = handler.headers.get("Authorization", "")
    if auth.startswith("Basic "):
        try:
            user, _, pw = base64.b64decode(auth[6:]).decode("utf-8", "replace").partition(":")
        except Exception:
            return set()
        if user == ADMIN_USER and pw == ADMIN_PASS:
            return {"admin"}
    return set()


# --- Documenti di risposta (stile OWS) -------------------------------------
# --- Response documents (OWS-style) ----------------------------------------

def capabilities_doc():
    # GetCapabilities elenca i servizi e le operazioni, come un vero endpoint OWS.
    # GetCapabilities lists services and operations, like a real OWS endpoint.
    return (
        "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"
        "<Capabilities version=\"1.0.0\" service=\"OWS\">\n"
        "  <!-- Operazioni disponibili / Available operations -->\n"
        "  <OperationsMetadata>\n"
        "    <Service name=\"public\">\n"
        "      <Operation name=\"GetCapabilities\" access=\"public\"/>\n"
        "    </Service>\n"
        "    <Service name=\"admin\">\n"
        "      <Operation name=\"GetCapabilities\" access=\"public\"/>\n"
        "      <Operation name=\"ReadSecret\" access=\"role:admin\"/>\n"
        "      <Operation name=\"DumpConfig\" access=\"role:admin\"/>\n"
        "    </Service>\n"
        "  </OperationsMetadata>\n"
        "</Capabilities>\n"
    )


def read_secret_doc():
    # ReadSecret: operazione amministrativa che legge il segreto dal disco.
    # ReadSecret: administrative operation that reads the secret from disk.
    return (
        "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"
        "<AdminSecret service=\"admin\" request=\"ReadSecret\">\n"
        "  <!-- letto da /app/data/flag.txt al momento della richiesta -->\n"
        "  <!-- read from /app/data/flag.txt at request time -->\n"
        "  <value>" + html.escape(read_flag()) + "</value>\n"
        "</AdminSecret>\n"
    )


def dump_config_doc():
    # DumpConfig: operazione amministrativa, riservata come ReadSecret (per
    # mostrare che la regola copre più operazioni). Non contiene la flag.
    # DumpConfig: administrative operation, restricted like ReadSecret (to show
    # the rule covers several operations). It does not contain the flag.
    return (
        "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"
        "<AdminConfig service=\"admin\" request=\"DumpConfig\">\n"
        "  <setting name=\"service.title\">Geoportale Comunale</setting>\n"
        "  <setting name=\"anonymous.role\">(nessuno / none)</setting>\n"
        "  <setting name=\"secret.source\">/app/data/flag.txt (via ReadSecret)</setting>\n"
        "</AdminConfig>\n"
    )


def service_exception(code, locator, text):
    return (
        "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"
        "<ServiceExceptionReport version=\"1.0.0\">\n"
        "  <ServiceException code=\"" + html.escape(code) + "\" locator=\"" +
        html.escape(locator) + "\">" + html.escape(text) + "</ServiceException>\n"
        "</ServiceExceptionReport>\n"
    )


# --- Pagina iniziale (HTML) ------------------------------------------------
# --- Landing page (HTML) ---------------------------------------------------

CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#0f172a;background:#f1f5f9}"
       "header{background:#14532d;color:#fff;padding:14px 22px;display:flex;justify-content:space-between}"
       "header a{color:#bbf7d0;margin-left:16px;text-decoration:none}"
       "main{padding:22px;max-width:860px;margin:0 auto}"
       ".card{background:#fff;border:1px solid #e2e8f0;border-radius:8px;padding:16px;margin:12px 0}"
       "pre{background:#0b1020;color:#bbf7d0;padding:12px;border-radius:6px;overflow:auto;"
       "white-space:pre-wrap;word-break:break-word}"
       "code{background:#e2e8f0;padding:1px 5px;border-radius:4px}"
       "table{border-collapse:collapse;width:100%;background:#fff;margin:8px 0}"
       "td,th{border:1px solid #e2e8f0;padding:7px 10px;text-align:left}"
       "a{color:#14532d}.muted{color:#64748b}")


def page(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · Geoportale OWS</title><style>" + CSS + "</style></head><body>"
            "<header><b>Comune di Marina — Geoportale OWS / OWS geo-portal</b>"
            "<nav><a href='/'>Home</a></nav></header><main>" + body + "</main></body></html>")


HOME = ("<h2>Servizio OWS / OWS service</h2>"
        "<p>Questo nodo espone un endpoint in stile <b>OGC Web Services (OWS)</b>. Le richieste si "
        "fanno su <code>GET /ows</code> con i parametri <code>service</code> e <code>request</code>. / "
        "This node exposes an <b>OGC Web Services (OWS)</b>-style endpoint. Requests go to "
        "<code>GET /ows</code> with the <code>service</code> and <code>request</code> parameters.</p>"
        "<div class='card'><p class='muted'>Esempio pubblico / Public example:</p>"
        "<pre>GET /ows?service=public&amp;request=GetCapabilities</pre>"
        "<p><code>GetCapabilities</code> elenca i servizi e le operazioni disponibili. / "
        "<code>GetCapabilities</code> lists the available services and operations.</p></div>"
        "<div class='card'><p>Alcune operazioni del servizio <code>admin</code> "
        "(<code>ReadSecret</code>, <code>DumpConfig</code>) sono <b>riservate agli amministratori</b> "
        "dal livello di sicurezza del servizio. / Some operations of the <code>admin</code> service "
        "(<code>ReadSecret</code>, <code>DumpConfig</code>) are <b>restricted to administrators</b> by "
        "the service security layer.</p>"
        "<pre>GET /ows?service=admin&amp;request=ReadSecret   ->  403 (ruolo admin richiesto / admin role required)</pre>"
        "</div>")


class H(BaseHTTPRequestHandler):
    server_version = "GeoOWS/1.2"
    sys_version = ""

    def log_message(self, fmt, *args):
        sys.stdout.write("%s - %s\n" % (self.client_address[0], fmt % args))

    def _send(self, code, ctype, body):
        b = body.encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def send_html(self, code, body):
        self._send(code, "text/html; charset=utf-8", body)

    def send_xml(self, code, body):
        self._send(code, "application/xml; charset=utf-8", body)

    def send_ows_exception(self, code, ows_code, text):
        self._send(code, "application/xml; charset=utf-8",
                   service_exception(ows_code, "service-security", text))

    def run_operation(self, service, operation, raw_service):
        # DISPATCHER: esegue l'operazione sul servizio RISOLTO.
        # DISPATCHER: runs the operation on the RESOLVED service.
        if operation == "GetCapabilities":
            return self.send_xml(200, capabilities_doc())          # pubblica / public
        if service == "admin" and operation == "ReadSecret":
            return self.send_xml(200, read_secret_doc())           # legge la flag / reads the flag
        if service == "admin" and operation == "DumpConfig":
            return self.send_xml(200, dump_config_doc())
        return self.send_ows_exception(400, "OperationNotSupported",
            "Operazione '%s' non disponibile per il servizio '%s'. / "
            "Operation '%s' is not available for service '%s'."
            % (operation, service, operation, service))

    def do_GET(self):
        u = urllib.parse.urlsplit(self.path)

        if u.path in ("", "/"):
            return self.send_html(200, page("Home", HOME))

        if u.path == "/ows":
            q = urllib.parse.parse_qs(u.query)
            raw_service = q.get("service", [""])[0]
            operation = q.get("request", [""])[0]
            if not raw_service or not operation:
                return self.send_ows_exception(400, "MissingParameterValue",
                    "Parametri obbligatori: service, request. / "
                    "Required parameters: service, request.")

            roles = caller_roles(self)

            # 1) LIVELLO DI SICUREZZA / SECURITY LAYER
            #    Autorizza sul valore `service` GREZZO / NON RISOLTO. QUESTO È IL BUG.
            #    Authorizes on the RAW / UNRESOLVED `service` value. THIS IS THE BUG.
            if not authorize(raw_service, operation, roles):
                return self.send_ows_exception(403, "AuthorizationFailed",
                    "Operazione '%s' sul servizio '%s' riservata al ruolo admin. / "
                    "Operation '%s' on service '%s' is restricted to the admin role."
                    % (operation, raw_service, operation, raw_service))

            # 2) DISPATCHER
            #    Risolve il servizio (suffisso dopo l'ultimo '/') e lo esegue.
            #    Resolves the service (suffix after the last '/') and runs it.
            service = resolve_service(raw_service)
            return self.run_operation(service, operation, raw_service)

        return self.send_ows_exception(404, "NotFound",
            "Risorsa inesistente. / No such resource.")


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
