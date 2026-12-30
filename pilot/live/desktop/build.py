"""Build the standalone cc-live-4 Mac app with a local ad hoc signature."""
from pathlib import Path
import argparse, os, plistlib, shutil, subprocess, sys, tempfile

HERE=Path(__file__).resolve().parent
LIVE=HERE.parent
ROOT=LIVE.parents[1]
DESK=ROOT

def run(*args,**kw):
    subprocess.run(args,check=True,cwd=ROOT,timeout=240,**kw)

def build(tmp,out,python_src):
    assert 'const Prefix = "cc-live-4:"' in (LIVE/"wire/wire.go").read_text()
    app=tmp/"CodeTinue.app"
    contents=app/"Contents"
    helpers=contents/"Helpers"
    resources=contents/"Resources"
    main=contents/"MacOS/CodeTinue"
    for folder in (helpers,resources,main.parent):folder.mkdir(parents=True)
    agents=contents/"Library/LaunchAgents"
    agents.mkdir(parents=True)
    (agents/"local.codetinue.live.login.plist").write_bytes(plistlib.dumps(dict(
        Label="local.codetinue.live.login",BundleProgram="Contents/MacOS/CodeTinue",
        ProgramArguments=["CodeTinue","--background"],RunAtLoad=True)))
    shutil.copyfile(ROOT/"LICENSE",resources/"LICENSE")
    for name in ("library.py","bridge.py","service.py","live_client.py"):
        shutil.copyfile(HERE/name,resources/name)
    sys.path.insert(0,str(HERE))
    from embed import embed
    embed(python_src,contents)
    brand=tmp/"brand"
    brand.mkdir()
    run("xcrun","swiftc","-module-cache-path",tmp/"modules",ROOT/"scripts/Icon.swift","-o",tmp/"Icon")
    run(tmp/"Icon",brand,brand/"CodeTinue.icns",brand)
    for icon in ("bee.png","bee-white.png","CodeTinue.icns"):
        shutil.copyfile(brand/icon,resources/icon)
    ident="local.codetinue.live"
    (contents/"Info.plist").write_bytes(plistlib.dumps(dict(
        CFBundleExecutable="CodeTinue",CFBundleName="CodeTinue",CFBundleIconFile="CodeTinue.icns",
        CFBundleIdentifier=ident,CFBundlePackageType="APPL",CFBundleVersion="9",CodeTinueVersion="0.3.0",
        CFBundleDevelopmentRegion="en",CFBundleLocalizations=["en","zh-Hans","zh-Hant"],
        CFBundleShortVersionString="0.3.0",LSMinimumSystemVersion="26.0",LSUIElement=True)))
    swift=HERE/"Desktop.swift"
    flags=["xcrun","swiftc","-Osize","-module-cache-path",tmp/"modules","-target","arm64-apple-macosx26.0"]
    run(*flags,"-parse-as-library",swift,"-o",main)
    run(*flags,LIVE/"Media.swift","-o",helpers/"Media")
    run(*flags,"-parse-as-library",LIVE/"MediaSource.swift",LIVE/"Clip.swift","-o",helpers/"Clip")
    tags=subprocess.check_output([sys.executable,DESK/"scripts/tags.py"],cwd=ROOT,text=True).strip()
    host=helpers/"device-host"
    run("go","build","-mod=readonly","-buildvcs=false","-trimpath",tags,"-ldflags=-s -w","-o",host,"./pilot/live/mac")
    with (resources/"THIRD-PARTY-NOTICES.txt").open("w") as notices:
        run(sys.executable,DESK/"scripts/notices.py",host,"--target","./pilot/live/mac","--inventory",tmp/"inventory.json",stdout=notices,env=dict(os.environ,GOFLAGS=tags))
    for path in (*helpers.iterdir(),app):
        run("codesign","-f","--sign","-","--options","runtime",path)
    run("codesign","--verify","--deep","--strict",app)
    run(helpers/"Service","--check",env=dict(HOME=str(tmp),PATH="/nonexistent",PYTHONHOME="/nonexistent",PYTHONPATH="/nonexistent"))
    if not b"cc-live-4:" in host.read_bytes():raise ValueError("live protocol absent")
    dest=out/app.name
    if dest.exists():raise FileExistsError(dest)
    shutil.move(app,dest)
    print("Built",dest)

if __name__=="__main__":
    args=argparse.ArgumentParser()
    args.add_argument("out",type=Path)
    args.add_argument("--python-src",type=Path,required=True)
    options=args.parse_args()
    out=options.out.resolve()
    out.mkdir(parents=True,exist_ok=True)
    with tempfile.TemporaryDirectory(dir=out) as work:build(Path(work),out,options.python_src.resolve(strict=True))
