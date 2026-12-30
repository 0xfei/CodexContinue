"""One cc-live-4 session. Only the native app can answer pairing via a private pipe."""
import contextlib
import json
import os
from pathlib import Path
import queue
import subprocess
import sys
import threading
import time

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import library
from bridge import Bridge

class Session:
    def __init__(self, bridge, output):
        self.bridge = bridge
        self.output = output
        self.cancelled = threading.Event()
        self.decisions = queue.Queue(maxsize=1)
        self.stage = 'starting'
        self.host = None
        self.last_report = 0.0

    def notify(self, stage, value=""):
        print(json.dumps(dict(stage=stage,value=value)),file=self.output,flush=True)

    def close(self):
        self.cancelled.set()
        if self.host and self.host.poll() is None:
            with contextlib.suppress(ProcessLookupError):
                self.host.terminate()
        with contextlib.suppress(queue.Full):
            self.decisions.put_nowait("cancel")

    def input(self):
        try:
            while True:
                data=os.read(0,32)
                if not data:break
                action=data.strip()
                if action==b"allow" and self.stage=="compare":
                    self.decisions.put_nowait("allow")
                else:break
        finally:
            self.close()

    def event(self, event):
        op=event["Op"]
        if self.cancelled.is_set():return dict(Status="denied")
        if op=="qr" and self.stage=="starting" and event["Value"].startswith("cc-live-4:"):
            self.stage="qr"
            self.notify("qr",event["Value"])
            return dict(Status="ok")
        if op=="compare" and self.stage=="qr":
            self.stage="compare"
            self.notify("compare",event["Value"])
            try:answer=self.decisions.get(timeout=118)
            except queue.Empty:answer="cancel"
            if answer=="allow" and not self.cancelled.is_set():
                self.stage="approved"
                return dict(Status="approved")
        if self.stage not in ("approved","active"):return dict(Status="denied")
        # Only authenticated host events reach this point. Coalesce file chunks.
        if self.stage=="active" and time.monotonic()-self.last_report>=1:
            self.last_report=time.monotonic()
            self.notify("activity")
        result=self.bridge.event(event)
        if self.cancelled.is_set():return dict(Status="offline")
        if op=="read" and self.stage=="approved" and result["Status"] in ("ok","readFailed"):
            self.stage="active"
            self.last_report=time.monotonic()
            self.notify("active",str(self.bridge.end))
        return result

    def run(self, path):
        with subprocess.Popen([path],stdin=subprocess.PIPE,stdout=subprocess.PIPE,
                              stderr=subprocess.DEVNULL,text=True,bufsize=1) as proc:
            self.host=proc
            threading.Thread(target=self.input,daemon=True).start()
            try:
                for line in proc.stdout:
                    reply=self.event(json.loads(line))
                    if self.cancelled.is_set():break
                    print(json.dumps(reply),file=proc.stdin,flush=True)
                if not self.cancelled.is_set():
                    self.notify("ended" if self.stage=="active" else "failed")
            finally:
                self.close()
                try:proc.wait(timeout=3)
                except subprocess.TimeoutExpired:proc.kill()

def main():
    os.umask(0o077)
    # Keep diagnostics off the UI channel. Never log the QR, code or payload.
    output=sys.stdout
    with open(os.devnull,"w") as sink, contextlib.redirect_stdout(sink), library.scratch() as tmp:
        with contextlib.closing(Bridge(tmp)) as bridge:
            Session(bridge,output).run(library.OUT/"device-host")

if __name__=="__main__":main()
