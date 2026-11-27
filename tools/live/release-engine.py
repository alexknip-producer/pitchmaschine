"""Build the versioned Windows DLL and pinned manifest before tagging a release.
Run: python tools/live/release-engine.py live-v0.2.0 (Zig 0.13 on PATH).
Commit both generated files and create a stable GitHub release at that commit.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
import tempfile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("tag")
parser.add_argument("--zig", default="zig")
args = parser.parse_args()
if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]{0,100}", args.tag):
    parser.error("invalid release tag")
live = Path(__file__).resolve().parent
release = live / "release"
release.mkdir(exist_ok=True)
with tempfile.TemporaryDirectory(dir=release) as tmp:
    dll = Path(tmp) / "pitch-engine-win64.dll"
    subprocess.run([args.zig, "cc", "-target", "x86_64-windows-gnu", "-O2", "-s",
                    "-shared", "-Iengine", "tools/live/module.c", "engine/px_dsp.c",
                    "-o", str(dll)], cwd=live.parents[1], check=True)
    data = dll.read_bytes()
    manifest = dict(Tag=args.tag, ABI=1, SHA256=hashlib.sha256(data).hexdigest(), Size=len(data))
    dll.replace(release / dll.name)
    (release / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
