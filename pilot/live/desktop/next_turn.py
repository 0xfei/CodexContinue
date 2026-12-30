"""Mac next-turn queue. The Gate owns authorization and scheduling.
Codex has no conditional enqueue or server-side TTL. Never resume another
writer, start a queue manually or retry an add.
"""
import datetime
import hashlib
import json
from pathlib import Path
import time

import library

ERRORS=(OSError,RuntimeError,ValueError,KeyError,TypeError,AttributeError,IndexError,OverflowError)

def profile(path,cwd,tid,turn):
    """Exact project profiles only. Projectless Documents/Codex is too broad."""
    ctx,_=next(library.events(path,4<<20,contexts=True),({},None))
    if (ctx.get("turn_id")!=turn or ctx.get("cwd")!=str(cwd)
            or ctx.get("approval_policy")!="on-request" or cwd.resolve()!=cwd
            or cwd in (Path("/"),Path.home(),Path.home()/"Documents",Path.home()/"Documents/Codex")):return
    reviewer=ctx.get("approvals_reviewer")
    if reviewer not in ("user","auto_review"):return
    sandbox=ctx.get("sandbox_policy")
    if not isinstance(sandbox,dict):return
    roots=sandbox.get("writable_roots",[])
    writes=[]
    if sandbox.get("type")=="workspace-write":
        expected=dict(type="workspace-write",network_access=False,exclude_tmpdir_env_var=False,exclude_slash_tmp=False)
        writes=[cwd]
        if roots:
            if not isinstance(roots,list) or len(roots)!=1:return
            vis=Path(roots[0])
            base=library.CODEX/"visualizations"
            if (not vis.is_absolute() or vis.name!=tid or vis.resolve()!=vis or
                    vis.parents[3]!=base or len(vis.parts)!=len(base.parts)+4):return
            stamp="/".join(vis.parts[-4:-1])
            if datetime.date.fromisoformat(stamp.replace("/","-")).isoformat().replace("-","/")!=stamp:return
            expected["writable_roots"]=[str(vis)]
            writes.append(vis)
        if sandbox!=expected:return
    elif sandbox!={"type":"read-only"}:return
    entries=[dict(path=dict(type="special",value=dict(kind="root")),access="read")]
    if writes:
        entries.extend(dict(path=dict(type="path",path=str(p)),access="write") for p in writes)
        entries.extend(dict(path=dict(type="special",value=dict(kind=k)),access="write")
                       for k in ("slash_tmp","tmpdir"))
        entries.extend(dict(path=dict(type="path",path=str(p/k)),access="read",missing_path_behavior="skip")
                       for k in (".git",".agents",".codex",".aws") for p in writes)
    expected=dict(type="managed",network="restricted",file_system=dict(type="restricted",entries=entries))
    if ctx.get("permission_profile")!=expected:return
    return (reviewer,sandbox)

def digest(text):
    return hashlib.sha256(text.encode()).digest()

def empty(client,tid):
    listing=client.call("thread/queue/list",threadId=tid,limit=1)
    return listing["data"]==[] and not listing.get("nextCursor")

class NativeQueue:
    def __init__(self,bridge):
        self.bridge=bridge
        self.client=None
        self.ident=None
        self.key=None

    def finish(self,state):
        if self.client:
            c,self.client=self.client,None
            try:c.close()
            except ERRORS:pass
        self.key=None
        ident,self.ident=self.ident,None
        if ident and state=="paused" and self.direct:return self.bridge.not_sent(ident)
        if ident:self.bridge.record(ident,state)
        return state

    def abort(self):
        # A deletion is scoped to the exact returned id AND our operation id.
        if not self.ident:return "unverified"
        try:
            if self.key:
                listing=self.client.call("thread/queue/list",threadId=self.tid)["data"]
                if any(e["id"]==self.key and e["clientUserMessageId"]==self.ident for e in listing):
                    if self.client.call("thread/queue/delete",threadId=self.tid,queuedSubmissionId=self.key)["deleted"]:
                        return self.finish("paused")
        except ERRORS:pass
        return self.finish("unverified")

    def handoff(self,ev,info):
        if self.ident:return self.bridge.record(ev["ID"],"paused")
        self.ident=ev["ID"]
        self.direct=ev.get("Value")=="completed-1"
        self.tid,self.path,cwd,self.turn,phase=info
        attempted=False
        try:
            if phase!="task_complete" or ev.get("QueueAccess") not in (7,15):return self.finish("paused")
            self.client=self.bridge.connect(cwd)
            if not empty(self.client,self.tid):return self.finish("paused")
            self.bridge.lib.refresh(True)
            if not self.bridge.queue_ready(ev,self.bridge.sync()):return self.finish("paused")
            policy=profile(self.path,cwd,self.tid,self.turn)
            if not policy or (policy[0]=="auto_review" and ev["QueueAccess"]!=15):return self.finish("paused")
            last=library.tail(self.path)[0]
            version=library.file_version(self.path)
            self.expiry=min(ev["Expires"],self.bridge.end)
            if (not last or last[0].get("type")!="task_complete" or last[0].get("turn_id")!=self.turn or
                    not version or version!=self.bridge.lib.watched.get(self.path)
                    or library.millis()>=self.expiry):return self.finish("paused")
            self.device=version[:2]
            self.offset=version[2]
            self.text=digest(ev["Text"]) if ev["Text"] else None
            self.image=digest(ev["Photo"]) if ev.get("Photo") else None
            self.next=None
            self.seen=False
            self.deadline=time.monotonic()+20
            attempted=True
            item=self.client.call("thread/queue/add",threadId=self.tid,clientUserMessageId=self.ident,
                                  input=self.bridge.inputs(ev))["queuedSubmission"]
            if item.get("clientUserMessageId")!=self.ident or not item.get("id"):return self.finish("unverified")
            self.key=item["id"]
            return self.bridge.record(self.ident,"queued")
        except ERRORS:
            return self.finish("unverified" if attempted else "paused")

    def matches(self,p):
        if p.get("type")!="message" or p.get("role")!="user":return False
        text=[]
        images=[]
        for part in p["content"]:
            if part["type"]=="input_text":text.append(digest(part["text"]))
            elif part["type"]=="input_image":
                uri=part.get("image_url","")
                if not uri.startswith("data:image/jpeg;base64,"):return False
                images.append(digest(uri.partition(",")[2]))
            else:return False
        return text==([self.text] if self.text else []) and images==([self.image] if self.image else [])

    def observe(self):
        try:
            version=library.file_version(self.path)
            if not version or version[:2]!=self.device or version[2]<self.offset:return self.abort()
            with self.path.open("rb") as source:
                source.seek(self.offset)
                # Read only new complete records. Never match historical text.
                for _ in range(512):
                    line=source.readline(2<<20)
                    if not line:break
                    if not line.endswith(b"\n"):
                        if len(line)>=2<<20:return self.abort()
                        break
                    self.offset=source.tell()
                    obj=json.loads(line)
                    p=obj["payload"]
                    if obj["type"]=="event_msg" and p["type"] in library.BOUNDARIES:
                        turn=p.get("turn_id")
                        if not self.next and p["type"]=="task_started" and turn and turn!=self.turn:
                            self.next=turn
                        elif self.seen and self.next and turn==self.next and p["type"]!="task_started":
                            if self.key and not empty(self.client,self.tid):return self.abort()
                            return self.finish("completed" if p["type"]=="task_complete" else "failed")
                        else:return self.abort()
                    elif obj["type"]=="response_item" and self.next and p.get("type")=="message" and p.get("role")=="user":
                        # A different user message won the race. Withdraw our own
                        # unconsumed entry immediately rather than waiting for TTL.
                        if self.seen or not self.matches(p):return self.abort()
                        self.seen=True
            if not self.seen and (library.millis()>=self.expiry or time.monotonic()>=self.deadline):return self.abort()
            if self.seen:
                if self.key:
                    if not empty(self.client,self.tid):return self.abort()
                    self.key=None
                return self.bridge.record(self.ident,"started")
            return "queued"
        except ERRORS:return self.abort()
