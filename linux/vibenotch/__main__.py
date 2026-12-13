"""Entry point: python3 runs this file when it's given the linux/vibenotch
directory (`python3 linux/vibenotch --vibe-rpc ...`). The app itself is the
vibenotch package next to it; see vibenotch/__init__.py."""

import ctypes
import os
import sys

PROCESS_NAME = b"VibeNotch"  # `vibe-rpc notch` finds the app with pgrep -x VibeNotch


def set_process_name():
    try:
        libc = ctypes.CDLL(None)
        libc.prctl(15, ctypes.c_char_p(PROCESS_NAME), 0, 0, 0)  # PR_SET_NAME
    except (OSError, AttributeError):
        pass


set_process_name()  # before the slow GTK imports, so pgrep sees us right away

# Python puts this directory first on sys.path when it runs it, but not when
# this file is run some other way (e.g. `python3 linux/vibenotch/__main__.py`).
_here = os.path.dirname(os.path.abspath(__file__))
if _here not in sys.path:
    sys.path.insert(0, _here)

from vibenotch.app import main  # noqa: E402

if __name__ == "__main__":
    sys.exit(main())
