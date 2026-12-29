#!/bin/sh
# Build-only. The resulting static library never installs into a system prefix.
set -eu
cd "$1"
echo 'abb0102e6d4ae027509bcb82327d9dd85515b44a3ba8ad538cfc5e9847029f68  python.tar.xz' | shasum -a 256 -c -
if [ ! -d Python-3.13.18 ]; then tar xf python.tar.xz; fi
cd Python-3.13.18
export MACOSX_DEPLOYMENT_TARGET=26.0
export CFLAGS="-Os -g0 -ffile-prefix-map=$PWD=/CPython"
export SDKROOT="$(xcrun --sdk macosx --show-sdk-path)"
python3 -IB - <<'PY'
import pathlib,re
mods=set('array _bisect _contextvars _heapq _json _opcode _pickle _queue _random _struct _datetime math _statistics unicodedata fcntl _posixsubprocess select _socket _sqlite3 _sha1 _sha2 _sha3 _md5 _blake2 binascii zlib grp mmap resource _csv'.split())
with open('Modules/Setup.local','w') as f:
    print('*static*',file=f)
    for line in pathlib.Path('Modules/Setup.stdlib.in').read_text().splitlines():
        m=re.match(r'@MODULE_\w+_TRUE@(\w+) ',line)
        if m and m[1] in mods:
            print(line.split('@',2)[2], file=f)
            mods.remove(m[1])
    if mods: raise SystemExit(str(mods))
PY
./configure --prefix=/CodeTinue --without-ensurepip --disable-test-modules --disable-shared
make -j6 libpython3.13.a Modules/_hacl/libHacl_Hash_SHA2.a
