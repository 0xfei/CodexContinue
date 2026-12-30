"""Inventory the actual Mac host. Retain nested package and resource notices."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess

NOTICE = re.compile(r"(license|licence|copying|notice)([-.][a-z0-9-]+)?(\.(txt|md))?", re.I)


def go(*args):
    return subprocess.check_output(["go", *args], text=True).strip()


def packages(target):
    data = go("list", "-mod=readonly", "-deps", "-json=ImportPath,Dir,Module,EmbedFiles", target)
    decoder = json.JSONDecoder()
    while data:
        entry, end = decoder.raw_decode(data)
        yield entry
        data = data[end:].lstrip()


def track(path, root):
    if not path.is_file() or path.is_symlink() or root not in path.resolve().parents:
        raise SystemExit("Unexpected dependency file")
    return {"path": path.relative_to(root).as_posix(),
            "sha256": hashlib.sha256(path.read_bytes()).hexdigest()}


def inventory(binary, target="./pilot/live/mac"):
    modules = {}
    roots = {}
    folders = {}
    for pkg in packages(target):
        module = pkg.get("Module")
        if not module or module.get("Main"):
            continue
        if module.get("Replace"):
            raise SystemExit("Local replacement is not a distribution input")
        key = module["Path"] + " " + module["Version"]
        root = roots[key] = Path(module["Dir"]).resolve()
        folder = Path(pkg["Dir"]).resolve()
        item = modules.setdefault(key, {"packages": [], "resources": [], "notices": []})
        item["packages"].append(pkg["ImportPath"])
        locations = [folder]
        for relative in pkg.get("EmbedFiles") or []:
            resource = folder / relative
            item["resources"].append(track(resource, root))
            locations.append(resource.parent)
        for location in locations:
            if location != root and root not in location.parents:
                raise SystemExit("Unexpected package location")
            while True:
                folders.setdefault(key, set()).add(location)
                if location == root:
                    break
                location = location.parent
    info = go("version", "-m", binary)
    linked = {" ".join(line.split()[1:3]) for line in info.splitlines() if line.strip().startswith("dep\t")}
    if linked != set(modules) or "localtest" in info or "=>" in info:
        raise SystemExit("Unexpected module list, build tag or local replacement")
    roots["Go"] = Path(go("env", "GOROOT")).resolve()
    folders["Go"] = {roots["Go"]}
    modules["Go"] = {"version": go("env", "GOVERSION"), "notices": []}
    for key, item in sorted(modules.items()):
        root = roots[key]
        seen = set()
        print(key, end="\n\n")
        for folder in sorted(folders[key]):
            for path in sorted(folder.iterdir()):
                if not NOTICE.fullmatch(path.name) or path.suffix.lower() in {".go", ".py", ".sh"}:
                    continue
                record = track(path, root)
                item["notices"].append(record)
                text = path.read_text().strip()
                if not text:
                    raise SystemExit("Empty notice for " + key)
                if text not in seen:
                    if folder != root:
                        print(record["path"], end="\n\n")
                    print(text, end="\n\n")
                    seen.add(text)
            if folder == root and not seen:
                raise SystemExit("Missing root license for " + key)
        if "packages" in item:
            item["packages"].sort()
            item["resources"].sort(key=lambda x: x["path"])
    return modules


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("binary", type=Path)
    parser.add_argument("--inventory", type=Path)
    parser.add_argument("--target", choices=("./linux","./pilot/live/mac"),default="./pilot/live/mac")
    args = parser.parse_args()
    entries = inventory(args.binary,args.target)
    if args.inventory:
        args.inventory.write_text(json.dumps(entries, sort_keys=True, indent=2) + "\n")
