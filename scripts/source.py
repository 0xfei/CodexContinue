"""Package the independent desktop sources only. Run from the desktop root."""
from pathlib import Path
import argparse
import hashlib
import json
import os
import re
import stat
import zipfile

root = Path(__file__).resolve().parents[1]
os.chdir(root)
allow = """
.gitignore README.md BUILD.md PRIVACY.md SECURITY.md CONTRIBUTING.md RELEASING.md go.mod go.sum
host/main.go host/install.go host/lifecycle.go host/install_test.go
host/region.go host/region_test.go host/server.go
internal/link/link.go internal/link/link_test.go internal/link/region.go
internal/tasks/list.go internal/tasks/list_test.go
mac/Manager.swift mac/Pair.swift
marketplace/.agents/plugins/marketplace.json
marketplace/plugins/codetinue/.codex-plugin/plugin.json
marketplace/plugins/codetinue/.mcp.json
scripts/build-mac.sh scripts/Icon.swift scripts/notices.py scripts/tags.py
scripts/verify.py scripts/source.py scripts/check-service.py scripts/archive.py
""".split()
bad = re.compile(rb"/Users/|/private/var/|BEGIN [A-Z ]*PRIVATE KEY|cc-read-[12]:\{|[\w.]+@[\w.-]+\.[a-z]{2,}")
version = json.loads(Path("marketplace/plugins/codetinue/.codex-plugin/plugin.json").read_text())["version"]
if not re.fullmatch(r"\d+\.\d+\.\d+-alpha\.\d+", version):
    raise SystemExit("Unexpected version")
parser = argparse.ArgumentParser()
parser.add_argument("--output-dir", type=Path, default=Path("dist"))
out = parser.parse_args().output_dir.resolve()
out.mkdir(exist_ok=True)
archive = out / f"CodeTinue-{version}-desktop-source-local.zip"
inputs = {}
for name in sorted(allow):
    f = Path(name)
    if not f.is_file() or f.stat().st_nlink != 1 or any(p.is_symlink() for p in [f, *f.parents]):
        raise SystemExit("Expected a standalone file: "+name)
    data = f.read_bytes()
    data.decode("utf-8")
    if bad.search(data) and name not in {"scripts/source.py", "scripts/verify.py"}:
        raise SystemExit("Review local data in "+name)
    inputs[name] = data
with zipfile.ZipFile(archive, "w", compression=zipfile.ZIP_DEFLATED) as z:
    for name, data in inputs.items():
        item = zipfile.ZipInfo("desktop/"+name)
        item.create_system = 3
        item.external_attr = (stat.S_IFREG | (0o755 if name.endswith(".sh") else 0o644)) << 16
        z.writestr(item, data, compress_type=zipfile.ZIP_DEFLATED)
with zipfile.ZipFile(archive) as z:
    if {n: z.read("desktop/"+n) for n in inputs} != inputs or len(z.namelist()) != len(allow):
        raise SystemExit("Source archive mismatch")
archive.with_suffix(".zip.sha256").write_text(hashlib.sha256(archive.read_bytes()).hexdigest()+"  "+archive.name+"\n")
print(archive, len(inputs), "files")
