"""Use only the official local app-server. No proxy, fork or writer takeover."""
import contextlib, os, queue, sqlite3, subprocess, sys, tempfile, types
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parent))
from library import Library, IndexUnavailable, ROOT, OUT, TEST, clean, token, millis, tail, scratch, reap_scratch
from live_client import Client, PERMISSION, RESOLVED
COMMAND="item/commandExecution/requestApproval"
def connection(cwd):
    p=subprocess.Popen(["codex","app-server","--listen","stdio://"],cwd=cwd,
        stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,text=True)
    try:
        return Client(types.SimpleNamespace(launch_client=lambda:p),"codetinue_live")
    except BaseException:
        p.terminate()
        p.wait(timeout=5)
        raise

def approval(event,cwd):
    p=event["params"]
    if not p.get("itemId") or p.get("environmentId")!="local" or p.get("cwd")!=str(cwd):return
    reason=clean(p.get("reason"),140) or "本轮请求"
    if event["method"]==COMMAND:
        decisions=p.get("availableDecisions") or []
        cmd=p.get('command','')
        if p.get("kind")!="command" or p.get("additionalPermissions") or p.get("networkApprovalContext"):return
        if cmd not in ("printf CODETINUE_OK","/bin/zsh -lc 'printf CODETINUE_OK'","/bin/bash -lc 'printf CODETINUE_OK'"):return
        if "accept" not in decisions:return
        deny=dict(decision="decline") if "decline" in decisions else None
        return ("执行一次命令",cmd,reason,"仅本次在沙箱外执行 "+cmd+"。不保存规则。","once" if deny else "accept",dict(decision="accept"),deny)

def execution_status(event,stamp):
    import library
    return library.execution_status(event,stamp)

class Bridge:
    def __init__(self,folder,library=None,connect=connection,*,own_library=True,claims=None):
        self.lib=library or Library()
        self.owns_library=own_library
        self.connect=connect
        self.owns_db=claims is None
        self.db=claims if claims is not None else sqlite3.connect(folder/"ledger.sqlite",isolation_level=None,check_same_thread=False)
        if self.owns_db:self.db.executescript("PRAGMA synchronous=FULL;CREATE TABLE claims (id TEXT PRIMARY KEY, revision TEXT UNIQUE, state TEXT NOT NULL);")
        self.transport=None
        self.end=millis()+1800000
        self.client=self.waiting=self.pending=self.tid=self.turn=self.parent=None
        self.blocked={}
        self.last_activity=None
        self.completed={}
        self.change("")
    def change(self,status):
        self.status=status
        self.ref=token()
    def record(self,ident,status):
        self.db.execute('UPDATE claims SET state=? WHERE id=?',(status,ident))
        return status
    def not_sent(self,ident):
        # Keep the UUID spent. A fresh signature may target this unchanged result.
        self.db.execute("UPDATE claims SET state='notSent',revision=NULL WHERE id=?",(ident,))
        return "notSent"
    def stop(self):
        c,self.client=self.client,None
        if c:
            c.close()
            c.proc.stdin.close()
            c.proc.stdout.close()
        self.waiting=self.pending=self.tid=self.turn=None
    def close(self):
        self.stop()
        if self.owns_library:self.lib.close()
        if self.owns_db:self.db.close()
    def fail(self,msg):
        self.stop()
        if self.parent:self.record(self.parent,"failed")
        self.change(msg)
        return "failed"
    def sync(self):
        if self.client:self.pump()
        self.lib.refresh()
        rows=[]
        progress=""
        running=None
        for row in self.lib.rows:
            x=dict(row)
            if x.get("Job") and self.last_activity:
                tid,turn,status=self.last_activity
                info=self.lib.live_targets.get(x["revision"])
                if info and info[0]==tid and info[3]==turn and status["At"]>=(x.get("Activity") or {}).get("At",0):
                    x["Activity"]=status
                    x["Updated"]=max(x.get("Updated",0),status["At"])
            # The phone already presents the current turn or approval as a job.
            if self.client and self.tid:
                result=self.lib.items.get(x["revision"])
                if self.lib.running.get(self.tid)==x["revision"]:
                    progress=x["Summary"]
                    running=x
                    continue
                if result and result[0][0]==self.tid:
                    continue
            if x["revision"] in self.blocked:x.update(CanEdit=False,Blocked=self.blocked[x["revision"]])
            rows.append(x)
        v=dict(Mode="partial" if self.lib.partial else self.status,Phase="running" if self.client else "feed",Rows=rows,Detail=progress or self.status,
               threadRef=self.ref,turnRef=self.ref,revision=self.ref+self.lib.version,actionRef=self.ref,
               Result="",Suggestion="",Until=self.end,CanEdit=False)
        if self.lib.quota:v["Quota"]=self.lib.quota
        if self.waiting:
            op,obj,reason,detail,scope,yes,no=self.waiting
            v.update(Operation=op,Object=obj,Reason=reason,Scope=scope,Allow=yes is not None,
                     Detail=detail,Phase="approval",Until=self.deadline,revision=self.ref)
        elif running:
            # Only the already connected writer may target this exact live turn.
            if self.client and self.turn and self.lib.turns.get(self.tid,(None,))[0]==self.turn:
                running.update(CanEdit=True,threadRef=self.parent,turnRef=running["revision"],actionRef=self.ref)
            v["Current"]=running
        self.view=v
        return v
    def pump(self):
        c=self.client
        if self.waiting and millis()>=self.deadline:return self.fail("审批已过期，本轮停止")
        while c is self.client:
            try:e=c.pending.pop(0) if c.pending else c.events.get_nowait()
            except queue.Empty:return
            if e is None:
                self.stop()
                self.change("Codex 连接中断，请核对原会话")
                return self.record(self.parent,"unverified")
            p=e.get("params") or {}
            if p.get("threadId")!=self.tid:continue
            if e.get("method") in ("item/started","item/completed") and p.get("turnId")==self.turn:
                event=dict(type="item_started" if e["method"]=="item/started" else "item_completed",item=p.get("item"))
                status=execution_status(event,millis())
                if status:self.last_activity=(self.tid,self.turn,status)
            if e.get("method")==RESOLVED and self.pending and self.pending["id"]==p.get("requestId"):
                self.waiting=self.pending=None
                self.change("审批已结束")
            if e.get("method")=="turn/completed" and p["turn"]["id"]==self.turn:
                if p["turn"]["status"]!="completed":return self.fail("本轮未完成，请核对原会话")
                self.record(self.parent,"completed")
                self.completed[self.parent]=(self.tid,self.turn)
                self.change("原会话已完成")
                self.stop()
                self.lib.updated=-10
                print("已核对原线程完成事件。",flush=True)
                return
            if "id" in e and e.get("method"):
                if self.waiting or p.get("turnId")!=self.turn:return self.fail("出现其他请求，已停止手机操作")
                self.waiting=approval(e,self.cwd)
                if not self.waiting:return self.fail("请求超出本次授权，未放行。请回电脑核对")
                self.pending=e
                self.deadline=min(self.end,millis()+120000)
                self.change("等待你确认")
                print("同一轮收到可处理的权限请求。",flush=True)
    @staticmethod
    def inputs(ev):
        parts=[dict(type="text",text=ev["Text"])] if ev["Text"] else []
        if ev.get("Photo"):
            parts.append(dict(type="image",url="data:image/jpeg;base64,"+ev["Photo"]))
        for photo in ev.get("Photos") or []:
            parts.append(dict(type="image",url="data:image/jpeg;base64,"+photo))
        return parts

    def steer(self,ev,v):
        row=v.get("Current") or {}
        if (v["Phase"]!="running" or self.waiting or not self.client or not self.turn or
            not row.get("CanEdit") or row.get("revision")!=ev["Revision"] or
            ev.get("ActionRef")!=self.ref or millis()>=min(self.end,ev["Expires"])):return "expired"
        try:self.db.execute("INSERT INTO claims VALUES(?,?,'unverified')",(ev["ID"],"steer:"+self.ref))
        except sqlite3.IntegrityError:return "expired"
        self.change("")
        try:
            reply=self.client.call("turn/steer",threadId=self.tid,expectedTurnId=self.turn,
                                   input=self.inputs(ev))
        except RuntimeError:
            return self.record(ev["ID"],"failed")
        except (OSError,TimeoutError,ValueError):
            return "unverified"
        if not isinstance(reply,dict) or reply.get("turnId")!=self.turn:return "unverified"
        return self.record(ev["ID"],"accepted")

    def start(self,ev,ref):
        queued=bool(ev.get("QueueKey"))
        direct=not queued or ev.get("Value")=="completed-1"
        def rejected(msg):
            if not direct:return self.fail(msg)
            self.stop()
            self.change(msg)
            return self.not_sent(ev["ID"])
        attempted=False
        self.parent=ev['ID']
        info,_=self.lib.items[ref]
        tid,path,cwd,last,phase=info
        self.tid,self.cwd=tid,cwd
        if not last:return rejected("此会话不可操作")
        try:
            c=self.client=self.connect(cwd)
            if queued and self.queue_busy(c,tid):
                if direct:return rejected("会话忙，未发送")
                self.stop()
                return self.record(ev["ID"],"paused")
            loaded=c.call("thread/resume",threadId=tid,excludeTurns=True,sandbox="read-only",approvalPolicy="on-request")
            t=loaded["thread"]
            if (t["id"]!=tid or t["status"]["type"]!="idle" or Path(loaded["cwd"]).resolve()!=cwd or
                loaded["sandbox"].get("type")!="readOnly" or loaded["sandbox"].get("networkAccess") or
                loaded["approvalPolicy"]!="on-request"):
                return rejected("会话或沙箱状态不符合预期，未发送")
            turns=c.call("thread/turns/list",threadId=tid,limit=1,sortDirection="desc",itemsView="notLoaded")["data"]
            expected="interrupted" if phase=='turn_aborted' and tid==TEST else "completed"
            if not turns or turns[0]["id"]!=last or turns[0]["status"]!=expected:
                return rejected("已有更新，未发送")
            if path and tail(path)[0][0].get('turn_id')!=last:return rejected("原会话已变化，未发送")
            if millis()>=min(ev['Expires'],self.end):return rejected("指令已过期，未发送")
            if queued:
                # Re-check the original source immediately before the one submit.
                latest=tail(path)[0]
                if (not latest or latest[0].get("type")!="task_complete" or
                        latest[0].get("turn_id")!=last or
                        Path(t.get("path") or "").resolve()!=path or
                        millis()>=min(ev['Expires'],self.end)):
                    return rejected("原会话已变化，未发送")
            import compose
            options=compose.selection(c,ev)
            attempted=True
            if options or ev.get("Photos") or ev.get("Photo"):
                self.turn=c.call("turn/start",threadId=tid,input=self.inputs(ev),**options)["turn"]["id"]
            else:self.turn=c.start(tid,ev["Text"])
            if not self.turn or self.turn==last:raise ValueError("invalid start receipt")
            self.change("原会话已开始")
            print("官方接口已返回同一会话的新轮次。",flush=True)
            return self.record(ev['ID'],"started")
        except (RuntimeError,OSError,TimeoutError,ValueError,KeyError,IndexError,TypeError) as err:
            self.stop()
            if attempted:
                self.change("未能确认提交，未自动重试")
                return self.record(ev["ID"],"unverified")
            if (isinstance(err,RuntimeError) and err.args and err.args[0]=="thread/resume"
                    and "active writer" in str(err)):
                if ev.get("Model") or ev.get("Effort"):
                    return rejected("原宿主不支持本次模型选择，未发送")
                if queued:
                    result=self.queue_handoff(ev,info)
                    if direct and result=="paused":return self.not_sent(ev["ID"])
                    return result
                return rejected("桌面仍持有会话，未发送")
            if direct:return rejected("无法续接原会话，未发送")
            self.change("无法续接原会话，排队已暂停")
            return self.record(ev["ID"],"paused")
    def resolve(self,ev):
        c=self.client
        req=self.pending
        choice=self.waiting[5 if ev['Kind']=='allow' else 6]
        if not choice:return "expired"
        t=c.call("thread/read",threadId=self.tid)["thread"]
        self.pump()
        if not self.waiting or self.pending!=req or t["id"]!=self.tid or "waitingOnApproval" not in t["status"].get("activeFlags",[]) or millis()>=min(self.deadline,ev["Expires"]):
            return "expired"
        if self.waiting!=approval(req,self.cwd):return self.fail("权限范围有变化，未放行")
        c.send(id=req['id'],result=choice)
        c.event(RESOLVED,threadId=self.tid,requestId=req['id'])
        self.waiting=self.pending=None
        self.change("已处理，等待原会话结果")
        print("已核对 Codex 审批结束回执。",flush=True)
        return "completed"
    def submit(self,ev):
        ref=ev["Revision"]
        if millis()>=min(self.end,ev["Expires"]):return "expired"
        self.lib.refresh(True)
        v=self.sync()
        if ev.get("QueueKey") and not self.queue_ready(ev,v):return "expired"
        if ev["Kind"]=="steer":return self.steer(ev,v)
        if ev['Kind'] in ('allow','decline'):
            if not self.waiting or ref!=v['revision'] or ev['Text']!=v['Detail']:return "expired"
        else:
            row=next((r for r in v['Rows'] if r['revision']==ref),None)
            if self.client or not row or not row.get('CanEdit') or row.get("Blocked"):return "expired"
            if ev["Kind"] not in ("continue","text") or ev['Kind']=='continue' and row['Suggestion']!=ev['Text']:return "expired"
        try:self.db.execute("INSERT INTO claims VALUES(?,?,'unverified')",(ev['ID'],ref))
        except sqlite3.IntegrityError:return "expired"
        if self.waiting:
            try:return self.record(ev['ID'],self.resolve(ev))
            except Exception:return self.fail("审批结果待核对，未重试")
        return self.start(ev,ref)
    def event(self,ev):
        try:return self._event(ev)
        except IndexUnavailable:
            # Fail closed without dropping the private pipe or active grant.
            if ev["Op"]=="submit":return dict(Status="expired")
            if ev["Op"]=="initial":
                # Only Gate can request initial after local consent and a pinned claim.
                return dict(Status="ok",View=dict(Mode="readFailed",Phase="feed",
                    Rows=[],revision=token(),CanEdit=False,Until=self.end))
            return dict(Status="readFailed")
    def _event(self,ev):
        op=ev['Op']
        if millis()>=self.end:return dict(Status="denied")
        if op in ('initial','read'):
            view=self.sync()
            if op=='initial':
                print("已授权，发送",len(self.lib.items),"项成果，含",len(self.lib.refs),"个图片引用。",flush=True)
            return dict(Status='ok',View=view)
        if op in ("block","piece","source","prefix"):
            return self.lib.block(ev["ID"],self.sync()["Rows"],op)
        if op in ("result","files"):
            if op=="result":self.lib.refresh(True)
            key=ev['ID']
            if not any(r['revision']==key and not r.get("Job") for r in self.sync()['Rows']):
                return dict(Status="expired")
            if op=="files":return self.lib.originals_for(key,rich=ev.get("Value")=="markdown-1")
            body=self.lib.outputs.get(key)
            return dict(Status="ok",Body=body) if body else dict(Status="expired")
        if op in ("history","tiny","cover","clip","preview","thumbs"):
            v=self.sync()
            rows=v["Rows"]+([v["Current"]] if v.get("Current") else [])
            key=ev["ID"].split(":")[0]
            if op=="history":
                if not any(key in (r.get("History"),r.get("Round")) for r in rows):return dict(Status="expired")
                return self.lib.page(ev["ID"])
            if op in ("cover","clip"):
                if not any(c["ID"]==key for r in rows for c in r.get("Videos",[])):return dict(Status="expired")
            elif op=="thumbs":
                if not any(r["revision"]==key for r in rows):return dict(Status="expired")
            else:
                if not any(key in r.get("Images",[]) or
                        any(key in e["Images"] for e in self.lib.inputs.get(r.get("Round"),[])) or
                        any(key in e["Images"] for e in self.lib.history.get(r.get("History"),[])) for r in rows):
                    return dict(Status="expired")
            start=millis()
            try:images=self.lib.media(op,ev['ID'])
            except (OSError,ValueError,RuntimeError,subprocess.SubprocessError):
                return dict(Status="expired")
            print(op,len(images.get("Images",{})),"项",millis()-start,"ms",flush=True)
            return images
        if op=='submit':return dict(Status=self.submit(ev))
        if op=='receipt':
            row=self.db.execute("SELECT state FROM claims WHERE id=?",(ev['ID'],)).fetchone()
            return dict(Status=row[0] if row else 'unverified')
        return dict(Status="denied")

