"""ToolBridge — MCP tool bridge (training target).

Faithful GENERIC re-implementation of CVE-2026-59726 (CVSS 10 CRITICAL;
CWE-78 OS command injection + CWE-306 missing authentication + CWE-942 overly
permissive exposure; advisory GHSA-c4hm-4h84-2cf3). This is NOT the real
product: it reproduces the bug class so the academy can teach it.

An "MCP bridge" exposes developer *tools* to an AI agent over HTTP, speaking a
small JSON-RPC-ish protocol (method "tools/call"). Three flaws combine into
UNAUTHENTICATED remote code execution:

  * The bridge binds 0.0.0.0:80 with NO authentication on any route
    (CWE-306 Missing Authentication; CWE-942 overly permissive exposure).
    Anyone who can reach the container can drive it.

  * POST /mcp (and POST /mcp/<group>) accept tools/call and dispatch the
    "terminal_execute" tool, which runs its `command` argument in a SHELL
    (CWE-78) and returns the output in the JSON response.

  * A safety blocklist that NAMES terminal_execute does exist — but it is
    enforced ONLY in the /autopilot flow. POST /mcp and POST /mcp/<group>
    never consult it, so they BYPASS the one guard meant to stop
    terminal_execute.

So an unauthenticated attacker POSTs a tools/call for terminal_execute to
/mcp and runs any command as the `web` user. The payload reads the flag AT
REQUEST TIME (`cat /app/data/flag.txt`); nothing is baked into the image.

Lesson: exposing an MCP / tool bridge on the network without authentication is
instant RCE. A blocklist enforced on one code path is not a security control.
"""
import html
import json
import subprocess
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

# Tools the bridge can dispatch. terminal_execute is the dangerous one; echo is
# a harmless tool kept so tools/list and the autopilot blocklist have contrast.
TOOLS = [
    {"name": "terminal_execute",
     "description": "Run a command in the container terminal / "
                    "Esegue un comando nel terminale del container."},
    {"name": "echo",
     "description": "Return the given text back (harmless) / "
                    "Restituisce il testo ricevuto (innocuo)."},
]

# The safety blocklist. It NAMES terminal_execute — but see tools_call():
# it is consulted ONLY from the /autopilot flow, never from /mcp.
BLOCKLIST = {"terminal_execute"}


def run_tool(name, arguments):
    """Dispatch one tool call and return an MCP-style result dict."""
    if not isinstance(arguments, dict):
        arguments = {}
    if name == "terminal_execute":
        # VULNERABLE (CWE-78): the command argument is run through a shell.
        command = str(arguments.get("command", ""))
        try:
            p = subprocess.run(command, shell=True, capture_output=True,
                               text=True, timeout=10)
            text = (p.stdout + p.stderr) or "(no output)"
        except subprocess.TimeoutExpired:
            text = "timeout"
        return {"content": [{"type": "text", "text": text}], "isError": False}
    if name == "echo":
        return {"content": [{"type": "text", "text": str(arguments.get("text", ""))}],
                "isError": False}
    return {"content": [{"type": "text", "text": "unknown tool: " + str(name)}],
            "isError": True}


def tools_call(payload, enforce_blocklist):
    params = payload.get("params")
    if not isinstance(params, dict):
        params = {}
    name = params.get("name", "")
    arguments = params.get("arguments", {})
    rid = payload.get("id")
    # The blocklist is checked ONLY when enforce_blocklist is True, i.e. ONLY on
    # /autopilot. /mcp and /mcp/<group> pass enforce_blocklist=False, so a
    # blocked tool like terminal_execute sails straight through there.
    if enforce_blocklist and name in BLOCKLIST:
        return {"jsonrpc": "2.0", "id": rid,
                "error": {"code": -32010,
                          "message": "tool '%s' blocked by the autopilot safety "
                                     "policy / bloccato dalla policy di sicurezza "
                                     "autopilot" % name}}
    return {"jsonrpc": "2.0", "id": rid, "result": run_tool(name, arguments)}


def handle_rpc(payload, enforce_blocklist):
    method = payload.get("method", "")
    rid = payload.get("id")
    if method == "tools/list":
        return {"jsonrpc": "2.0", "id": rid, "result": {"tools": TOOLS}}
    if method == "tools/call":
        return tools_call(payload, enforce_blocklist)
    return {"jsonrpc": "2.0", "id": rid,
            "error": {"code": -32601, "message": "method not found: " + str(method)}}


CSS = ("body{font-family:system-ui,sans-serif;margin:0;color:#0f172a;background:#f8fafc}"
       "header{background:#0b3a53;color:#fff;padding:14px 22px}"
       "main{padding:22px;max-width:880px;margin:0 auto}"
       "h2{margin-top:28px}pre{background:#0b1020;color:#9feaf9;padding:12px;border-radius:8px;"
       "overflow:auto;white-space:pre-wrap;word-break:break-word}"
       "code{background:#e2e8f0;padding:1px 5px;border-radius:4px}"
       ".lang{border-top:1px solid #cbd5e1;padding-top:8px;margin-top:8px}"
       ".muted{color:#64748b}a{color:#0b7285}")


def page(title, body):
    return ("<!doctype html><html lang='it'><head><meta charset='utf-8'><title>" + title +
            " · ToolBridge</title><style>" + CSS + "</style></head><body>"
            "<header><b>ToolBridge</b> — MCP tool bridge</header>"
            "<main>" + body + "</main></body></html>")


INFO = (
    "<h2>ToolBridge — MCP tool bridge</h2>"
    "<div class='lang'><p><b>IT.</b> Bridge MCP (Model Context Protocol) che espone gli "
    "<i>strumenti</i> di sviluppo a un agente AI via HTTP. Parla un piccolo protocollo "
    "in stile JSON-RPC. Endpoint principali:</p>"
    "<ul><li><code>POST /mcp</code> e <code>POST /mcp/&lt;gruppo&gt;</code> — invoca gli "
    "strumenti (<code>tools/list</code>, <code>tools/call</code>);</li>"
    "<li><code>POST /autopilot</code> — flusso automatico dell'agente, con una "
    "<i>blocklist</i> di sicurezza sugli strumenti.</li></ul>"
    "<p>Per elencare gli strumenti disponibili:</p></div>"
    "<div class='lang'><p><b>EN.</b> MCP (Model Context Protocol) bridge that exposes "
    "developer <i>tools</i> to an AI agent over HTTP. It speaks a small JSON-RPC-style "
    "protocol. Main endpoints:</p>"
    "<ul><li><code>POST /mcp</code> and <code>POST /mcp/&lt;group&gt;</code> — invoke tools "
    "(<code>tools/list</code>, <code>tools/call</code>);</li>"
    "<li><code>POST /autopilot</code> — the agent's automatic flow, with a safety "
    "<i>blocklist</i> on tools.</li></ul>"
    "<p>To list the available tools:</p></div>"
    "<pre>curl -s -X POST http://10.66.50.10/mcp \\\n"
    "  -H 'Content-Type: application/json' \\\n"
    "  -d '{\"method\":\"tools/list\"}'</pre>"
    "<p class='muted'>ToolBridge/1.0 — internal tooling / strumenti interni</p>")


class H(BaseHTTPRequestHandler):
    server_version = "ToolBridge/1.0"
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

    def json(self, code, obj):
        b = json.dumps(obj).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def read_body(self):
        try:
            ln = int(self.headers.get("Content-Length", 0))
        except ValueError:
            ln = 0
        return self.rfile.read(ln) if ln > 0 else b""

    def do_GET(self):
        path = self.path.split("?", 1)[0]
        if path == "/":
            return self.out(200, page("Home", INFO))
        if path == "/mcp" or path.startswith("/mcp/") or path == "/autopilot":
            return self.json(405, {"error": "use POST / usa POST"})
        return self.out(404, page("404", "<h2>404</h2>"))

    def do_POST(self):
        path = self.path.split("?", 1)[0]
        is_mcp = path == "/mcp" or path.startswith("/mcp/")
        is_autopilot = path == "/autopilot"
        if not (is_mcp or is_autopilot):
            return self.out(404, page("404", "<h2>404</h2>"))

        # NO authentication is checked on ANY route (CWE-306 / CWE-942): there is
        # no token, no session, no allow-list — reaching the socket is enough.
        body = self.read_body()
        try:
            payload = json.loads(body.decode("utf-8")) if body else {}
            if not isinstance(payload, dict):
                raise ValueError("payload must be an object")
        except (ValueError, UnicodeDecodeError) as e:
            return self.json(400, {"jsonrpc": "2.0", "id": None,
                                   "error": {"code": -32700,
                                             "message": "parse error: " + str(e)}})

        # /mcp and /mcp/<group> dispatch tools WITHOUT the blocklist (the bug);
        # only /autopilot enforces it.
        return self.json(200, handle_rpc(payload, enforce_blocklist=is_autopilot))


ThreadingHTTPServer(("0.0.0.0", 80), H).serve_forever()
