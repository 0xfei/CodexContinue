#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export GOOS=linux CGO_ENABLED=0 GOWORK=off GOFLAGS=''
version=$(sed -n 's/^const version = "\(.*\)"$/\1/p' linux/main_linux.go)
[ -n "$version" ]
out=${OUT:-dist/linux}
mkdir -p "$out"
out=$(cd "$out" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# Build only from the Linux allowlist, even in the combined workspace.
if [ -f internal/pair/phone.go ]; then
  python3 -IB linux/source.py "$tmp"
  python3 -IB -m zipfile -e "$tmp/CodeTinue-$version-source.zip" "$tmp/src"
  cd "$tmp/src"
fi
[ "$#" -gt 0 ] || set -- amd64 arm64
for arch do
  case "$arch" in amd64|arm64) ;; *) exit 2 ;; esac
  export GOARCH="$arch"
  name="CodeTinue-$version-$arch"
  dest="$tmp/$name"
  mkdir "$dest"
  export GOFLAGS=''
  go build -mod=readonly -buildvcs=false -trimpath -ldflags='-s -w' -o "$dest/codetinue" ./linux
  python3 -IB -c 'import sys; sys.path.insert(0,"scripts"); from notices import inventory; inventory(sys.argv[1],"./linux")' "$dest/codetinue" > "$dest/THIRD-PARTY-NOTICES.txt"
  GOFLAGS=$(python3 -IB scripts/tags.py)
  export GOFLAGS
  go build -mod=readonly -buildvcs=false -trimpath -ldflags='-s -w' -o "$dest/codetinue-host" ./pilot/live/mac
  python3 -IB scripts/notices.py --target ./pilot/live/mac "$dest/codetinue-host" >> "$dest/THIRD-PARTY-NOTICES.txt"
  cp LICENSE "$dest/LICENSE"
  cp linux/README.md "$dest/README.md"
  python3 -IB - "$tmp" "$name" "$out" <<'PY'
import gzip, hashlib, pathlib, sys, tarfile
tmp, name, out = sys.argv[1:]
archive = pathlib.Path(out)/(name+".tar.gz")
with archive.open("wb") as raw, gzip.GzipFile(filename="", mode="wb", fileobj=raw,mtime=0,compresslevel=6) as gz, tarfile.open(mode="w",fileobj=gz) as tar:
    for path in sorted((pathlib.Path(tmp)/name).iterdir()):
        info = tar.gettarinfo(str(path),arcname=name+"/"+path.name)
        info.uid=info.gid=info.mtime=0
        info.uname=info.gname=""
        info.mode=0o755 if path.name.startswith("codetinue") else 0o644
        with path.open("rb") as src:
            tar.addfile(info,src)
digest=hashlib.sha256(archive.read_bytes()).hexdigest()
archive.with_suffix(".gz.sha256").write_text(f"{digest}  {archive.name}\n")
print(archive,digest)
PY
done
