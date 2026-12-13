"""Command-line arguments (see the package docstring for usage)."""

import sys

from . import __doc__ as USAGE
from .geometry import EDGES


def parse_args(argv):
    out = {"vibe_rpc": None, "preview": None, "edge": None, "offset": None}
    i = 0
    while i < len(argv):
        a = argv[i]
        nxt = argv[i + 1] if i + 1 < len(argv) else None
        if a == "--vibe-rpc" and nxt is not None:
            out["vibe_rpc"] = nxt
            i += 1
        elif a == "--preview" and nxt is not None:
            out["preview"] = nxt
            i += 1
        elif a == "--edge" and nxt in EDGES:
            out["edge"] = nxt
            i += 1
        elif a == "--offset" and nxt is not None:
            try:
                out["offset"] = min(1.0, max(0.0, float(nxt)))
            except ValueError:
                pass
            i += 1
        elif a in ("-h", "--help"):
            print(USAGE)
            sys.exit(0)
        i += 1
    return out
