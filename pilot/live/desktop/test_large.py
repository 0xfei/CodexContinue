"""Run an isolated, image-heavy history through a copy of the packaged runtime."""
import base64, json, os, shutil, subprocess, sys, tempfile, time
from pathlib import Path

def main():
    import library, next_turn
    root=Path.home().resolve()
    assert root.name=="isolated-home" and (root/".large-lab").is_file()
    library.CODEX=root
    cwd=root/"work"
    cwd.mkdir()
    path=root/"sessions"
    path.mkdir()
    tid="a"*36
    turn="b"*36
    path=path/(tid+".jsonl")
    def line(kind,**args):
        return json.dumps(dict(type=kind,payload=args),separators=(",",":")).encode()+b"\n"
    def policy(reviewer="user",ident=turn):
        return line("turn_context",cwd=str(cwd),thread_id=tid,turn_id=ident,approval_policy="on-request",
                    approvals_reviewer=reviewer,sandbox_policy={"type":"read-only"},
                    permission_profile=dict(type="managed",network="restricted",file_system=dict(
                        type="restricted",entries=[dict(path=dict(type="special",value=dict(kind="root")),access="read")])))
    start=line("event_msg",type="task_started",turn_id=turn)
    done=line("event_msg",type="task_complete",turn_id=turn,last_agent_message="done")
    image=base64.b64encode((Path(__file__).parent/"bee.png").read_bytes()).decode()
    item=dict(type="input_image",image_url="data:image/png;base64,"+image)
    def images(f,size):
        block=line("response_item",type="message",role="user",content=[item]*max(1,(1<<20)//len(image)))
        for _ in range(size//len(block)):f.write(block)
        n=size%len(block)
        if n:f.write(b" "*max(0,n-1)+b"\n")
    with path.open("wb") as f:
        images(f,560<<20)
        f.write(start)
        offset=f.tell()
        f.write(policy())
        images(f,95<<20)
        f.write(done)
    assert next(library.events(path,4<<20,contexts=True),None) is None
    cache=next_turn.Profiles()
    def get(verify=False,ident=turn):
        pair=cache.get(path,cwd,tid,ident,verify=verify)
        return pair[0] if pair else None
    begin=time.monotonic()
    assert get()[0]=="user"
    cold=time.monotonic()-begin
    scanned=cache.scanned
    assert 95<<20<=scanned<=96<<20
    begin=time.monotonic()
    for _ in range(100):assert get()[0]=="user"
    hot=time.monotonic()-begin
    assert get(True)[0]=="user" and cache.parses==1 and cache.scanned==scanned
    extra=line("event_msg",type="token_count")
    with path.open("ab") as f:f.write(extra)
    assert get(True)[0]=="user" and cache.parses==1 and cache.scanned==scanned+len(extra)
    print("PASS 655 MiB cold %.1f ms / %.1f MiB, 100 hot %.2f ms, 1 parse, append %d bytes"%
          (cold*1000,scanned/2**20,hot*1000,len(extra)),flush=True)
    # Rewriting the original context and growing the same file must not
    # preserve permission merely because the cached file size increased.
    with path.open("r+b") as f:
        f.seek(offset)
        f.write(policy("nope"))
        f.seek(0,2)
        f.write(extra)
    assert not get(True)
    with path.open("ab") as f:f.write(policy("auto_review")+done)
    assert get()[0]=="auto_review"
    with path.open("ab") as f:f.write(policy("user",tid)+done)
    assert not get(True)
    path.write_bytes(start+policy()+done)
    assert get(True)[0]=="user"
    with path.open("r+b") as f:
        f.seek(len(start))
        f.write(policy("nope"))
    assert not get()
    replacement=root/"new"
    replacement.write_bytes(start+policy()+done)
    os.replace(replacement,path)
    assert get()[0]=="user"
    path.write_bytes(start)
    assert not get()
    with path.open("ab") as f:f.write(policy()+done)
    assert get()[0]=="user"
    assert not get(ident=tid)
    assert not cache.get(path,cwd,"f"*36,turn)
    assert not cache.get(path,root,tid,turn)
    with path.open("ab") as f:f.write(line("event_msg",type="task_started",turn_id=tid))
    assert not get()
    path.write_bytes(start+policy()+b'{"type":"turn_context",')
    assert not get(True)
    path.write_bytes(start+policy()+b'{"type":"turn_context",}\n'+done)
    assert not get(True)
    for n in (0,1,128,511,524287,524288,524289):
        path.write_bytes(start+policy()+b" "*n+b"\n"+done)
        assert next_turn.profile(path,cwd,tid,turn)[0]=="user"
    print("PASS mutation, changed profile, truncation, rotation, directory/thread/turn mismatch, malformed policy and block edges")

if __name__=="__main__":
    if not __debug__:raise RuntimeError("assertions required")
    src=Path(sys.argv[1]).resolve(strict=True)/"Contents"
    with tempfile.TemporaryDirectory(prefix="ct-large-") as work:
        tmp=Path(work)
        home=tmp/"isolated-home"
        home.mkdir()
        (home/".large-lab").touch()
        helpers=tmp/"Helpers"
        helpers.mkdir()
        shutil.copy(src/"Helpers/Service",helpers/"Service")
        res=tmp/"Resources"
        shutil.copytree(src/"Resources",res)
        shutil.copyfile(__file__,res/"service.py")
        subprocess.run([helpers/"Service"],cwd=home,check=True,timeout=60,
                       env={"HOME":str(home),"PATH":"/nonexistent","TMPDIR":str(tmp)})
