"""VibeNotch for Linux: vibe-rpc's live status panel, docked to a screen edge.

A port of the macOS app (macos/VibeNotch). It streams `vibe-rpc notch-feed`
and shows the same things: a status GIF and session timer while an agent
works, the Discord card, today's stats, usage bars and quick actions on
hover, permission prompts, usage-limit warnings, limit resets and "finished"
banners. It docks to the top, bottom, left or right edge of the screen; drag
it to move it, or right-click it.

Needs Python 3, PyGObject and GTK 3. On Wayland compositors that support
wlr-layer-shell (Hyprland, Sway, KDE Plasma, niri, river, Wayfire...) it uses
gtk-layer-shell; elsewhere (GNOME, X11) it runs as an X11 overlay window,
through XWayland on GNOME.

vibe-rpc embeds this app and launches it with `vibe-rpc notch`; you don't
run it directly. For testing, from a checkout:

    python3 linux/vibenotch --vibe-rpc $(command -v vibe-rpc) [--preview MODE] [--edge left]

where MODE is live|expanded|alert|alert2|limit90|limit95|limit100|finished|reset.
VIBENOTCH_DRYRUN=<file> logs button actions to <file> instead of running them.
"""

# The modules that only do arithmetic, text and process plumbing (cli,
# geometry, palette, theme, labels, alerts, spring, system, feed, compositor) import
# without GTK, so their tests run anywhere. Everything that touches GTK, GLib
# or cairo gets them through vibenotch.gtk.
