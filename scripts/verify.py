"""Validate a local package by unpacking it in a fresh, non-production home."""
import json
import os
from pathlib import Path
import plistlib
import stat
import subprocess
import sys
import tempfile
import zipfile

archive, version = sys.argv[1:]
app = "CodeTinue.app"
base = app + "/Contents/"
market = base + "Resources/marketplace/"
plugin = market + "plugins/codetinue/"
helpers = base + "Helpers/"
files = {base+"Resources/README.txt", base+"Info.plist", base+"_CodeSignature/CodeResources",
         base+"MacOS/CodeTinue", base+"Resources/CodeTinue.icns",
         market+".agents/plugins/marketplace.json", helpers+"continue", helpers+"Pair"}
files.update(plugin+p for p in (".codex-plugin/plugin.json", ".mcp.json", "assets/icon.png",
                                "THIRD-PARTY-NOTICES.txt"))
directories = {str(p)+"/" for f in files for p in Path(f).parents if p != Path(".")}

def require(condition, message):
    if not condition:
        raise SystemExit(message)

with zipfile.ZipFile(archive) as z:
    names = z.namelist()
    require(len(names) == len(set(names)), "Duplicate entry")
    require(set(names) == files | directories, "Unexpected entries: "+repr(set(names) ^ (files | directories)))
    for entry in z.infolist():
        mode = entry.external_attr >> 16
        require(stat.S_ISDIR(mode) if entry.is_dir() else stat.S_ISREG(mode), entry.filename)
        if not entry.is_dir():
            data = z.read(entry)
            require(not any(x in data for x in (b"/Users/", b"/private/tmp/", b"CC_LOCAL_REGION",
                                                  b"BEGIN PRIVATE KEY", b"BEGIN RSA PRIVATE KEY")), entry.filename)
    meta = json.loads(z.read(plugin+".codex-plugin/plugin.json"))
    require(meta["version"] == version and meta["name"] == "codetinue", "Plugin identity")
    require(plistlib.loads(z.read(base+"Info.plist"))["CodeTinueVersion"] == version, "App version")
    listing = json.loads(z.read(market+".agents/plugins/marketplace.json"))
    require(listing["name"] == "codetinue-local" and len(listing["plugins"]) == 1 and
            listing["plugins"][0]["source"] == {"source":"local", "path":"./plugins/codetinue"}, "Source")
    config = json.loads(z.read(plugin+".mcp.json"))
    require(config == {"mcpServers":{"codetinue":{"command":"/usr/bin/env","args":["./bin/continue","mcp"],"cwd":"."}}}, "MCP")
    notices = z.read(plugin+"THIRD-PARTY-NOTICES.txt")
    require(b"The Snappy-Go Authors" in notices and b"Copyright (c) 2016 Caleb Spare" in notices,
            "Review nested compression library licenses")
    require(b"package tailscaleroot" not in z.read(plugin+"THIRD-PARTY-NOTICES.txt"), "Unexpected test source")

with tempfile.TemporaryDirectory(prefix="codetinue-check-") as temp:
    root = Path(temp)
    env = dict(HOME=temp, CODEX_HOME=str(root/"codex"), PATH="/usr/bin:/bin")
    subprocess.run(["/usr/bin/ditto", "-x", "-k", archive, temp], check=True, env=env)
    for f in [app, helpers+"continue", helpers+"Pair"]:
        subprocess.run(["/usr/bin/codesign", "--verify", "--deep", "--strict", root/f], check=True, env=env)
        info = subprocess.run(["/usr/bin/codesign", "-dvv", root/f], check=True, text=True, capture_output=True).stderr
        require(any("runtime" in line and "flags=" in line for line in info.splitlines()), "Hardened runtime missing: "+f)
    for f in [base+"MacOS/CodeTinue",helpers+"continue",helpers+"Pair"]:
        require(os.access(root/f, os.X_OK), f)
        libraries = subprocess.check_output(["/usr/bin/otool", "-L", root/f], text=True).splitlines()[1:]
        require(libraries and all(line.strip().startswith(("/System/Library/", "/usr/lib/"))
                                  for line in libraries), "Non-system runtime library in " + f)
    requests = [{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}},
                {"jsonrpc":"2.0","id":2,"method":"tools/list"}]
    result = subprocess.run([root/helpers/"continue", "mcp"], cwd=root/plugin, env=env, check=True,
                            input="".join(json.dumps(r)+"\n" for r in requests),
                            text=True, capture_output=True, timeout=10)
    init, tools = map(json.loads, result.stdout.splitlines())
    require(init["result"]["serverInfo"]["version"] == version and tools["result"]["tools"] == [], "MCP response")
print("Local package, signed components and isolated MCP verified:", version)
print("ZIP bytes:", Path(archive).stat().st_size)
