"""Makes the vibenotch package importable when pytest runs from anywhere
(`python3 -m pytest linux/vibenotch/tests`), the way __main__.py does."""

import os
import sys

APP_DIR = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
if APP_DIR not in sys.path:
    sys.path.insert(0, APP_DIR)
