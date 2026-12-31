"""Probe a disposable copy of the shipping Mac runtime. No Codex service or pairing."""
import base64, contextlib, datetime, json, queue, shutil, sqlite3, subprocess, sys, tempfile, time
from pathlib import Path

def main():
    import library, packaged
    home=Path.home().resolve()
    assert home.name=="isolated-home" and (home/".detail-lab").exists()
    library.CODEX=home
    sessions=home/"sessions"
    sessions.mkdir()
    cwd=home/"project"
    cwd.mkdir()
    def uid(i):return "aaaaaaaa-aaaa-4aaa-8aaa-%012d"%i
    def log(i):return sessions/(uid(i)+".jsonl")
    def add(i,turn,kind,source="event_msg",**fields):
        timestamp=datetime.datetime.now(datetime.timezone.utc).isoformat()
        with log(i).open("a") as f:
            print(json.dumps(dict(type=source,timestamp=timestamp,payload=dict(type=kind,turn_id=uid(turn),**fields))),file=f)
    def prompt(i,turn,text,number=1,photo=False,other=False):
        items=[dict(type="text",text=text)]
        if isinstance(photo,str):
            items.append(dict(type="image",image_url="data:image/jpeg;base64,"+photo))
        elif photo:
            data=(Path(__file__).parent/"bee.png").read_bytes()
            items.append(dict(type="image",image_url="data:image/png;base64,"+base64.b64encode(data).decode()))
        add(i,turn,"item_completed",thread_id=uid(i+100 if other else i),
            item=dict(type="UserMessage",id=str(number),content=items))
    with contextlib.closing(sqlite3.connect(home/"state_5.sqlite")) as db:
        db.execute("CREATE TABLE threads(id,rollout_path,cwd,name,first_user_message,archived,source,updated_at)")
        for i in range(10):
            db.execute("INSERT INTO threads VALUES(?,?,?,?,?,0,'vscode',?)",
                       (uid(i),str(log(i)),str(cwd),"Same title","not prompt",time.time()+i))
            add(i,i,"task_started")
            add(i,i,"message","response_item",role="user",content=[dict(type="input_text",text="injected")])
            prompt(i,i,"wrong thread",7,other=True)
            prompt(i,100,"wrong turn",8)
            prompt(i,i,"<send_user_message_question_reply>hidden",9)
            prompt(i,i,"input "+str(i),photo=i in (0,3))
            prompt(i,i,"input "+str(i),photo=i in (0,3))
            if i==1:add(i,i,"user_message",message="input 1")
            if i<2:add(i,i,"agent_message",message="progress")
            else:
                add(i,i,"turn_context","turn_context",cwd=str(cwd),approval_policy="on-request",approvals_reviewer="user",
                    sandbox_policy={"type":"read-only"},permission_profile=dict(type="managed",network="restricted",
                    file_system=dict(type="restricted",entries=[dict(path=dict(type="special",value=dict(kind="root")),access="read")])))
                add(i,i,"task_complete",last_agent_message="output "+str(i))
        db.commit()
    class Owner:
        def __init__(self):
            self.pending=[]
            self.events=queue.Queue()
            self.proc=self.stdin=self.stdout=self
            self.entries=[]
            self.count=0
        def close(self):pass
        def start(self,tid,text):
            assert tid==uid(self.i) and text=="next"
            self.count+=1
            return uid(self.i+10)
        def call(self,method,**params):
            assert params["threadId"]==uid(self.i)
            if method=="thread/queue/list":return dict(data=self.entries)
            if method=="thread/queue/add":
                self.count+=1
                item=dict(id="own",clientUserMessageId=params["clientUserMessageId"])
                self.entries.append(item)
                return dict(queuedSubmission=item)
            if method=="thread/resume" and self.native:raise RuntimeError(method,"active writer")
            if method in ("thread/resume","thread/read"):
                return dict(thread=dict(id=uid(self.i),path=str(log(self.i)),cwd=str(cwd),status=dict(type="idle")),
                    cwd=str(cwd),sandbox=dict(type="readOnly",networkAccess=False),approvalPolicy="on-request")
            if method=="thread/turns/list":return dict(data=[dict(id=uid(self.i),status="completed")])
            raise AssertionError(method)
    owner=Owner()
    with contextlib.closing(packaged.DesktopBridge(home,connect=lambda path:owner)) as bridge:
        def request(op="read",**args):
            deadline=time.monotonic()+10
            while True:
                result=bridge.event(dict(Op=op,**args))
                if result["Status"]!="notReady":return result
                assert op in ("tiny","preview","cover","clip","thumbs") and time.monotonic()<deadline
                time.sleep(.01)
        def view():return request(Value="input-1",QueueScan=True)["View"]
        def rows(v):return v["Rows"]+([v["Current"]] if v.get("Current") else [])
        def page(key,n=0):return json.loads(request("history",ID=key+":"+str(n))["Body"])
        def counts(v):
            active=sum(bool(row.get("Job")) for row in rows(v))
            return active,len(rows(v))-active
        initial=view()
        assert counts(initial)==(2,8) and not bridge.lib.inputs
        assert len({r["Conversation"] for r in rows(initial)})==10
        byInput={}
        for r in rows(initial):
            entry,=page(r["Round"])["Entries"]
            byInput[entry["Text"]]=r
            if entry["Images"]:
                photo,=entry["Images"]
                for op in ("tiny","preview"):
                    jpeg=request(op,ID=photo)["Images"][photo]
                    assert base64.b64decode(jpeg).startswith(b"\xff\xd8")
        assert set(byInput)=={"input "+str(i) for i in range(10)}
        for i in (0,3):assert page(byInput["input "+str(i)]["Round"])["Entries"][0]["Images"]
        key=byInput["input 0"]["Round"]
        for n in range(2,7):prompt(0,0,"extra "+str(n),n)
        changed=view()
        assert changed["revision"]!=initial["revision"] and view()["revision"]==changed["revision"]
        first,last=page(key),page(key,5)
        assert first["More"] and len(first["Entries"])==5 and not last["More"] and last["Entries"][0]["Text"]=="extra 6"
        assert page(byInput["input 0"]["History"])["Entries"][0]["Text"]=="progress"
        print("PASS embedded Prompt, both states, same-turn refresh, 5+1 paging, image thumbnail/preview, exclusions")
        if hasattr(bridge,"profiles"):
            for i,code in [(7,"accessRequired"),(8,"queueBusy"),(9,"profileUnavailable")]:
                owner.i,owner.native=i,True
                before=byInput["input "+str(i)]
                if i==9:
                    with log(i).open("rb") as f:data=f.read()
                    assert b'"approval_policy": "on-request"' in data
                    log(i).write_bytes(data.replace(b'"approval_policy": "on-request"',b'"approval_policy": "unsupported"'))
                if i==8:owner.entries.append(dict(id="other",clientUserMessageId="other"))
                dest,=[d for d in request(QueueScan=True)["Candidates"] if d["Revision"]==before["revision"]]
                ev=dict(ID=uid(i+200),QueueKey=dest["Identity"],QueueAccess=3 if i==7 else 15,Value="completed-1",Kind="text",
                        Text="next",Revision=before["revision"],Expires=library.millis()+15000)
                result=request("submit",**ev)
                assert result==dict(Status="notSent",Body=code),result
                assert request("submit",**ev)["Status"]=="expired"
                assert owner.count==0
                owner.entries.clear()
                print("PASS no write",code)
        for i,native,fast in [(3,True,False),(4,True,True),(5,False,False),(6,False,True)]:
            owner.i,owner.native=i,native
            before=byInput["input "+str(i)]
            def follow(v):
                match,=[r for r in rows(v) if r["Conversation"]==before["Conversation"]]
                return match
            old=before["Round"]
            oldPhoto=page(old)["Entries"][0]["Images"]
            dest,=[d for d in request(QueueScan=True)["Candidates"] if d["Revision"]==before["revision"]]
            def receipt():return request("receipt",ID=uid(i+200))["Status"]
            ev=dict(ID=uid(i+200),QueueKey=dest["Identity"],QueueAccess=15,Value="completed-1",Kind="text",
                    Text="next",Revision=before["revision"],Expires=library.millis()+15000)
            if i==3:ev["Photo"]=jpeg
            result=request("submit",**ev)["Status"]
            assert result==("queued" if native else "started"),result
            if native:
                assert receipt()=="queued" and follow(view())["Round"]==old
                owner.entries.clear()
            else:assert counts(view())[0]==2
            assert request("submit",**ev)["Status"]=="expired"
            add(i,i+10,"task_started")
            parts=[dict(type="input_text",text="next")]
            if i==3:parts.append(dict(type="input_image",image_url="data:image/jpeg;base64,"+jpeg))
            add(i,i+10,"message","response_item",role="user",content=parts)
            prompt(i,i+10,"next",photo=ev.get("Photo"))
            if not fast:
                active=view()
                assert receipt()=="started" and counts(active)==(3,7)
                live=follow(active)
                assert live["Job"] and live["Round"]!=old and page(live["Round"])["Entries"][0]["Text"]=="next"
                assert bool(active.get("Current"))!=native
            add(i,i+10,"task_complete",last_agent_message="new result")
            if not native:
                owner.events.put(dict(method="turn/completed",params=dict(threadId=uid(i),turn=dict(id=uid(i+10),status="completed"))))
            final=view()
            done=follow(final)
            assert receipt()=="completed" and counts(final)==(2,8)
            assert done["Round"]!=old and done["Summary"]=="new result"
            if not fast:assert done["Round"]==live["Round"]
            delivered,=page(done["Round"])["Entries"]
            assert delivered["Text"]=="next"
            if i==3:
                deliveredPhoto,=delivered["Images"]
                assert request("preview",ID=deliveredPhoto)["Images"][deliveredPhoto]
            assert request("history",ID=old+":0")["Status"]=="expired"
            for photo in oldPhoto:assert request("preview",ID=photo)["Status"]=="expired"
            print("PASS","native queue" if native else "direct","fast" if fast else "live","same session, new round, one submission")
        assert owner.count==4

if __name__=="__main__":
    if not __debug__:raise RuntimeError("assertions required")
    src=Path(sys.argv[1]).resolve(strict=True)/"Contents"
    with tempfile.TemporaryDirectory(prefix="ct-detail-") as work:
        tmp=Path(work)
        home=tmp/"isolated-home"
        home.mkdir()
        (home/".detail-lab").touch()
        helpers=tmp/"Helpers"
        helpers.mkdir()
        for name in ("Service","Media"):shutil.copy(src/"Helpers"/name,helpers/name)
        res=tmp/"Resources"
        shutil.copytree(src/"Resources",res)
        (res/"service.py").rename(res/"packaged.py")
        shutil.copyfile(__file__,res/"service.py")
        subprocess.run([helpers/"Service"],cwd=home,check=True,timeout=40,
                       env={"HOME":str(home),"PATH":"/nonexistent","TMPDIR":str(tmp)})
