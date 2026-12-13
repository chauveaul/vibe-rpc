"""The GTK modules can't run here (no PyGObject on CI or a Mac), but they can
at least be imported against stand-ins for gi and cairo. That catches
syntax errors, bad imports between modules and names that don't exist,
which compileall alone doesn't."""

import subprocess
import sys

from conftest import APP_DIR

GTK_MODULES = ["gtk", "drawing", "images", "feedclient", "presence", "views", "window", "controller", "app"]

STUB = r'''
import sys, types

class Anything(type):
    """A class whose every attribute is another such class, and which can be
    called, subclassed, compared and used in arithmetic: enough for
    module-level code like `class Notch(Gtk.Window)` or `Pango.Weight.BOLD`."""
    def __getattr__(cls, name):
        if name.startswith("__"):
            raise AttributeError(name)
        return Anything(name, (), {})
    def __call__(cls, *a, **k):
        return Anything("instance", (), {})
    def __or__(cls, o):
        return cls
    __ror__ = __and__ = __add__ = __radd__ = __mul__ = __rmul__ = __or__

def module(name, **attrs):
    m = types.ModuleType(name)
    m.__getattr__ = lambda attr: Anything(attr, (), {})
    m.__dict__.update(attrs)
    sys.modules[name] = m
    return m

gi = module("gi", require_version=lambda *a: None)
gi.repository = module("gi.repository")
module("cairo")
sys.path.insert(0, %r)
for m in %r:
    __import__("vibenotch." + m)
print("ok")
'''


def test_gtk_modules_import_against_stubbed_gi():
    code = STUB % (APP_DIR, GTK_MODULES)
    out = subprocess.run([sys.executable, "-c", code], capture_output=True, text=True, check=False)
    assert out.returncode == 0 and out.stdout.strip() == "ok", out.stderr
