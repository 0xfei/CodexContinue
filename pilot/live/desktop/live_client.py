import json,queue,threading,time
PERMISSION = "item/permissions/requestApproval"
RESOLVED = "serverRequest/resolved"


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


