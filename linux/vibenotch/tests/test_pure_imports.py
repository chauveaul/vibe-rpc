"""The GTK-free modules must stay GTK-free: CI (and anyone without PyGObject)
runs these tests, and the views can be restyled without touching them."""

import importlib
import subprocess
import sys

from conftest import APP_DIR

PURE = ["cli", "geometry", "palette", "theme", "labels", "alerts", "spring", "system", "feed", "compositor"]


def test_pure_modules_import_without_gi_or_cairo():
    # A fresh interpreter where importing gi or cairo fails outright.
    code = (
        "import sys\n"
        "class Block:\n"
        "    def find_spec(self, name, path=None, target=None):\n"
        "        if name.split('.')[0] in ('gi', 'cairo'):\n"
        "            raise ImportError('blocked: ' + name)\n"
        "sys.meta_path.insert(0, Block())\n"
        "sys.path.insert(0, %r)\n"
        "for m in %r:\n"
        "    __import__('vibenotch.' + m)\n"
        "assert 'gi' not in sys.modules and 'cairo' not in sys.modules\n"
    ) % (APP_DIR, PURE)
    out = subprocess.run([sys.executable, "-c", code], capture_output=True, text=True, check=False)
    assert out.returncode == 0, out.stderr


def test_pure_modules_import_here():
    for m in PURE:
        importlib.import_module("vibenotch." + m)
