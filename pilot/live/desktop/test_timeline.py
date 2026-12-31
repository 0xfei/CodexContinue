"""Exercise the actual Mac bundle with a temporary, synthetic session index."""
import base64, contextlib, datetime, json, shutil, sqlite3, subprocess, sys, tempfile, time
from pathlib import Path

def main():
    import library, packaged, timeline
    home = Path.home().resolve()
    assert home.name == "isolated-home" and (home/".timeline-lab").exists()
    library.CODEX = home
    cwd = home/"project"
    cwd.mkdir()
    tid = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
    path = home/"sessions"/(tid+".jsonl")
    path.parent.mkdir()
    now = int(time.time()) * 1000
    scope = "b"*64
    with contextlib.closing(sqlite3.connect(home/"state_5.sqlite")) as db:
        db.execute("CREATE TABLE threads(id,rollout_path,cwd,name,first_user_message,archived,source,updated_at)")
        db.execute("INSERT INTO threads VALUES(?,?,?,?,?,0,'vscode',?)",
                   (tid,str(path),str(cwd),"Same title","not prompt",time.time()))
        db.commit()

    def add(turn, kind, age, source="event_msg", **fields):
        iso = datetime.datetime.fromtimestamp((now-age)/1000, datetime.timezone.utc).isoformat()
        payload = dict(type=kind, turn_id=str(turn), **fields)
        with path.open("a") as f:
            print(json.dumps(dict(type=source,timestamp=iso,payload=payload)),file=f)

    def prompt(turn, age, text, number, photo=False):
        items = [dict(type="text",text=text)]
        if photo:
            png = base64.b64encode((Path(__file__).parent/"bee.png").read_bytes()).decode()
            items.append(dict(type="image",image_url="data:image/png;base64,"+png))
        add(turn,"item_completed",age,thread_id=tid,item=dict(type="UserMessage",id=str(number),content=items))

    def complete(turn, age, text):
        add(turn,"task_started",age+2000)
        add(turn,"user_message",age+1000,message=text)
        add(turn,"task_complete",age,last_agent_message=text+" result")

    def run(n):
        d = home/str(n)
        d.mkdir()
        return contextlib.closing(packaged.DesktopBridge(d,connect=None))

    def row():
        rows = bridge.event(dict(Op="read"))["View"]["Rows"]
        item, = rows
        return item

    def ask(key, op="history", grant=scope):
        deadline=time.monotonic()+10
        while True:
            result=bridge.event(dict(Op=op,ID=key,Value=grant))
            if result["Status"]!="notReady":return result
            assert op in ("tiny","preview") and time.monotonic()<deadline
            time.sleep(.01)

    def page(after=None, grant=scope):
        r = row()
        res = ask("p1:"+after["Cursor"] if after else "t1:"+r["revision"], grant=grant)
        assert res["Status"] == "ok", res["Status"]
        p = json.loads(res["Body"])
        assert not any(s in res["Body"] for s in ("injected", "hidden", tid, str(home), "base64,"))
        assert p["Round"] == r["Round"] and p["Conversation"] == r["Conversation"] and p["Revision"] == r["revision"]
        if after:
            assert p["Segment"] == after["Previous"] and p["Version"] == after["PreviousVersion"]
        return p

    complete(0, 87000000, "expired")
    complete(1, 3606001, "far")
    complete(2, 1805000, "near")
    add(3,"task_started",6000)
    add(3,"message",5500,"response_item",role="user",content=[dict(type="input_text",text="injected")])
    prompt(3,5100,"<send_user_message_question_reply>hidden",1)
    prompt(3,5000,"",2,True)
    add(3,"agent_message",4500,message="image progress")
    with run(1) as bridge:
        row()
        assert not bridge.timeline.active
        live = page()
        assert live["State"]=="running" and live["Updates"][0]["Text"]=="image progress"
        image, = live["Prompt"]["Images"]
        for op in ("tiny","preview"):
            assert base64.b64decode(ask(image,op)["Images"][image]).startswith(b"\xff\xd8")
        near = page(live)
        far = page(near)
        assert live["StartedAt"]-near["EndedAt"]==1800000
        assert near["StartedAt"]-far["EndedAt"]==1800001
        assert "Cursor" not in far and "Previous" not in far
        idx = bridge.timeline.active[live["Session"]]
        scanned = idx.scanned
        assert page()==live and idx.scanned==scanned
        size = path.stat().st_size
        add(3,"agent_message",4300,message="more")
        updated = page()
        assert updated["Segment"]==live["Segment"] and updated["Version"]!=live["Version"]
        assert idx.scanned-scanned==path.stat().st_size-size
        assert [u["Text"] for u in updated["Updates"]]==["image progress","more"]
        prompt(3,4000,"**repeat**",3)
        prompt(3,4000,"**repeat**",3)
        add(3,"user_message",4000,message="**repeat**")
        add(3,"agent_message",3500,message="first")
        mid = page()
        assert mid["PreviousOpenVersion"]==updated["Version"]!=live["Version"]
        assert page(mid)["State"]=="continued"
        prompt(3,3000,"**repeat**",4)
        add(3,"agent_message",2500,message="second")
        active = page()
        assert active["PreviousOpenVersion"]==mid["Version"]
        add(3,"task_complete",2100,last_agent_message="**done**")
        last = page()
        assert last["Segment"]==active["Segment"] and last["State"]=="completed"
        assert last["Result"]["Text"]=="**done**" and [u["Text"] for u in last["Updates"]]==["second"]
        older = page(last)
        assert older["Prompt"]["Text"]==last["Prompt"]["Text"]=="**repeat**"
        assert older["Segment"]!=last["Segment"] and older["Updates"][0]["Text"]=="first"
        assert page(older)["Segment"]==live["Segment"]
        assert page()["Previous"]!=live["Segment"]
        assert ask("p1:"+"0"*32)["Status"]=="expired"
        assert ask("t1:"+row()["revision"],grant="")["Status"]=="denied"
        print("PASS lazy load, 24h, 30m and 30m+1ms, mixed native/legacy, rich prompts, same-turn progress, inline image, incremental read")
    with run(2) as bridge:
        assert ask(image,"preview")["Status"]=="expired"
        assert page(last)["Segment"]==older["Segment"]
        fresh = page()
        assert all(fresh[k]==last[k] for k in ("Segment","Session","Version","Cursor"))
        assert ask("p1:"+last["Cursor"],grant="c"*64)["Status"]=="expired"
        assert page(grant="c"*64)["Session"]!=last["Session"]
        assert ask(image,"tiny",grant="c"*64)["Status"]=="expired"
        print("PASS restart, checked cursor, stable segment, independent grant, stale media")
        saved = path.read_bytes()
        complete(4,1000,"next")
        current = page()
        assert current["Previous"]==last["Segment"] and current["Round"]!=fresh["Round"]
        path.rename(home/"old")
        path.write_bytes(saved)
        add(4,"task_started",2000)
        add(4,"task_complete",1500,last_agent_message="gap")
        complete(5,500,"newest")
        assert "Previous" not in page()
        assert ask("p1:"+current["Cursor"])["Status"]=="expired"
        # A rewritten reply of equal byte length must not match a cached link.
        path.write_bytes(saved.replace(b"near result", b"edit result"))
        replacement = page(page(page()))
        assert replacement["Previous"] == near["Segment"]
        assert replacement["PreviousVersion"] != near["Version"]
        assert ask("p1:"+live["Cursor"])["Status"] == "expired"
        path.write_bytes(saved)
        add(3,"thread_rolled_back",1500)
        complete(6,300,"branch")
        assert "Previous" not in page()
        assert ask("p1:"+last["Cursor"])["Status"]=="expired"
        print("PASS new turn, file replacement, missing prompt, same-size edit, rollback, stale cursor")

    # A previously opened input must not wait for assistant output to update.
    path.write_bytes(saved)
    add(7, "task_started", 2000)
    prompt(7, 1900, "first", 1)
    with run(3) as bridge:
        first = page()
        before = bridge.event(dict(Op="read"))["View"]["revision"]
        prompt(7, 1700, "another", 2)
        after = bridge.event(dict(Op="read"))["View"]["revision"]
        assert before != after and page()["PreviousOpenVersion"] == first["Version"]
        # Simulate the current owner projection, where the active row is
        # removed from Rows and offered in Current instead.
        current = row()
        original = bridge.sync
        bridge.sync = lambda: dict(Rows=[], Current=current)
        assert ask("t1:"+current["revision"])["Status"] == "ok"
        bridge.sync = lambda: dict(Rows=[])
        assert ask("t1:"+current["revision"])["Status"] == "expired"
        bridge.sync = original
        print("PASS input-only feed change, Current, revoked visibility")

    # Identical titles and identical text must not substitute for identity.
    other = tid.replace("a","b")
    twin = path.with_name(other+".jsonl")
    twin.write_bytes(path.read_bytes().replace(tid.encode(),other.encode()))
    with contextlib.closing(sqlite3.connect(home/"state_5.sqlite")) as db:
        db.execute("INSERT INTO threads VALUES(?,?,?,?,?,0,'vscode',?)",
                   (other,str(twin),str(cwd),"Same title","not prompt",time.time()))
        db.commit()
    with run(4) as bridge:
        rows = bridge.event(dict(Op="read"))["View"]["Rows"]
        assert len(rows) == 2 and rows[0]["Title"] == rows[1]["Title"]
        left,right = [json.loads(ask("t1:"+r["revision"])["Body"]) for r in rows]
        assert left["Session"] != right["Session"] and left["Segment"] != right["Segment"]
        assert left["Cursor"] != right["Cursor"]
        print("PASS duplicate titles and content in two threads")

    # Large tool records are skipped. Only explicit user and assistant
    # projections are retained. A normal append reads only the new suffix.
    with path.open("ab") as f:
        block = json.dumps(dict(type="response_item", payload=dict(type="function_call_output",
                            output="x"*(2<<20)))).encode()+b"\n"
        for _ in range(48):
            f.write(block)
    idx = timeline.Index(scope, (path,"7",cwd,tid))
    with path.open("rb") as source:
        start = time.monotonic()
        idx.refresh(source.fileno(),library.file_version(path),"7")
        duration = time.monotonic()-start
        size = path.stat().st_size
        scanned = idx.scanned
        assert scanned > 96<<20 and idx.segments[0]["Prompt"]["Text"] == "another"
        for _ in range(100):
            idx.refresh(source.fileno(),library.file_version(path),"7")
        assert idx.scanned == scanned
        add(7,"agent_message",400,message="new")
        idx.refresh(source.fileno(),library.file_version(path),"7")
        assert idx.scanned-scanned == path.stat().st_size-size
        print("PASS 96 MiB cold %.1f ms, 100 unchanged reads without scanning, append %d bytes" %
              (duration*1000,idx.scanned-scanned))

    # Reopening during a long turn must not reduce the detail to the feed
    # excerpt. Compaction is model context, never another prompt or answer.
    twin.unlink()
    with contextlib.closing(sqlite3.connect(home/"state_5.sqlite")) as db:
        db.execute("DELETE FROM threads WHERE id=?", (other,))
        db.commit()
    path.write_bytes(saved)
    add(8,"task_started",2000)
    prompt(8,1900,"keep this prompt",1,True)
    add(8,"agent_message",1700,message="before")
    with run(5) as bridge:
        opened=page()
        add(8,"context_compacted",1500)
        add(8,"summary",1450,"compacted",message="hidden",replacement_history=[
            dict(type="message",role="user",content=[dict(type="input_text",text="injected"*60000)])])
        add(8,"agent_message",1300,message="middle")
        resumed=page()
        assert resumed["Prompt"]==opened["Prompt"] and resumed["Segment"]==opened["Segment"]
        assert resumed["Previous"]==opened["Previous"] and resumed["Version"]!=opened["Version"]
        assert [u["Text"] for u in resumed["Updates"]]==["before","middle"]
        assert page()==resumed
        index=bridge.timeline.active[resumed["Session"]]
        before=path.stat().st_size
        scanned=index.scanned
        with path.open("ab") as out:
            out.write(b'{"type":"event_msg","payload":')
        assert ask("t1:"+row()["revision"])["Status"]=="expired"
        with path.open("ab") as out:
            iso=datetime.datetime.fromtimestamp((now-1100)/1000,datetime.timezone.utc).isoformat()
            out.write(('{"type":"agent_message","turn_id":"8","message":"after"},"timestamp":"'+iso+'"}\n').encode())
        current=page()
        assert [u["Text"] for u in current["Updates"]]==["before","middle","after"]
        assert index.scanned-scanned==path.stat().st_size-before
    with run(6) as bridge:
        reopened=page()
        for key in ("Session","Segment","Prompt","Updates","Version","Previous","PreviousVersion"):
            assert reopened[key]==current[key],key
        assert page(reopened)["Segment"]==opened["Previous"]
        # A user returns after missing an update and a second prompt. The
        # previous cached version is stale and must not masquerade as complete.
        add(8,"agent_message",900,message="missed while away")
        prompt(8,800,"second prompt",2)
        add(8,"agent_message",700,message="latest")
        latest=page()
        assert latest["State"]=="running" and latest["Previous"]==reopened["Segment"]
        assert latest["PreviousOpenVersion"]!=reopened["Version"]
        assert latest["Prompt"]["Text"]=="second prompt" and latest["Updates"][0]["Text"]=="latest"
        backfill=page(latest)
        assert backfill["Prompt"]==opened["Prompt"] and backfill["State"]=="continued"
        assert [u["Text"] for u in backfill["Updates"]]==["before","middle","after","missed while away"]
        assert page()==latest
        print("PASS same-turn gap, latest available first, exact predecessor backfill, no duplicate")
        add(8,"thread_rolled_back",600)
        assert ask("t1:"+row()["revision"])["Status"]=="expired"
        print("PASS running prompt and image, compaction, partial write, incremental catch-up, cold reopen, rollback")

if __name__=="__main__":
    if not __debug__:raise RuntimeError("assertions required")
    src=Path(sys.argv[1]).resolve(strict=True)/"Contents"
    with tempfile.TemporaryDirectory(prefix="ct-timeline-") as work:
        tmp=Path(work)
        home=tmp/"isolated-home"
        home.mkdir()
        (home/".timeline-lab").touch()
        helpers=tmp/"Helpers"
        helpers.mkdir()
        for name in ("Service","Media"):shutil.copy(src/"Helpers"/name,helpers/name)
        res=tmp/"Resources"
        shutil.copytree(src/"Resources",res)
        (res/"service.py").rename(res/"packaged.py")
        shutil.copyfile(__file__,res/"service.py")
        subprocess.run([helpers/"Service"],cwd=home,check=True,timeout=40,
                       env={"HOME":str(home),"PATH":"/nonexistent","TMPDIR":str(tmp)})
