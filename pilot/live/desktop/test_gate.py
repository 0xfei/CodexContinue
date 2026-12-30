"""Run the Mac host tests against the same Go overlay as the app."""
from pathlib import Path
import sys
import tempfile

sys.path.insert(0, str(Path(__file__).resolve().parent))
from build import mac_overlay, run

if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        overlay = mac_overlay(Path(tmp))
        run("go", "test", "-race", "-tags", "localtest,queuev5,macoverlay", overlay,
            "./pilot/live/mac", "./internal/guidance", "./internal/livegrant")
