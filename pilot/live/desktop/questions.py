"""Current-turn Codex async questions. Never use the approval or next-turn paths."""
import hashlib
import json
import re
import sqlite3
import unicodedata
import library

OPEN = "<send_user_message_question_reply>"
CLOSE = "</send_user_message_question_reply>"
TOOL = "request_user_input_async"
ERRORS = (OSError, RuntimeError, AttributeError, TypeError, ValueError, KeyError,
          IndexError, TimeoutError, OverflowError, RecursionError, sqlite3.Error)


def plain(value, limit=4096):
    return (isinstance(value, str) and value.strip() and len(value.encode()) <= limit
            and not any(c!="\n" and unicodedata.category(c) in ("Cc","Cf","Co") for c in value)
            and OPEN not in value and CLOSE not in value)


def visible(value):
    # Omit the entire question if redaction would change a title or a choice.
    return plain(value) and library.scrub(value)==value


def compact(value):
    return json.dumps(value, ensure_ascii=False, separators=(",",":"))


def answered(item):
    for part in item["content"]:
        if part.get("type")!="text":continue
        text=part["text"].strip()
        if not text.startswith(OPEN):continue
        body,sep,_=text[len(OPEN):].partition(CLOSE)
        if not sep:raise ValueError("incomplete answer")
        for record in json.loads(body):
            tool,ident,index=json.loads(record["questionItemId"])
            if tool==TOOL:yield ident,index


def pending(info):
    tid,path,_,turn,phase=info
    if phase!="task_started" or not turn:return []
    result=[]
    seen=set()
    for ev,stamp in library.events(path,4<<20):
        kind=ev.get("type")
        if kind in library.BOUNDARIES:
            if kind!="task_started" or ev.get("turn_id")!=turn:return []
            break
        if kind!="item_completed" or ev.get("turn_id")!=turn or ev.get("thread_id")!=tid:continue
        item=ev["item"]
        if item.get("type")=="UserMessage":
            seen.update(answered(item))
            continue
        if (item.get("type")!="AgentMessage" or item.get("delivery")!="async"
                or not item.get("questions")):continue
        ident=item["id"]
        if not isinstance(ident,str) or not re.fullmatch(r"[A-Za-z0-9_-]{1,192}",ident):continue
        until=library.instant(stamp)+15*60*1000
        if not library.millis()<until<=library.millis()+15*60*1000:continue
        for i,q in enumerate(item["questions"]):
            if (ident,i) in seen:continue
            seen.add((ident,i))
            if set(q)-{"title","options"} or not visible(q["title"]):continue
            choices=q.get("options")
            if choices is None:choices=[]
            if not isinstance(choices,list) or len(choices)>12 or not all(map(visible,choices)):continue
            if len(compact(q).encode())>8192:continue
            result.append((ident,i,q["title"],choices,until))
    return result


class Questions:
    def __init__(self,bridge):
        self.bridge=bridge
        self.cache={}
        self.refs={}
        self.routes={}

    def project(self,view,live,access,force=False):
        b=self.bridge
        now=library.millis()
        routes,cache,refs={}, {}, {}
        external=[]
        budget=24576
        rows=view["Rows"]+([view["Current"]] if view.get("Current") else [])
        for row in rows:
            if not row.get("Job"):continue
            ref=row["revision"]
            info=b.lib.live_targets.get(ref)
            if not info:continue
            tid,path,cwd,turn,_=info
            try:
                version=library.file_version(path)
                if not version or b.lib.watched.get(path)!=version:continue
                key=(ref,info,version)
                questions=self.cache.get(key) if not force else None
                if questions is None:questions=pending(info)
                if library.file_version(path)!=version:continue
                cache[key]=questions
                if not questions:continue
                local=(b.client is not None and b.tid==tid and b.turn==turn
                    and view.get("Current") is row and row.get("CanEdit") and not b.waiting)
                native=next((t for t in live if t["Revision"]==ref and t["Thread"]==tid and t["Turn"]==turn),None)
                can=(access in (7,15) and not b.lib.partial and not row.get("Blocked")
                    and (local or bool(native and (access==15 or native["Reviewer"]=="user"))))
                if native:external.append(ref)
                for ident,index,title,options,until in questions:
                    if until<=now:continue
                    # Scope all handles to this service, source, offer and physical writer.
                    identity=(info,version[:2],ident,index)
                    slot="question:"+hashlib.sha256(compact([tid,turn,ident,index]).encode()).hexdigest()
                    if b.db.execute("SELECT 1 FROM claims WHERE revision=?",(slot,)).fetchone():continue
                    fingerprint=(identity,ref,title,tuple(options),until,access,can,b.client if local else None)
                    handles=self.refs.get(fingerprint)
                    if handles is None:handles=[library.token() for _ in range(4)]
                    thread_ref,turn_ref,revision,action=handles
                    question=dict(Title=title,Options=options,Until=until,CanAnswer=can,
                        threadRef=thread_ref,turnRef=turn_ref,revision=revision,actionRef=action if can else "")
                    size=len(compact(question).encode())
                    if size>budget:continue
                    budget-=size
                    refs[fingerprint]=handles
                    row.setdefault("Questions",[]).append(question)
                    if can:routes[revision]=(question,info,version,slot,native,ident,index)
            except ERRORS:continue
        self.routes,self.refs,self.cache=routes,refs,cache
        return external

    def answer(self,ev):
        b=self.bridge
        if (ev.get("QueueAccess") not in (7,15) or ev.get("Kind")!="answer"
                or not plain(ev.get("Text")) or ev.get("Photo") or ev.get("QueueKey")):return dict(Status="denied")
        b.lib.refresh(True)
        view=b.sync()
        self.project(view,b.live_targets(view,force=True),ev["QueueAccess"],force=True)
        route=self.routes.get(ev["Revision"])
        if not route:return dict(Status="expired")
        q,info,version,slot,native,ident,index=route
        tid,path,cwd,turn,_=info
        if q["actionRef"]!=ev.get("ActionRef") or native!=ev.get("Selected"):return dict(Status="expired")
        if (native is not None)!=(ev["Op"]=="reserveAnswer"):return dict(Status="expired")
        if library.millis()>=min(q["Until"],ev["Expires"],b.end):return dict(Status="expired")
        if library.file_version(path)!=version:return dict(Status="expired")
        body=compact([dict(questionItemId=compact([TOOL,ident,index]),question=q["Title"],answer=ev["Text"])])
        fragment=OPEN+"\n"+body+"\n"+CLOSE
        try:b.db.execute("INSERT INTO claims VALUES(?,?,'unverified')",(ev["ID"],slot))
        except sqlite3.IntegrityError:return dict(Status="expired")
        if native:return dict(Status="reserved",Body=fragment)
        try:
            reply=b.client.call("turn/steer",threadId=tid,expectedTurnId=turn,
                clientUserMessageId=ev["ID"],input=[dict(type="text",text=fragment)])
            if reply.get("turnId")==turn:return dict(Status=b.record(ev["ID"],"accepted"))
        except ERRORS:pass
        return dict(Status="unverified")
