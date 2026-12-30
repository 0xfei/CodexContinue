"""Render desktop states offscreen. No NSApplication.run or backend invocation."""
from pathlib import Path
import sys,tempfile,plistlib
sys.path.insert(0,str(Path(__file__).resolve().parent))
from build import HERE,ROOT,run
out=Path(sys.argv[1]).resolve()
out.mkdir(parents=True,exist_ok=True)
with tempfile.TemporaryDirectory() as folder:
    tmp=Path(folder)
    code=(HERE/"Desktop.swift").read_text()
    preview=tmp/"Render.swift"
    # Expose the initial expansion state to the isolated renderer only.
    code=code[:code.index('@main private enum Desktop')].replace('@State private var expanded = false','@State var expanded = false')
    # No activation, ordering, status item or backend in this preview.
    code=code[:code.index("    @objc func reopen()")]+"    @objc func reopen() {}\n"+code[code.index("    func show(_ step:Step"):]
    assert "orderFrontRegardless" not in code and "app.activate(" not in code and "makeKeyAndOrderFront" not in code
    code=code.replace("        card.resize=", "        if previewExpanded {card=FirstPairCard(step:step,value:value,qr:image,action:{_ in},expanded:true)}\n        card.resize=")
    code=code.replace("if let existing=w.contentViewController as?", "if !previewExpanded,let existing=w.contentViewController as?")
    preview.write_text(code+(HERE/"Render.swift").read_text())
    contents=tmp/"Preview.app/Contents"
    assets=contents/"Resources"
    exe=contents/"MacOS/Preview"
    assets.mkdir(parents=True)
    exe.parent.mkdir()
    run("xcrun","swiftc","-module-cache-path",tmp/"modules",ROOT/"scripts/Icon.swift","-o",tmp/"Icon")
    run(tmp/"Icon",assets,assets/"CodeTinue.icns",assets)
    (contents/"Info.plist").write_bytes(plistlib.dumps(dict(CFBundleExecutable="Preview",CFBundleIdentifier="local.codetinue.offscreen",CFBundlePackageType="APPL",LSUIElement=True,
        CFBundleDevelopmentRegion="en",CFBundleLocalizations=["en","zh-Hans","zh-Hant"])))
    run("xcrun","swiftc","-module-cache-path",tmp/"modules","-parse-as-library",preview,"-o",exe)
    # Supply per-process language preferences only. Do not change system defaults.
    if len(sys.argv)==2:
        run(exe,out)
    for lang in sys.argv[2:]:
        if lang not in ("en","zh-Hans","zh-Hant","fr"):raise ValueError(lang)
        folder=out/lang
        folder.mkdir(exist_ok=True)
        run(exe,folder,"-AppleLanguages",f'("{lang}")',"-ExpectUI","zh" if lang.startswith("zh") else "en")
