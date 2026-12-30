"""Run in an isolated copy of the Mac service. No phone or real Codex directory."""
import contextlib
import datetime
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import time

def main():
    import library
    from bridge import Bridge
    root=Path.home().resolve()
    assert root.name=="isolated-home" and (root/".index-lab").is_file()
    db=root/"state_5.sqlite"
    library.CODEX=root
    sessions=root/"sessions"
    sessions.mkdir()
    log=sessions/("a"*36+".jsonl")
    log.write_text(json.dumps(dict(type="event_msg",timestamp="2026-01-01T00:00:00Z",
        payload=dict(type="task_started",turn_id="fixture",started_at=100)))+"\n")
    with contextlib.closing(sqlite3.connect(root/"seed")) as seed:
        assert seed.execute("PRAGMA journal_mode=WAL").fetchone()[0]=="wal"
        seed.execute("CREATE TABLE threads(id,rollout_path,cwd,name,first_user_message,archived,source,updated_at)")
        seed.execute("INSERT INTO threads VALUES(?,?,?,?,?,0,'vscode',?)",("a"*36,str(log),str(root),"FIRST","private",time.time()))
        seed.commit()
        assert seed.execute("PRAGMA wal_checkpoint(TRUNCATE)").fetchone()[0]==0
    shutil.copyfile(root/"seed",db)
    with contextlib.closing(Bridge(root,connect=None)) as bridge:
        def request(op="read",**fields):
            return bridge.event(dict(Op=op,**fields))
        def read(title=None):
            result=request()
            assert result["Status"]=="ok",result["Status"]
            view=result["View"]
            assert [r["Title"] for r in view["Rows"]]==([title] if title else [])
            return view["revision"]
        wal,shm=[Path(str(db)+s) for s in ("-wal","-shm")]
        stamp=library.file_version(db)
        assert request("initial")["Status"]=="ok"
        v=read("FIRST")
        assert not wal.exists() and not shm.exists() and library.file_version(db)==stamp
        print("PASS missing WAL+SHM, no writes on source")
        for partial in (wal,shm,Path(str(db)+"-journal")):
            print("Checking",partial.suffix,flush=True)
            partial.touch()
            try:
                shell=request("initial")
                assert shell["Status"]=="ok" and shell["View"]["Mode"]=="readFailed"
                assert not shell["View"]["Rows"] and not shell["View"]["CanEdit"] and shell["View"]["Until"]>library.millis()
                assert request()=={"Status":"readFailed"}
                assert bridge.lib.rows[0]["Title"]=="FIRST"
                assert request("submit",ID="blocked",Revision=v,Kind="text",Text="fixture",Expires=library.millis()+5000)=={"Status":"expired"}
                assert not bridge.db.execute("SELECT * FROM claims").fetchall()
            finally:partial.unlink()
            after=read("FIRST")
            assert after!=v
            v=after
        print("PASS partial sidecars, no stale snapshot or write, same grant recovered")
        db.chmod(0)
        try:assert request()=={"Status":"readFailed"}
        finally:db.chmod(0o600)
        read("FIRST")
        with contextlib.closing(sqlite3.connect(db)) as writer:
            writer.execute("UPDATE threads SET name='COMMITTED'")
            writer.commit()
            assert wal.stat().st_size>0
            read("COMMITTED")
            baseline=read("COMMITTED")
            broken=sessions/("b"*36+".jsonl")
            broken.write_text("{invalid JSON}\n")
            for idx,bad in enumerate((None,"bad\0path",str(broken),str(sessions/"absent"),str(root/"forbidden"))):
                writer.execute("INSERT INTO threads VALUES(?,?,?,?,?,0,'vscode',?)",("b"*36,bad,str(root),"BAD","private",time.time()))
                writer.commit()
                partial=request("initial")["View"]
                assert partial["Mode"]=="partial" and partial["revision"]!=baseline
                assert [r["Title"] for r in partial["Rows"]]==["COMMITTED"]
                assert read("COMMITTED")==partial["revision"]
                writer.execute("DELETE FROM threads WHERE name='BAD'")
                writer.commit()
                baseline=read("COMMITTED")
                assert baseline!=partial["revision"]
            writer.execute("UPDATE threads SET rollout_path=NULL")
            writer.commit()
            assert request()=={"Status":"readFailed"}
            writer.execute("UPDATE threads SET rollout_path=?",(str(log),))
            writer.commit()
            assert read("COMMITTED")!=baseline
            print("PASS NULL, NUL, malformed JSON, missing or invalid rollout, partial revision and full recovery")
            writer.execute("UPDATE threads SET name='PENDING'")
            bridge.lib.refresh(True)
            read("COMMITTED")
            writer.rollback()
            # The legacy response must stay a list even for a formatted result.
            project=root/"project"
            project.mkdir()
            writer.execute("UPDATE threads SET cwd=?",(str(project),))
            writer.commit()
            (project/"sample.png").write_bytes(b"fixture")
            url="https://example.org/review?ref=private"
            body=f"### Result\n**Ready** [Review]({url})\n![Image](sample.png)\n|A|B|\n|---|---|\n|1|2|"
            draft="请检查文档中的示例。"
            body+="\n**你可以直接将下面这句话发给开发会话。**\n\n> "+draft
            body+="\n\n\ue200visualize\ue202{path: hidden.png}\ue201"
            with log.open("a") as out:
                print(json.dumps(dict(type="event_msg",timestamp=datetime.datetime.now(datetime.timezone.utc).isoformat(),
                    payload=dict(type="task_complete",turn_id="fixture",last_agent_message=body))),file=out)
            bridge.lib.refresh(True)
            row=request()["View"]["Rows"][0]
            assert row["Suggestion"]==draft
            assert library.suggestion("历史消息\n> "+draft)==""
            assert library.suggestion("下一步：\n> 查看 /Users/example/private")==""
            ref=row["revision"]
            files=json.loads(request("files",ID=ref)["Body"])
            doc=json.loads(request("files",ID=ref,Value="markdown-1")["Body"])
            assert [f["Name"] for f in files]==["sample.png"] and doc["Files"]==files
            md=doc["Markdown"]
            assert all(x not in md for x in ("visualize","hidden.png","\ue200","\ue201","\ue202"))
            print("PASS explicit handoff suggestion and hidden annotations")
            assert "### Result\n**Ready**" in md and md.index("ct-file:"+files[0]["ID"])<md.index("|---|---|")
            link,=doc["Links"]
            assert "ct-web://"+link in md and "ref=private" not in md
            assert request("source",ID=link)["Body"]==url
            writer.execute("DELETE FROM threads")
            writer.commit()
            bridge.lib.refresh(True)
            read()
            assert request("source",ID=link)["Status"]=="expired"
            print("PASS formatted result, media order, legacy file list and link expiry")
        print("PASS permissions, committed WAL, no dirty read, genuine empty feed")
        db.rename(root/"offline")
        start=time.monotonic()
        assert request()=={"Status":"readFailed"} and time.monotonic()-start<2
        (root/"offline").rename(db)
        read()
        with contextlib.closing(sqlite3.connect(db)) as locked:
            locked.execute("PRAGMA journal_mode=DELETE")
            locked.execute("BEGIN EXCLUSIVE")
            assert request()=={"Status":"readFailed"}
            locked.rollback()
            read()
            locked.execute("DROP TABLE threads")
            assert request()=={"Status":"readFailed"}
        print("PASS bounded missing database, lock recovery, incompatible schema")

if __name__=="__main__":
    if not __debug__:raise RuntimeError("assertions required")
    src=Path(sys.argv[1]).resolve(strict=True)/"Contents"
    with tempfile.TemporaryDirectory(prefix="ct-index-lab-") as work:
        tmp=Path(work)
        home=tmp/"isolated-home"
        home.mkdir()
        (home/".index-lab").touch()
        helpers=tmp/"Helpers"
        helpers.mkdir()
        shutil.copy(src/"Helpers/Service",helpers/"Service")
        shutil.copytree(src/"Resources",tmp/"Resources")
        shutil.copyfile(__file__,tmp/"Resources/service.py")
        subprocess.run([helpers/"Service"],cwd=home,check=True,timeout=30,
                       env={"HOME":str(home),"PATH":"/nonexistent","TMPDIR":str(tmp)})
