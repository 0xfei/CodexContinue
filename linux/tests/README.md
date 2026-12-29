# Linux integration fixture

Use Go as pinned in go.mod and Python 3.11+ for the lab. From the repository root run `sh linux/tests/stage.sh /path/to/new-stage`. Put a verified Linux Codex CLI named `codex` in that directory. Mount the stage read-only under /run/ctbin as an unprivileged user, with private writable /tmp, no account data and only loopback networking. Run the following inside that isolated environment.

```sh
export HOME=/tmp/ct-home CODEX_HOME=/tmp/ct-home/.codex PATH=/run/ctbin:/usr/bin:/bin
mkdir -p "$CODEX_HOME"
python3 -IB /run/ctbin/lab.py
```

This runs a synthetic local Responses fixture and the real CLI. It never reads a real account, sends a business turn or uses a public relay. Never distribute the staged binaries. Run `sh linux/build.sh` separately for the normal client. Packaging uses Python 3 for dependency notices and deterministic archives. End users need neither Python nor Go.
