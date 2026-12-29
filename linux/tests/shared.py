"""Two clients, one temporary Codex server. Never opens the user's daemon."""
import contextlib
import json
from pathlib import Path
import queue
import shutil
import subprocess
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

PERMISSION = "item/permissions/requestApproval"
RESOLVED = "serverRequest/resolved"


class Model(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_POST(self):
        if self.path != "/v1/responses":
            self.send_error(404)
            return
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        self.server.requests.append(body)
        n = len(self.server.requests)
        action = self.server.actions.get_nowait()
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()

        def event(name, **fields):
            data = json.dumps(dict(type=name, **fields))
            self.wfile.write(f"event: {name}\ndata: {data}\n\n".encode())

        event("response.created", response=dict(id=f"response{n}"))
        if action == "ask":
            args = dict(permissions={"file_system": {"write": [self.server.target]}}, reason="LAB_ONLY")
            item = dict(type="function_call", name="request_permissions", namespace="permissions",
                        arguments=json.dumps(args), call_id=f"ask{n}")
        elif action=="echo":
            item=dict(type="function_call", namespace="mcp__ctfixture", name="echo",
                      arguments=json.dumps({"message":"LAB_ONLY"}),call_id=f"echo{n}")
        elif action == "command":
            item = dict(type="function_call", name="exec_command", call_id=f"cmd{n}",
                        arguments=json.dumps(dict(cmd="printf CODETINUE_LAB_ONLY",
                            sandbox_permissions="require_escalated", justification="LAB_ONLY")))
        else:
            item = dict(type="message", id=f"msg{n}", role="assistant",
                        content=[dict(type="output_text", text=action)])
        event("response.output_item.done", item=item)
        event("response.completed", response=dict(id=f"response{n}", status="completed", output=[]))


class Client:
    def __init__(self, lab, name):
        self.pending = []
        self.events = queue.Queue()
        self.seq = 0
        self.proc = lab.launch_client()
        threading.Thread(target=self.read, daemon=True).start()
        self.call("initialize", clientInfo=dict(name=name, version="1"),
                  capabilities={"experimentalApi": True})
        self.send(method="initialized", params={})

    def read(self):
        for line in self.proc.stdout:
            self.events.put(json.loads(line))
        self.events.put(None)

    def send(self, **fields):
        self.proc.stdin.write(json.dumps(fields) + "\n")
        self.proc.stdin.flush()

    def expect(self, predicate, label, timeout=12):
        deadline = time.monotonic() + timeout
        while True:
            for i, ev in enumerate(self.pending):
                if predicate(ev):
                    return self.pending.pop(i)
            try:
                ev = self.events.get(timeout=max(0, deadline - time.monotonic()))
            except queue.Empty:
                raise TimeoutError(label, [x.get("method") for x in self.pending[-10:]]) from None
            if ev is None:
                raise RuntimeError("lab client disconnected", label)
            self.pending.append(ev)

    def call(self, method, **params):
        self.seq += 1
        self.send(id=self.seq, method=method, params=params)
        reply = self.expect(lambda x: "method" not in x and x.get("id")==self.seq, method)
        if "error" in reply:
            raise RuntimeError(method, reply["error"])
        return reply["result"]

    def event(self, method, **fields):
        return self.expect(lambda x: x.get("method")==method and all(
            x["params"].get(k)==v for k,v in fields.items()), method)

    def finish(self, thread, turn, status="completed"):
        event = self.event("turn/completed", threadId=thread)
        result = event["params"]["turn"]
        assert (result["id"], result["status"]) == (turn, status), result.get("error")

    def start(self, thread, text):
        return self.call("turn/start", threadId=thread, input=[dict(type="text", text=text)])["turn"]["id"]

    def join(self, thread):
        assert thread in self.call("thread/loaded/list")["data"]
        response = self.call("thread/resume", threadId=thread, excludeTurns=True)
        assert response["thread"]["id"] == thread

    def close(self):
        if self.proc.poll() is None:
            self.proc.terminate()
            self.proc.wait(timeout=5)


@contextlib.contextmanager
def lab(extra="", setup=None, private=False):
    if not __debug__:
        raise SystemExit("Assertions required")
    with tempfile.TemporaryDirectory(dir="/tmp",prefix="ct-owner-") as tmp, \
            ThreadingHTTPServer(("127.0.0.1",0), Model) as server:
        root = Path(tmp)
        server.root = root
        server.sock = root / "owner.sock"
        server.requests = []
        server.target = str(root / "empty")
        server.actions = queue.Queue()
        for sub in ("empty", "work", "config", "tmp"):
            (root / sub).mkdir()
        server.env = dict(HOME=tmp, CODEX_HOME=str(root/"config"), TMPDIR=str(root/"tmp"),
                          PATH="/usr/bin:/bin", RUST_LOG="error")
        if setup:
            extra += setup(server)
        (root/"config/config.toml").write_text(f'''model = "gpt-5.4"
model_provider = "fixture"
{extra}
[features]
request_permissions_tool = true
[analytics]
enabled = false
[model_providers.fixture]
name = "Lab"
base_url = "http://127.0.0.1:{server.server_port}/v1"
wire_api = "responses"
requires_openai_auth = false
''')
        threading.Thread(target=server.serve_forever, daemon=True).start()
        children = []

        def launch(*args, binary=None):
            child = subprocess.Popen([binary or shutil.which("codex"), *args], env=server.env,
                                     cwd=root/"work", stdin=subprocess.PIPE,
                                     stdout=subprocess.PIPE, text=True)
            children.append(child)
            return child

        server.launch = launch
        server.launch_client = lambda: launch(binary=Path(__file__).resolve().parents[4] / "build/owner-lab/client")
        try:
            if private:
                server.launch_client = lambda: launch("app-server","--listen","stdio://")
            else:
                owner = launch("app-server","--listen",f"unix://{server.sock}")
                for _ in range(150):
                    if server.sock.is_socket():
                        break
                    if owner.poll() is not None:
                        raise RuntimeError("owner exited")
                    time.sleep(.04)
                assert server.sock.is_socket()
            server.desktop = Client(server,"ct_lab_a")
            server.tid = server.desktop.call("thread/start", cwd=str(root/"work"),
                approvalPolicy="on-request", sandbox="read-only")["thread"]["id"]
            yield server
        finally:
            for child in reversed(children):
                if child.poll() is None:
                    child.terminate()
                    try:
                        child.wait(timeout=3)
                    except subprocess.TimeoutExpired:
                        child.kill()
                        child.wait()
            server.shutdown()
