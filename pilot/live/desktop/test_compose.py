"""Test the bundled compose modules with synthetic data and an isolated home."""
from pathlib import Path
import base64, json, os, shutil, subprocess, sys, tempfile

def main():
    import compose, bridge, next_turn
    home=Path.home()
    assert home.name=="isolated-home" and (home/".compose-lab").is_file()
    class Catalog:
        def call(self,method,**params):
            assert method=="model/list" and params["includeHidden"] is False
            return dict(data=[dict(model="catalog-fixture",displayName="Catalog fixture",
                supportedReasoningEfforts=[dict(reasoningEffort="high",description="High")],
                defaultReasoningEffort="high",inputModalities=["text","image"])],nextCursor=None)
    client=Catalog()
    assert compose.selection(client,{})=={}
    assert compose.selection(client,dict(Model="catalog-fixture",Effort="high"))==dict(model="catalog-fixture",effort="high")
    for bad in (dict(Model="unavailable"),dict(Effort="high"),dict(Model="catalog-fixture",Effort="unavailable")):
        try:compose.selection(client,bad)
        except ValueError:pass
        else:raise AssertionError("unavailable selection accepted")
    pictures=[base64.b64encode(x).decode() for x in (b"first",b"second",b"third",b"fourth")]
    event=dict(Text="ordered request",Photos=pictures)
    inputs=bridge.Bridge.inputs(event)
    assert [p["type"] for p in inputs]==["text"]+["image"]*4
    assert [p["url"].partition(",")[2] for p in inputs[1:]]==pictures
    q=next_turn.NativeQueue(None)
    q.text=next_turn.digest(event["Text"]);q.images=[next_turn.digest(x) for x in pictures]
    item=dict(type="message",role="user",content=[dict(type="input_text",text=event["Text"])]+[
        dict(type="input_image",image_url="data:image/jpeg;base64,"+x) for x in pictures])
    assert q.matches(item)
    item["content"][1:]=reversed(item["content"][1:])
    assert not q.matches(item)
    print("PASS bundled catalog validation, inheritance, effort, ordered four-image inputs and receipt mismatch")

if __name__=="__main__":
    if not __debug__:raise RuntimeError("assertions required")
    src=Path(sys.argv[1]).resolve(strict=True)/"Contents"
    with tempfile.TemporaryDirectory(prefix="ct-compose-") as folder:
        root=Path(folder);home=root/"isolated-home";home.mkdir();(home/".compose-lab").touch()
        helpers=root/"Helpers";helpers.mkdir()
        shutil.copyfile(src/"Helpers/Service",helpers/"Service");(helpers/"Service").chmod(0o755)
        resources=root/"Resources";shutil.copytree(src/"Resources",resources)
        (resources/"service.py").rename(resources/"packaged.py")
        shutil.copyfile(__file__,resources/"service.py")
        subprocess.run([helpers/"Service"],cwd=home,env=dict(HOME=str(home),PATH="/nonexistent",TMPDIR=str(root)),check=True,timeout=30)
