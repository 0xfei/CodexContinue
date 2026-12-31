"""Mac development build only. One observed handoff to the existing owner.

The localtest Gate owns authorization, signatures, cancellation and scheduling.
Codex has no conditional enqueue or server-side TTL. Do not enable in public
builds. Never resume another writer, start a queue manually or retry an add.
"""
import datetime
import hashlib
import os
import json
from pathlib import Path
import time

import library

ERRORS=(OSError,RuntimeError,ValueError,KeyError,TypeError,AttributeError,IndexError,OverflowError)

# One instance per DesktopBridge. Keep only the location, fingerprints and
# validated policy projection, never prompt/image data or a device grant.
class Profiles:
    def __init__(self):
        self.entries={}
        self.scanned=0
        self.parses=0

    def _find(self,fd,start,end):
        # Walk JSONL line starts backwards in small blocks. A multi-MiB image
        # record never becomes a Python string or a JSON object here.
        limit=end
        while end>start:
            pos=max(start,end-(512<<10))
            chunk=os.pread(fd,end-pos,pos)
            self.scanned+=len(chunk)
            if len(chunk)!=end-pos:raise OSError("short read")
            stop=len(chunk)
            while stop:
                sep=chunk.rfind(b"\n",0,stop)
                if sep<0 and pos!=start:break
                offset=pos+sep+1
                if offset<limit:
                    length=limit-offset
                    head=chunk[sep+1:sep+1+min(length,256)]
                    if len(head)<min(length,256):head=os.pread(fd,min(length,256),offset)
                    if b'"turn_context"' in head or b'"task_started"' in head:
                        # A newer, invalid policy must not expose an older one.
                        if length>300000:
                            raise ValueError("oversize policy")
                        else:
                            line=os.pread(fd,length,offset)
                            obj=json.loads(line)
                            payload=obj.get("payload")
                            if obj.get("type")=="turn_context":
                                return offset,length,hashlib.sha256(line).digest(),payload
                            if obj.get("type")=="event_msg" and payload.get("type")=="task_started":
                                return None
                limit=offset
                if sep<0:break
                stop=sep
            end=pos
        return False  # ordinary append without a new context or task

    def get(self,path,cwd,tid,turn,*,verify=False):
        path=Path(path)
        if not tid or tid not in path.name or not turn:return None
        version=library.file_version(path)
        if not version:return None
        key=(path,cwd,tid,turn)
        old=self.entries.get(path)
        if old and (old[0]!=key or old[1][:2]!=version[:2]):old=None
        if old and old[1]==version and not verify:return old[4]
        try:
            if cwd.resolve()!=cwd:return None
            with open(path,"rb",opener=lambda name,flags:os.open(name,flags|os.O_NOFOLLOW)) as f:
                fd=f.fileno()
                stat=os.fstat(fd)
                if (stat.st_dev,stat.st_ino,stat.st_size)!=version[:3]:return None
                size=version[2]
                if not size or os.pread(fd,1,size-1)!=b"\n":return None
                start=0
                if old and (old[1]==version or old[1][2]<size):
                    _,prior,anchor,edge,_=old
                    previous=prior[2]
                    if ((not anchor or hashlib.sha256(os.pread(fd,anchor[1],anchor[0])).digest()==anchor[2])
                            and hashlib.sha256(os.pread(fd,min(512,previous),max(0,previous-512))).digest()==edge):
                        start=previous
                found=self._find(fd,start,size)
                if found is False and start:
                    anchor,result=old[2],old[4]
                elif found:
                    offset,length,digest,ctx=found
                    anchor=(offset,length,digest)
                    self.parses+=1
                    result=None
                    if (isinstance(ctx,dict) and ctx.get("turn_id")==turn and
                            ctx.get("thread_id",tid)==tid and ctx.get("cwd")==str(cwd)):
                        result=(_native(ctx,cwd,tid,turn),_live(ctx,cwd,turn))
                else:
                    anchor=result=None
                edge=hashlib.sha256(os.pread(fd,min(512,size),max(0,size-512))).digest()
                if verify and result and result[0]:
                    # A writable directory may have become a symlink without
                    # touching the rollout. Don't reuse path validation then.
                    for name in result[0][1].get("writable_roots",[]):
                        if Path(name).resolve()!=Path(name):return None
                if library.file_version(path)!=version:return None
                if len(self.entries)>=64 and path not in self.entries:self.entries.pop(next(iter(self.entries)))
                self.entries[path]=(key,version,anchor,edge,result)
                return result
        except ERRORS+(RecursionError,):
            self.entries.pop(path,None)
            return None

def profile(path,cwd,tid,turn):
    result=Profiles().get(path,cwd,tid,turn)
    return result[0] if result else None

def _live(ctx,cwd,turn):
    # Only known Codex profiles. No unbounded writes, additional writable roots,
    # network access, or nonstandard approval policies.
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

def _native(ctx,cwd,tid,turn):
    """Exact project profiles only. Projectless Documents/Codex is too broad."""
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
        self.reason=""

    def finish(self,state):
        if state=="completed" and getattr(self,"seen",False) and getattr(self,"next",None):
            self.bridge.completed[self.ident]=(self.tid,self.next)

        if self.client:
            c,self.client=self.client,None
            try:c.close()
            except ERRORS:pass
        self.key=None
        ident,self.ident=self.ident,None
        if ident and state=="paused" and self.direct:return self.bridge.not_sent(ident)
        if ident:self.bridge.record(ident,state)
        return state

    def abort(self,reason=""):
        if reason:self.reason=reason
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
        if self.ident:
            self.bridge.reason="queueBusy"
            return self.bridge.record(ev["ID"],"paused")
        self.reason=""
        self.ident=ev["ID"]
        self.direct=ev.get("Value")=="completed-1"
        self.tid,self.path,cwd,self.turn,phase=info
        attempted=False
        try:
            if phase!="task_complete":
                self.bridge.reason="targetChanged"
                return self.finish("paused")
            if ev.get("QueueAccess") not in (7,15):
                self.bridge.reason="accessRequired"
                return self.finish("paused")
            self.client=self.bridge.connect(cwd)
            if not empty(self.client,self.tid):
                self.bridge.reason="queueBusy"
                return self.finish("paused")
            self.bridge.lib.refresh(True)
            if not self.bridge.queue_ready(ev,self.bridge.sync()):
                self.bridge.reason="readFailed" if self.bridge.lib.index_failed or self.bridge.lib.partial else "targetChanged"
                return self.finish("paused")
            policy=self.bridge.policy(self.path,cwd,self.tid,self.turn,verify=True)
            if not policy:
                self.bridge.reason="profileUnavailable"
                return self.finish("paused")
            if policy[0]=="auto_review" and ev["QueueAccess"]!=15:
                self.bridge.reason="accessRequired"
                return self.finish("paused")
            last=library.tail(self.path)[0]
            version=library.file_version(self.path)
            self.expiry=min(ev["Expires"],self.bridge.end)
            if (not last or last[0].get("type")!="task_complete" or last[0].get("turn_id")!=self.turn or
                    not version or version!=self.bridge.lib.watched.get(self.path)
                    or library.millis()>=self.expiry):
                self.bridge.reason="expired" if library.millis()>=self.expiry else "targetChanged"
                return self.finish("paused")
            self.device=version[:2]
            self.offset=version[2]
            self.text=digest(ev["Text"]) if ev["Text"] else None
            self.images=[digest(v) for v in ([ev["Photo"]] if ev.get("Photo") else ev.get("Photos") or [])]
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
        return text==([self.text] if self.text else []) and images==self.images

    def observe(self):
        try:
            version=library.file_version(self.path)
            if not version or version[:2]!=self.device or version[2]<self.offset:return self.abort("targetChanged")
            with self.path.open("rb") as source:
                source.seek(self.offset)
                # Read only new complete records. Never match historical text.
                for _ in range(512):
                    line=source.readline(2<<20)
                    if not line:break
                    if not line.endswith(b"\n"):
                        if len(line)>=2<<20:return self.abort("readFailed")
                        break
                    self.offset=source.tell()
                    obj=json.loads(line)
                    p=obj["payload"]
                    if obj["type"]=="event_msg" and p["type"] in library.BOUNDARIES:
                        turn=p.get("turn_id")
                        if not self.next and p["type"]=="task_started" and turn and turn!=self.turn:
                            self.next=turn
                        elif self.seen and self.next and turn==self.next and p["type"]!="task_started":
                            if self.key and not empty(self.client,self.tid):return self.abort("queueBusy")
                            return self.finish("completed" if p["type"]=="task_complete" else "failed")
                        else:return self.abort("targetChanged")
                    elif obj["type"]=="response_item" and self.next and p.get("type")=="message" and p.get("role")=="user":
                        # A different user message won the race. Withdraw our own
                        # unconsumed entry immediately rather than waiting for TTL.
                        if self.seen or not self.matches(p):return self.abort("targetChanged")
                        self.seen=True
            if not self.seen and (library.millis()>=self.expiry or time.monotonic()>=self.deadline):return self.abort("expired")
            if self.seen:
                if self.key:
                    if not empty(self.client,self.tid):return self.abort()
                    self.key=None
                return self.bridge.record(self.ident,"started")
            return "queued"
        except ERRORS:return self.abort()
