"""Queue-enabled Mac service for the native and isolated Gate. No user data or extra service."""
import contextlib
import os
import sys
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parent))
import library
import next_turn
import service_base as base
from multiplex import MultiplexBridge

class FencedClient:
    """Revalidate both destinations after resume or queue inspection, right before write."""
    def __init__(self,client,bridge):
        self.client=client
        self.bridge=bridge

    def __getattr__(self,name):
        return getattr(self.client,name)

    def call(self,method,**params):
        if method in ("thread/queue/add","turn/start") and self.bridge.guard:
            self.bridge.before_send(self.client,method,params)
        return self.client.call(method,**params)

    def start(self,tid,text):
        if self.bridge.guard:
            self.bridge.before_send(self.client,"turn/start",dict(threadId=tid))
        return self.client.start(tid,text)

class DesktopBridge(base.DesktopBridge):
    def __init__(self,*args,**kwargs):
        super().__init__(*args,**kwargs)
        self.guard=None
        self.sent=False
        connect=self.connect
        self.connect=lambda cwd:FencedClient(connect(cwd),self)

    def before_send(self,client,method,params):
        ev=self.guard
        def reject(code):
            self.reason=code
            raise RuntimeError(code)
        if self.sent or not ev:reject("targetChanged")
        self.sent=True
        tid=params["threadId"]
        item=self.lib.items.get(ev["Revision"])
        if not item or item[0][0]!=tid:reject("targetChanged")
        _,path,cwd,turn,phase=item[0]
        if phase!="task_complete" or item[1]!=turn:reject("targetChanged")
        old=library.file_version(path)
        if not old or old!=self.lib.watched.get(path):reject("targetChanged")
        if method=="thread/queue/add":
            if params["clientUserMessageId"]!=ev["ID"] or params["input"]!=self.inputs(ev):
                reject("targetChanged")
            profile=self.policy(path,cwd,tid,turn,verify=True)
            if not profile:reject("profileUnavailable")
            if ev.get("QueueAccess") not in (7,15) or (
                    profile[0]=="auto_review" and ev["QueueAccess"]!=15):
                reject("accessRequired")
        else:
            # A direct resume must still own the same idle thread.
            current=client.call("thread/read",threadId=tid,includeTurns=False)["thread"]
            if (current["id"]!=tid or current["status"]["type"]!="idle"
                    or Path(current["path"]).resolve()!=path or Path(current["cwd"]).resolve()!=cwd):
                reject("queueBusy")
        if not next_turn.empty(client,tid):reject("queueBusy")
        self.lib.refresh(True)
        if self.lib.index_failed or self.lib.partial or self.lib.items.get(ev["Revision"])!=item:
            reject("readFailed")
        latest=library.tail(path)[0]
        if library.millis()>=min(self.end,ev["Expires"]):reject("expired")
        if (not latest or latest[0].get("type")!="task_complete" or latest[0].get("turn_id")!=turn
                or library.file_version(path)!=old):
            reject("targetChanged")
        # The final check is local. Codex has no atomic expectedTurnId for queue/add.
        self.passed=True

    def _event(self,ev):
        if ev["Op"]!="submit" or not ev.get("QueueKey"):return super()._event(ev)
        self.guard=ev
        self.sent=self.passed=False
        try:
            result=super()._event(ev)
            if self.sent and not self.passed:
                # A guard stopped the only attempted write before IPC.
                if ev.get("Value")=="completed-1":return dict(Status=self.not_sent(ev["ID"]),Body=self.reason)
                return dict(Status=self.record(ev["ID"],"paused"),Body=self.reason)
            return result
        finally:
            self.guard=None

class Session(base.Session):
    def event(self,event):
        if event["Op"]=="restored" and event.get("Expires"):
            self.bridge.end=event["Expires"]
        if (self.mode=="resume" and self.stage=="restored" and event.get("Background")
                and event["Op"] in ("read","receipt","submit","queueAbort") and not self.cancelled.is_set()):
            return self.bridge.event(event)
        return super().event(event)

def main():
    os.umask(0o077)
    output=sys.stdout
    with open(os.devnull,"w") as sink, contextlib.redirect_stdout(sink), library.scratch() as tmp:
        with contextlib.closing(MultiplexBridge(tmp,DesktopBridge)) as bridge:
            Session(bridge,output).run(library.OUT/"device-host")
