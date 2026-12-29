"""Compile the fixed service launcher and package its standard library."""
import subprocess, zipfile
from pathlib import Path

# No pip, interactive tools, SDK paths, third-party wheels or site packages.
LIBS = set("""
__future__ _colorize _compat_pickle _compression _opcode_metadata _py_abc
_pydatetime _pyio _sitebuiltins _threading_local _weakrefset abc argparse ast
base64 bisect bz2 calendar codecs collections concurrent contextlib contextvars
copy copyreg csv dataclasses datetime dis encodings enum fnmatch functools genericpath
gettext glob hashlib heapq hmac importlib inspect io ipaddress json keyword linecache
locale logging lzma math mimetypes ntpath numbers opcode operator os pathlib pickle
posixpath pprint queue quopri random re reprlib secrets selectors shutil signal socket
sqlite3 stat string struct subprocess sysconfig tempfile textwrap threading token
tokenize traceback types typing urllib warnings weakref zipimport
""".split())

def embed(src,contents):
    root=Path(__file__).resolve().parent
    binary=contents/"Helpers/Service"
    resources=contents/"Resources"
    if (src/"Include/patchlevel.h").read_text().find('"3.13.18"')<0:
        raise ValueError("runtime version mismatch")
    subprocess.run(["xcrun","clang","-Os","-target","arm64-apple-macosx26.0",
                    "-I",src,"-I",src/"Include",root/"Runtime.c",src/"libpython3.13.a",
                    src/"Modules/_hacl/libHacl_Hash_SHA2.a","-Wl,-dead_strip",
                    "-framework","CoreFoundation","-lsqlite3","-lz","-o",binary],check=True)
    subprocess.run(["strip","-x",binary],check=True)
    base=src/"Lib"
    with zipfile.ZipFile(resources/"runtime.zip","x",zipfile.ZIP_DEFLATED,compresslevel=9) as archive:
        for item in sorted(base.rglob("*.py")):
            name=item.relative_to(base)
            if name.parts[0].removesuffix(".py") not in LIBS:continue
            if name.parts[0]=="urllib" and name.name not in ("__init__.py","parse.py"):continue
            if name.parts[0]=="concurrent" and name.name=="process.py":continue
            if name.parts[0]=="logging" and name.name!="__init__.py":continue
            archive.write(item,str(name))
    license=(src/"LICENSE").read_text()+"\n\n"+(src/"Doc/license.rst").read_text()
    hacl=(src/"Modules/_hacl/Hacl_Hash_SHA2.c").read_text().split("*/",1)[0]+"*/"
    (resources/"PYTHON-LICENSE.txt").write_text(
        "CPython 3.13.18, https://www.python.org/\n"
        "CodeTinue statically links selected modules and includes a subset of the standard library.\n"
        "The embedded service uses a fixed entry point and isolated paths.\n\n"+license+"\n\n"+hacl+"\n")
