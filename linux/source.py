"""Offline Linux build snapshot. Include only the explicitly named inputs."""
import hashlib, pathlib, sys, zipfile
base = pathlib.Path(__file__).resolve().parents[1]
dest = pathlib.Path(sys.argv[1]) if len(sys.argv)>1 else base / "dist/linux"
out = dest / "CodeTinue-0.3.0-linux.4-source.zip"
out.parent.mkdir(parents=True,exist_ok=True)
sources = """
LICENSE go.mod go.sum linux/main_linux.go linux/language.go linux/language_test.go linux/devices.go linux/devices_test.go linux/feed_linux.go linux/rpc_linux.go
linux/feed_linux_test.go linux/live_linux_test.go linux/README.md linux/build.sh
linux/source.py linux/tests/README.md linux/tests/stage.sh linux/tests/lab.py
internal/guidance/guard.go internal/pair/wire.go internal/link/link.go
internal/link/region.go internal/link/localregion.go pilot/live/wire/wire.go
pilot/live/mac/main.go pilot/live/mac/remember.go internal/livegrant/store.go internal/livegrant/file.go
pilot/live/mac/loop.go pilot/live/mac/region.go pilot/live/mac/name.go
scripts/notices.py scripts/tags.py
linux/tests/shared.py
"""
with zipfile.ZipFile(out,"w") as z:
    for name in sources.split():
        path = base/name
        assert not path.is_symlink() and path.resolve().is_relative_to(base)
        data = path.read_bytes()
        info = zipfile.ZipInfo(name)
        info.external_attr = (0o100755 if name.endswith(".sh") else 0o100644) << 16
        z.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED)
out.with_suffix(".zip.sha256").write_text(hashlib.sha256(out.read_bytes()).hexdigest()+"  "+out.name+"\n")
