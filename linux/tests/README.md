# Linux integration fixture

Use Go as pinned in go.mod and Python 3.11+ for the lab. From the repository root run `sh linux/tests/stage.sh /path/to/new-stage`. Put a verified Linux Codex CLI named `codex` in that directory. Mount the stage read-only under /run/ctbin as an unprivileged user, with private writable /tmp, no account data and only loopback networking. Run the following inside that isolated environment.

```sh
export HOME=/tmp/ct-home CODEX_HOME=/tmp/ct-home/.codex PATH=/run/ctbin:/usr/bin:/bin
mkdir -p "$CODEX_HOME"
python3 -IB /run/ctbin/lab.py
```

This runs a synthetic local Responses fixture and the real CLI. It never reads a real account, sends a business turn or uses a public relay. Never distribute the staged binaries. Run `sh linux/build.sh` separately for the normal client. Packaging uses Python 3 for dependency notices and deterministic archives. End users need neither Python nor Go.

## What to verify in build 4

- `TestTerminalLanguage` and `TestDeviceLanguages` check locale selection and both translations. The lab verifies English and Chinese QR instructions and status for the same grant.
- `TestDeviceStatus` and `TestStatusControl` cover the temporary label, activity, expiry, permissions and local control socket.
- `TestReadRecovery` supplies synthetic stdio replies. It exercises the first authorized read with an unavailable list, one bounded list retry, malformed and unreadable rows, partial and unchanged revisions, disabled stale actions, recovery without extending the grant, and a genuinely empty list.
- `TestLive` uses a real CLI and local relay. A simulated phone reads the completed result, signs one follow-up and checks the original thread, two successive progress messages and their history, the new result, completion receipt and revocation. The model must receive exactly one follow-up even after a duplicate submission. `TestDefaultFeed` checks read-only defaults.
- Verify the release archive separately with its SHA-256 file. Run `./codetinue --version`, `./codetinue doctor` and `./codetinue status` as a non-root user. Only the controller should match the staged controller byte for byte. The relay helper in the lab uses a test-only build tag.
