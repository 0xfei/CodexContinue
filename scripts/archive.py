"""Deterministic local ZIP metadata. Preserve executable bits, reject links."""
from pathlib import Path
import stat
import sys
import zipfile

root = Path(sys.argv[1])
app = root / "CodeTinue.app"
with zipfile.ZipFile(root / sys.argv[2], "x") as archive:
    for path in sorted([app, *app.rglob("*")]):
        mode = path.lstat().st_mode
        name = str(path.relative_to(root))
        if stat.S_ISDIR(mode):
            entry = zipfile.ZipInfo(name + "/")
            entry.external_attr = ((stat.S_IFDIR | 0o755) << 16) | 0x10
            data = b""
        elif stat.S_ISREG(mode):
            entry = zipfile.ZipInfo(name)
            entry.external_attr = (stat.S_IFREG | (0o755 if mode & 0o100 else 0o644)) << 16
            data = path.read_bytes()
        else:
            raise SystemExit("Unsupported package entry: " + name)
        entry.create_system = 3
        if data:
            archive.writestr(entry, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
        else:
            archive.writestr(entry, data)
