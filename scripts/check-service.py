"""Exercise only local control and disable. No launchd, binding or network."""
from pathlib import Path
import json
import socket
import subprocess
import sys
import tempfile
import time

binary = Path(sys.argv[1]).resolve(strict=True)
with tempfile.TemporaryDirectory(dir="/private/tmp") as d:
    user = Path(d)
    env = dict(HOME=d, CODEX_HOME=d+"/codex", PATH="/usr/bin:/bin")
    (user/"codex").mkdir()
    config = user/"codex/config.toml"
    config.write_text('[plugins."codetinue@codetinue-local"]\nenabled = true\n')
    state = user/"Library/Application Support/CodeTinue"
    state.mkdir(parents=True)
    version = subprocess.check_output([binary, "version"], env=env, cwd=d, text=True).strip()
    (state/"install.json").write_text(json.dumps(dict(Home=env["CODEX_HOME"], Version=version)))
    endpoint = state/"control.sock"
    p = subprocess.Popen([binary, "serve"], env=env, cwd=d)
    try:
        for _ in range(50):
            if endpoint.exists() or p.poll() is not None:
                break
            time.sleep(0.1)
        with socket.socket(socket.AF_UNIX) as s:
            s.settimeout(2)
            s.connect(str(endpoint))
            s.sendall(b"version\n")
            if s.makefile("rb").read() != version.encode():
                raise SystemExit("Unexpected service version")
        config.write_text(config.read_text().replace("true", "false"))
        if p.wait(timeout=6) != 0 or endpoint.exists():
            raise SystemExit("Service did not shut down cleanly")
        print("Isolated local service", version, "responded and stopped on disable")
    finally:
        if p.poll() is None:
            p.kill()
            p.wait()
