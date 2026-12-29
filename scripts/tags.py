"""Use the pinned Tailcat distribution profile, retaining connection features."""
from pathlib import Path
import re
import subprocess

root = subprocess.check_output(
    ["go", "list", "-mod=readonly", "-f", "{{.Dir}}", "github.com/tailscale/tailcat"],
    text=True).strip()
tags = set((Path(root) / "build-tags.txt").read_text().strip().split(","))
if not tags or not all(re.fullmatch(r"ts_omit_[a-z0-9_]+", t) for t in tags):
    raise SystemExit("Unexpected Tailcat release profile")
tags -= {"ts_omit_dns", "ts_omit_dnsresolvecache", "ts_omit_outboundproxy", "ts_omit_portmapper"}
tags.add("ts_omit_ssh")
print("-tags=" + ",".join(sorted(tags)))
