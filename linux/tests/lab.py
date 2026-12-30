"""Linux-only isolated integration fixture. No real account, external model or device."""
import json
import os
from pathlib import Path
import pty
import select
import shutil
import subprocess
import sys
import termios
import time
sys.path.insert(0, str(Path(__file__).resolve().parent))
from shared import lab, Model

if not __debug__ or os.geteuid() == 0 or set(os.listdir("/sys/class/net")) != {"lo"}:
    raise SystemExit("Requires unprivileged user inside a loopback-only namespace")

bin_dir = Path(__file__).resolve().parent
cli = bin_dir / "codetinue"

class Progress:
    def write(self, data):
        if b"event: response.output_item.done" in data and b"LINUX DONE" in data:
            for n, text in enumerate(("WORKING", "CHECKING")):
                item = dict(type="message", id=f"progress{n}", phase="commentary", role="assistant",
                            content=[dict(type="output_text", text=text)])
                event = json.dumps(dict(type="response.output_item.done", item=item))
                self.out.write(f"event: response.output_item.done\ndata: {event}\n\n".encode())
                self.out.flush()
                time.sleep(1.5)
        self.out.write(data)

original = Model.do_POST
def with_progress(self):
    writer = Progress()
    writer.out = self.wfile
    self.wfile = writer
    try:
        original(self)
    finally:
        self.wfile = writer.out
Model.do_POST = with_progress

with lab(private=True) as s:
    work = s.root/"work"
    env = dict(s.env, CT_ISOLATED_FIXTURE="1", PATH=os.environ["PATH"])
    def run(*args, lang="zh_CN.UTF-8"):
        return subprocess.check_output([cli, *args], cwd=work, env=dict(env,LC_ALL=lang), timeout=10)
    assert "Codex CLI" in run("doctor").decode()
    assert "Found the Codex CLI" in run("doctor",lang="C").decode()
    assert "Show authorized devices" in run("--help",lang="en_US.UTF-8").decode()
    assert "查看已授权设备" in run("--help").decode()
    child = subprocess.run([cli, "pair", "--project", "."], cwd=work, env=env, capture_output=True)
    assert child.returncode and not child.stdout
    for lang, prompt in (("en_US.UTF-8", "Scan with CodeTinue"), ("zh_CN.UTF-8", "用 CodeTinue 扫码")):
        master, slave = pty.openpty()
        termios.tcsetwinsize(slave, (100, 180))
        with subprocess.Popen([cli,"pair","--project","."],cwd=work,env=dict(env,LC_ALL=lang),stdin=slave,stdout=slave,stderr=slave) as proc:
            try:
                output = b""
                until = time.monotonic()+15
                while time.monotonic()<until and proc.poll() is None:
                    if select.select([master],[],[],.25)[0]:
                        output += os.read(master,65536)
                        if output.count(b"\x1b[30;107m")>20:
                            break
                assert b"\x1b[30;107m" in output and b"cc-live-4:" not in output, "missing QR"
                assert prompt.encode() in output, "wrong language for QR instructions"
                assert "等待配对" in run("status").decode()
                assert "Waiting to pair" in run("status",lang="en_US.UTF-8").decode()
                assert "Stop request sent" in run("revoke",lang="en_US.UTF-8").decode()
                assert proc.wait(timeout=5)==0
                assert "没有共享" in run("status").decode()
                assert "No active sharing" in run("status",lang="C").decode()
            finally:
                if proc.poll() is None:
                    proc.kill()
                os.close(slave)
                os.close(master)
    print("PASS English and Chinese terminal QR and status, non-tty refusal, status and local revoke",flush=True)
    s.actions.put("LINUX READY")
    s.desktop.finish(s.tid,s.desktop.start(s.tid,"ORIGINAL_LINUX_CONTEXT"))
    s.desktop.close()
    s.actions.put("EXEC RESULT")
    child=subprocess.run([shutil.which("codex"),"exec","--skip-git-repo-check","--sandbox","read-only","--json","BATCH_ONLY"],cwd=work,env=env,stdin=subprocess.DEVNULL,capture_output=True,timeout=35)
    assert child.returncode==0 and len(s.requests)==2, child.returncode
    s.actions.put("LINUX DONE")
    subprocess.run([bin_dir/"check","-test.v","-test.timeout=55s"],env=env,cwd=work,timeout=60,check=True)
    assert len(s.requests)==3
    last=str(s.requests[-1]["input"])
    assert all(x in last for x in ["ORIGINAL_LINUX_CONTEXT","LINUX READY","FOLLOWUP_LINUX"])
    assert "BATCH_ONLY" not in last
    print("PASS same context, exactly one follow-up, no cross-thread input")
