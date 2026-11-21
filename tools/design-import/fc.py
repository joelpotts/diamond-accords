"""Persistent figcraft MCP session: runs `figcraft-cli mcp` and speaks stdio JSON-RPC to it.
FC().tool(name, args, png=None) calls an MCP tool; FC().cmd(command, **params) runs a FigCraft command via run_command.
Set FIGCRAFT_CLI to the CLI path (default: figcraft-cli on PATH)."""
import json, os, subprocess, base64
CLI = os.environ.get("FIGCRAFT_CLI", "figcraft-cli")
class FC:
    def __init__(self):
        self.p = subprocess.Popen([CLI, "mcp"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True, bufsize=1)
        self.n = 0
        self._rpc("initialize", {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "driver", "version": "1"}})
        self.p.stdin.write(json.dumps({"jsonrpc": "2.0", "method": "notifications/initialized"}) + "\n"); self.p.stdin.flush()
    def _rpc(self, method, params):
        self.n += 1
        self.p.stdin.write(json.dumps({"jsonrpc": "2.0", "id": self.n, "method": method, "params": params}) + "\n"); self.p.stdin.flush()
        while True:
            d = json.loads(self.p.stdout.readline())
            if d.get("id") == self.n: return d
    def tool(self, name, args, png=None):
        r = self._rpc("tools/call", {"name": name, "arguments": args})
        if "error" in r: raise RuntimeError(f"{name} {args}: {r['error']}")
        res = r["result"]
        out = None
        for c in res.get("content", []):
            if c["type"] == "image":
                open(png or "shot.png", "wb").write(base64.b64decode(c["data"])); out = png
            elif c["type"] == "text":
                if res.get("isError"): raise RuntimeError(f"{name} {json.dumps(args)[:400]}: {c['text'][:800]}")
                try: out = json.loads(c["text"])
                except Exception: out = c["text"]
        return out
    def cmd(self, command, **params):
        return self.tool("run_command", {"command": command, "params": params})
