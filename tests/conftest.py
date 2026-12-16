import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[1]
for p in (ROOT / "viewer", ROOT / "examples"):
    if str(p) not in sys.path:
        sys.path.insert(0, str(p))