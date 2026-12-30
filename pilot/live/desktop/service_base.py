"""One cc-live-4 session. Only the native app can answer pairing via a private pipe."""
import contextlib
import hashlib
import re
import json
import os
from pathlib import Path
import queue
import sqlite3
import subprocess
import sys
import threading
import time

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import library
from bridge import Bridge
import next_turn
import questions

UUID=re.compile(r"[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}")

def desktop_profile(path,cwd,turn):
    # Only known Codex profiles. No unbounded writes, additional writable roots,
    # network access, or nonstandard approval policies.
    ctx,_=next(library.events(path,2<<20,contexts=True),({},None))
    reviewer=ctx.get("approvals_reviewer")
    if (ctx.get("turn_id")!=turn or ctx.get("cwd")!=str(cwd)
            or ctx.get("approval_policy")!="on-request" or reviewer not in ("user","auto_review")):return
    entries=[dict(path=dict(type="special",value=dict(kind="root")),access="read")]
    sandbox=ctx.get("sandbox_policy")
    if sandbox==dict(type="workspace-write",network_access=False,
                     exclude_tmpdir_env_var=False,exclude_slash_tmp=False):
        entries.append(dict(path=dict(type="path",path=str(cwd)),access="write"))
        entries.extend(dict(path=dict(type="special",value=dict(kind=k)),access="write")
                       for k in ("slash_tmp","tmpdir"))
        entries.extend(dict(path=dict(type="path",path=str(cwd/k)),access="read",missing_path_behavior="skip")
                       for k in (".git",".agents",".codex",".aws"))
    elif sandbox!={"type":"read-only"}:return
    profile=dict(type="managed",network="restricted",file_system=dict(type="restricted",entries=entries))
    # turn/start may repeat the same read-only .codex entry.
    if sandbox["type"]=="workspace-write" and ctx.get("permission_profile")!=profile:
        entries.append(entries[-2])
    if ctx.get("permission_profile")==profile:
        return dict(Sandbox=sandbox["type"],Reviewer=reviewer)

class DesktopBridge(Bridge):
    """Keep physical identifiers on the authenticated host's private pipe."""
    def __init__(self,*args,**kwargs):
        super().__init__(*args,**kwargs)
        self.native=next_turn.NativeQueue(self)
        self.questions=questions.Questions(self)

    def close(self):
        try:self.native.abort()
        finally:super().close()

    def queue_busy(self,client,tid):
        return self.native.ident is not None or not next_turn.empty(client,tid)

    def queue_handoff(self,ev,info):
        return self.native.handoff(ev,info)

    def live_targets(self, view, *, force=False):
        if self.client or self.waiting or self.lib.partial or view["Phase"]!="feed":return []

        targets=[]
        cached={} if force else getattr(self,"_profiles",{})
        self._profiles={}
        for ref,info in list(self.lib.live_targets.items())[:8]:
            tid,path,cwd,turn,_=info
            if not isinstance(turn,str) or len(turn)!=36 or ref in self.blocked:continue
            try:
                version=library.file_version(path)
                if not version or version!=self.lib.watched.get(path):continue
                key=(path,version,cwd,turn)
                allowed=cached[key] if key in cached else desktop_profile(path,cwd,turn)
                self._profiles[key]=allowed
                if not allowed:continue
            except (OSError,ValueError,RecursionError):
                continue
            targets.append(dict(Revision=ref,Thread=tid,Turn=turn,Path=str(path),Cwd=str(cwd),**allowed))
        return targets

    def queue_candidates(self,view):
        # The lab Gate asks for local opaque identities, never phone-supplied paths.
        # A completed result is eligible only for its own terminal event.
        if self.lib.partial or self.lib.index_failed:return []
        rows=list(view["Rows"])
        if view.get("Current"):rows.append(view["Current"])
        candidates=[]
        for row in rows:
            ref=row["revision"]
            if ref in self.blocked or row.get("Blocked"):continue
            done=not row.get("Job")
            if done:
                item=self.lib.items.get(ref)
                if not item or not row.get("CanEdit") or item[1]!=item[0][3]:continue
                info=item[0]
            else:info=self.lib.live_targets.get(ref)
            if not info:continue
            tid,path,cwd,turn,phase=info
            if phase!=("task_complete" if done else "task_started"):continue
            try:
                if not UUID.fullmatch(tid) or not UUID.fullmatch(turn):continue
                version=library.file_version(path)
                if not version or version!=self.lib.watched.get(path):continue
                directory=cwd.stat()
                identity=[tid,turn,str(path),*version[:2],str(cwd),directory.st_dev,directory.st_ino]
                identity.append(next_turn.profile(path,cwd,tid,turn))
                digest=hashlib.sha256(json.dumps(identity,sort_keys=True).encode()).hexdigest()
                candidates.append(dict(Identity=digest,Revision=ref,Done=done))
            except next_turn.ERRORS:continue
        return candidates

    def queue_ready(self,ev,v):
        return (not self.client and v["Phase"]=="feed" and
                (ev["Kind"]=="text" or ev.get("Value")=="completed-1" and ev["Kind"]=="continue") and
                self.queue_candidates(v).count(dict(Identity=ev["QueueKey"],
                    Revision=ev["Revision"],Done=True))==1)

    def _event(self, ev):
        op=ev["Op"]
        if op in ("queueAbort","receipt") and self.native.ident and ev.get("ID")==self.native.ident:
            return dict(Status=self.native.abort() if op=="queueAbort" else self.native.observe())
        if op in ("submit","reserveAnswer") and ev.get("Kind")=="answer":
            try:return self.questions.answer(ev)
            except questions.ERRORS:return dict(Status="unverified")
        if op=="answerReceipt" and ev.get("Value") in ("accepted","notSent"):
            changed=self.db.execute("UPDATE claims SET state=? WHERE id=? AND revision LIKE 'question:%' AND state='unverified'",
                                    (ev["Value"],ev["ID"]))
            return dict(Status=ev["Value"] if changed.rowcount==1 else "unverified")
        if op=="reserveSteer":
            if library.millis()>=min(self.end,ev["Expires"]):return dict(Status="expired")
            self.lib.refresh(True)
            if ev.get("Selected") not in self.live_targets(self.sync(),force=True):
                return dict(Status="expired")
            try:
                self.db.execute("INSERT INTO claims VALUES(?,?,'unverified')",
                                (ev["ID"],"desktop:"+ev["ActionRef"]))
            except sqlite3.IntegrityError:return dict(Status="expired")
            return dict(Status="reserved")
        if op=="steerReceipt" and ev["Value"] in ("accepted","failed"):
            changed=self.db.execute("UPDATE claims SET state=? WHERE id=? AND revision=? AND state='unverified'",
                                    (ev["Value"],ev["ID"],"desktop:"+ev["ActionRef"]))
            return dict(Status=ev["Value"] if changed.rowcount==1 else "unverified")
        if op=="read" and ev.get("QueueScan") and not ev.get("Value"):
            self.lib.refresh(True)
        result=super()._event(ev)
        if op=="read" and ev.get("QueueScan") and result["Status"]=="ok":
            result["Candidates"]=self.queue_candidates(result["View"])
        if op=="read" and ev.get("Value")=="input-1" and result["Status"]=="ok":
            result["Live"]=self.live_targets(result["View"])
        if op=="read" and ev.get("QuestionScan") and result["Status"]=="ok":
            result["QuestionRows"]=self.questions.project(result["View"],result.get("Live",[]),ev.get("QueueAccess",0))
        return result

class Session:
    def __init__(self, bridge, output):
        self.bridge = bridge
        self.output = output
        self.cancelled = threading.Event()
        self.control = None
        self.decisions = queue.Queue(maxsize=1)
        self.stage = 'starting'
        self.host = None
        self.last_report = 0.0
        self.mode = os.environ.get("CT_LIVE_MODE", "temporary")
        if self.mode not in ("temporary", "remember", "resume"):
            raise ValueError("invalid mode")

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
                data=b""
                while len(data)<32:
                    ch=os.read(0,1)
                    if not ch:return
                    if ch==b"\n":break
                    data+=ch
                else:break
                action=data.strip()
                if action==b"allow" and self.stage=="compare":
                    self.decisions.put_nowait("allow")
                elif action==b"allow-native" and self.stage=="compare" and self.mode=="remember":
                    self.decisions.put_nowait("allow-native")
                elif (self.control is not None and self.stage in ("active","restored") and
                      action.startswith(b"access ") and action[7:].isdigit() and len(action)<=9):
                    os.write(self.control,action[7:]+b"\n")
                else:break
        finally:
            self.close()

    def event(self, event):
        op=event["Op"]
        if self.cancelled.is_set():return dict(Status="denied")
        if op=="access" and self.mode!="temporary" and self.stage in ("active","restored"):
            self.notify("access",event["Value"])
            return dict(Status="ok")
        if op=="restored" and self.mode=="resume" and self.stage=="starting":
            self.stage="restored"
            self.notify("restored",event["Value"])
            return dict(Status="ok")
        if op=="lease" and self.mode!="temporary" and self.stage in ("approved","restored","active"):
            expires=event["Expires"]
            if not 0 < expires-int(time.time()*1000) <= 1801000:
                return dict(Status="denied")
            self.bridge.end=expires
            self.stage="active"
            self.last_report=time.monotonic()
            self.notify("remembered",event["Value"])
            return dict(Status="ok")
        if op=="qr" and self.mode!="resume" and self.stage=="starting" and event["Value"].startswith("cc-live-4:"):
            self.stage="qr"
            self.notify("qr",event["Value"])
            return dict(Status="ok")
        if op=="compare" and self.stage=="qr":
            self.stage="compare"
            self.notify("compare",event["Value"])
            try:answer=self.decisions.get(timeout=118)
            except queue.Empty:answer="cancel"
            if answer=="allow-native" and self.mode=="remember" and not self.cancelled.is_set():
                self.stage="approved"
                return dict(Status="approvedNative")
            if answer=="allow" and not self.cancelled.is_set():
                self.stage="approved"
                return dict(Status="approved")
        if self.stage!="active" and not (self.mode=="temporary" and self.stage=="approved"):return dict(Status="denied")
        # Only authenticated host events reach this point. Coalesce file chunks.
        if self.stage=="active" and not event.get("Background") and time.monotonic()-self.last_report>=1:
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
        args=[path] if self.mode=="temporary" else [path,"--"+self.mode]
        with contextlib.ExitStack() as stack:
            fds=()
            env=os.environ.copy()
            env.pop("CT_ACCESS_FD",None)
            if self.mode!="temporary":
                reader,self.control=os.pipe()
                stack.callback(os.close,self.control)
                stack.callback(os.close,reader)
                env["CT_ACCESS_FD"]=str(reader)
                fds=(reader,)
            proc=stack.enter_context(subprocess.Popen(args,stdin=subprocess.PIPE,stdout=subprocess.PIPE,
                              env=env,pass_fds=fds,
                              stderr=subprocess.DEVNULL,text=True,bufsize=1))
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
        with contextlib.closing(DesktopBridge(tmp)) as bridge:
            Session(bridge,output).run(library.OUT/"device-host")

if __name__=="__main__":main()
